package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"
)

const (
	evKey = 1
	evRel = 2
)

type source interface {
	Start(emit func(event)) error
	Stop()
}

type nopSource struct{}

func (nopSource) Start(func(event)) error { return nil }
func (nopSource) Stop()                   {}

type fakeSource struct {
	mu      sync.Mutex
	emit    func(event)
	running bool
}

func (f *fakeSource) Start(emit func(event)) error {
	f.mu.Lock()
	f.emit = emit
	f.running = true
	f.mu.Unlock()
	return nil
}

func (f *fakeSource) Stop() {
	f.mu.Lock()
	f.emit = nil
	f.running = false
	f.mu.Unlock()
}

func (f *fakeSource) Running() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.running
}

func (f *fakeSource) Push(ev event) bool {
	f.mu.Lock()
	emit := f.emit
	f.mu.Unlock()
	if emit == nil {
		return false
	}
	emit(ev)
	return true
}

type captureConfig struct {
	Buttons  string `json:"buttons"`
	Encoders string `json:"encoders"`
	MIDI     string `json:"midi"`
	Hardware string `json:"hardware"`
}

func loadCaptureConfig(root string) captureConfig {
	path := filepath.Join(root, "os", "capture.json")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0o077 != 0 {
		return captureConfig{}
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) > 4096 {
		return captureConfig{}
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var cfg captureConfig
	if err := dec.Decode(&cfg); err != nil {
		return captureConfig{}
	}
	var extra struct{}
	if err := dec.Decode(&extra); err != io.EOF {
		return captureConfig{}
	}
	return cfg
}

func (cfg captureConfig) pathFor(stream uint16) string {
	switch stream {
	case streamButton:
		return cfg.Buttons
	case streamEncoder:
		return cfg.Encoders
	case streamMIDI:
		return cfg.MIDI
	case streamHardware:
		return cfg.Hardware
	default:
		return ""
	}
}

func safeDevicePath(path string) bool {
	if path == "" || !filepath.IsAbs(path) || len(path) > 200 {
		return false
	}
	clean := filepath.Clean(path)
	return clean == path && clean != "/" && !os.IsPathSeparator(clean[len(clean)-1])
}

type readerSource struct {
	open   func() (io.ReadCloser, error)
	stream uint16
	mu     sync.Mutex
	cancel context.CancelFunc
	closer io.Closer
	done   chan struct{}
}

func (s *readerSource) Start(emit func(event)) error {
	s.Stop()
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.cancel = cancel
	s.done = make(chan struct{})
	done := s.done
	s.mu.Unlock()
	go func() {
		defer close(done)
		s.loop(ctx, emit)
	}()
	return nil
}

func (s *readerSource) Stop() {
	s.mu.Lock()
	cancel := s.cancel
	done := s.done
	s.cancel = nil
	s.done = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

func (s *readerSource) loop(ctx context.Context, emit func(event)) {
	for ctx.Err() == nil {
		rc, err := s.open()
		if err != nil {
			if !waitCtx(ctx, 50*time.Millisecond) {
				return
			}
			continue
		}
		s.mu.Lock()
		if ctx.Err() != nil {
			s.mu.Unlock()
			_ = rc.Close()
			return
		}
		s.closer = rc
		s.mu.Unlock()
		readStream(s.stream, rc, ctx, emit)
		s.mu.Lock()
		s.closer = nil
		s.mu.Unlock()
		_ = rc.Close()
		if ctx.Err() != nil || !waitCtx(ctx, 50*time.Millisecond) {
			return
		}
	}
}

func waitCtx(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func openDevice(path string) (io.ReadCloser, error) {
	if !safeDevicePath(path) {
		return nil, errors.New("path refused")
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSymlink != 0 {
		return nil, err
	}
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	if err := syscall.SetNonblock(fd, false); err != nil {
		_ = syscall.Close(fd)
		return nil, err
	}
	return os.NewFile(uintptr(fd), path), nil
}

func openSocket(path string) (io.ReadCloser, error) {
	if !safeDevicePath(path) {
		return nil, errors.New("path refused")
	}
	return net.DialTimeout("unix", path, 200*time.Millisecond)
}

func newPathSource(stream uint16, path string) source {
	if !safeDevicePath(path) {
		return nopSource{}
	}
	open := func() (io.ReadCloser, error) { return openDevice(path) }
	if stream == streamHardware {
		open = func() (io.ReadCloser, error) { return openSocket(path) }
	}
	return &readerSource{open: open, stream: stream}
}

func readStream(stream uint16, r io.Reader, ctx context.Context, emit func(event)) {
	switch stream {
	case streamButton:
		readInput(r, ctx, streamButton, evKey, emit)
	case streamEncoder:
		readInput(r, ctx, streamEncoder, evRel, emit)
	case streamMIDI:
		readMIDI(r, ctx, emit)
	case streamHardware:
		readHardware(r, ctx, emit)
	}
}

func inputEventSize() int {
	if runtime.GOARCH == "arm" || runtime.GOARCH == "386" {
		return 16
	}
	return 24
}

func parseInputEvent(buf []byte, kind uint16, wantType uint16) (event, bool) {
	if len(buf) != 16 && len(buf) != 24 {
		return event{}, false
	}
	off := len(buf) - 8
	typ := binary.LittleEndian.Uint16(buf[off : off+2])
	code := binary.LittleEndian.Uint16(buf[off+2 : off+4])
	value := int32(binary.LittleEndian.Uint32(buf[off+4 : off+8]))
	if typ != wantType {
		return event{}, false
	}
	return event{Kind: kind, Code: code, Value: value, Deck: 0}, true
}

func readInput(r io.Reader, ctx context.Context, kind, wantType uint16, emit func(event)) {
	size := inputEventSize()
	readChunks(r, ctx, size, func(buf []byte) {
		ev, ok := parseInputEvent(buf, kind, wantType)
		if ok {
			emit(ev)
		}
	})
}

func readHardware(r io.Reader, ctx context.Context, emit func(event)) {
	readChunks(r, ctx, eventFrameBytes, func(buf []byte) {
		ev := decodeEvent(buf)
		if ev.Kind == 0 {
			ev.Kind = streamHardware
		}
		emit(ev)
	})
}

func readMIDI(r io.Reader, ctx context.Context, emit func(event)) {
	var (
		status  byte
		need    int
		data    [2]byte
		have    int
		sysex   bool
		pending = make([]byte, 0, 64)
	)
	tmp := make([]byte, 64)
	flush := func(b byte) {
		if sysex {
			if b == 0xF7 {
				sysex = false
			}
			return
		}
		if b >= 0xF8 {
			return
		}
		if b == 0xF0 {
			sysex = true
			status = 0
			need = 0
			have = 0
			return
		}
		if b >= 0x80 {
			status = b
			have = 0
			need = midiDataBytes(b)
			if need == 0 && b >= 0x80 {
				emit(midiEvent(status, 0, 0))
				if b < 0xF0 {
					status = 0
				}
			}
			return
		}
		if status == 0 || need == 0 {
			return
		}
		data[have] = b
		have++
		if have < need {
			return
		}
		emit(midiEvent(status, data[0], data[1]))
		have = 0
		if status >= 0xF0 {
			status = 0
			need = 0
		}
	}
	for ctx.Err() == nil {
		setReadDeadline(r)
		n, err := r.Read(tmp)
		pending = append(pending, tmp[:n]...)
		for len(pending) > 0 {
			b := pending[0]
			pending = pending[1:]
			flush(b)
		}
		if err != nil {
			if isTimeout(err) {
				continue
			}
			if errors.Is(err, io.EOF) {
				if !waitCtx(ctx, 20*time.Millisecond) {
					return
				}
				continue
			}
			return
		}
	}
}

func midiDataBytes(status byte) int {
	switch status & 0xF0 {
	case 0xC0, 0xD0:
		return 1
	case 0x80, 0x90, 0xA0, 0xB0, 0xE0:
		return 2
	}
	switch status {
	case 0xF1, 0xF3:
		return 1
	case 0xF2:
		return 2
	default:
		return 0
	}
}

func midiEvent(status, data1, data2 byte) event {
	value := int32(data2)
	if midiDataBytes(status) < 2 {
		value = int32(data1)
		data2 = 0
	}
	return event{
		Kind:       streamMIDI,
		Code:       uint16(status & 0xF0),
		Value:      value,
		MIDIStatus: status,
		Data1:      data1,
		Data2:      data2,
		Deck:       0,
	}
}

func readChunks(r io.Reader, ctx context.Context, size int, on func([]byte)) {
	pending := make([]byte, 0, size*2)
	tmp := make([]byte, size)
	for ctx.Err() == nil {
		setReadDeadline(r)
		n, err := r.Read(tmp)
		if n > 0 {
			pending = append(pending, tmp[:n]...)
			for len(pending) >= size {
				on(pending[:size])
				pending = append([]byte(nil), pending[size:]...)
			}
		}
		if err != nil {
			if isTimeout(err) {
				continue
			}
			if errors.Is(err, io.EOF) {
				if !waitCtx(ctx, 20*time.Millisecond) {
					return
				}
				continue
			}
			return
		}
	}
}

func setReadDeadline(r io.Reader) {
	type deadliner interface{ SetReadDeadline(time.Time) error }
	if d, ok := r.(deadliner); ok {
		_ = d.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	}
}

func isTimeout(err error) bool {
	var netErr interface{ Timeout() bool }
	return errors.As(err, &netErr) && netErr.Timeout() || errors.Is(err, os.ErrDeadlineExceeded)
}
