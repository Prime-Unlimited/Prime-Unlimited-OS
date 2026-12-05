package audio

import (
	"encoding/binary"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

const (
	remoteHeaderBytes = 40
	remoteCapacity    = 16384
	remoteRingBytes   = remoteHeaderBytes + remoteCapacity*StereoFrameBytes
)

// RemoteRingWriter receives an already-scoped writable FD from a future
// broker. It never opens the root-owned shared-memory name itself.
type RemoteRingWriter struct {
	mu       sync.Mutex
	data     []byte
	sequence uint64
	end      uint64
	failed   bool
}

var _ RemoteFrameSink = (*RemoteRingWriter)(nil)

func MapRemoteRingWriter(file *os.File) (*RemoteRingWriter, error) {
	if file == nil {
		return nil, errors.New("remote ring descriptor required")
	}
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() != remoteRingBytes {
		return nil, errors.New("invalid remote ring size or type")
	}
	data, err := syscall.Mmap(int(file.Fd()), 0, remoteRingBytes,
		syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		return nil, err
	}
	if string(data[:4]) != "PLR1" || binary.LittleEndian.Uint32(data[4:8]) != 1 ||
		binary.LittleEndian.Uint32(data[8:12]) != 44100 ||
		binary.LittleEndian.Uint32(data[12:16]) != 2 ||
		binary.LittleEndian.Uint32(data[16:20]) != remoteCapacity {
		_ = syscall.Munmap(data)
		return nil, errors.New("invalid remote ring header")
	}
	return &RemoteRingWriter{data: data}, nil
}

// WriteRemote accepts only a continuous authenticated remote stream. A gap
// closes the injection gate; callers need a new writer for a new session.
func (w *RemoteRingWriter) WriteRemote(frame AudioFrame) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.data == nil || w.failed || frame.Kind != AudioKindRemote || frame.validate() != nil {
		return errors.New("invalid remote audio frame")
	}
	if w.sequence != 0 && (frame.Sequence != w.sequence+1 || frame.SampleStart != w.end) {
		atomic.StoreUint32((*uint32)(unsafe.Pointer(&w.data[20])), 0)
		w.failed = true
		return errors.New("remote audio discontinuity")
	}
	frames := uint64(len(frame.PCM) / StereoFrameBytes)
	guard := (*uint64)(unsafe.Pointer(&w.data[32]))
	before := atomic.LoadUint64(guard)
	if before&1 != 0 || !atomic.CompareAndSwapUint64(guard, before, before+1) {
		return ErrBusy
	}
	writeSeq := (*uint64)(unsafe.Pointer(&w.data[24]))
	start := atomic.LoadUint64(writeSeq)
	offset := (start & (remoteCapacity - 1)) * StereoFrameBytes
	first := uint64(remoteCapacity*StereoFrameBytes) - offset
	if first > uint64(len(frame.PCM)) {
		first = uint64(len(frame.PCM))
	}
	copy(w.data[remoteHeaderBytes+int(offset):], frame.PCM[:int(first)])
	if first < uint64(len(frame.PCM)) {
		copy(w.data[remoteHeaderBytes:], frame.PCM[int(first):])
	}
	atomic.StoreUint64(writeSeq, start+frames)
	atomic.StoreUint64(guard, before+2)
	w.sequence, w.end = frame.Sequence, frame.SampleStart+frames
	return nil
}

// Activate must be called only after the session's peer identity is pinned
// and its first remote frames have passed AudioGate validation.
func (w *RemoteRingWriter) Activate() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.data == nil || w.sequence == 0 || w.failed {
		return errors.New("remote audio not ready")
	}
	atomic.StoreUint32((*uint32)(unsafe.Pointer(&w.data[20])), 1)
	return nil
}

func (w *RemoteRingWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.data == nil {
		return nil
	}
	atomic.StoreUint32((*uint32)(unsafe.Pointer(&w.data[20])), 0)
	err := syscall.Munmap(w.data)
	w.data = nil
	return err
}
