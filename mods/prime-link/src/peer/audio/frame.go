package audio

import (
	"encoding/binary"
	"errors"
	"io"
)

const (
	AudioKindLocal   uint8 = 1
	AudioKindCommon  uint8 = 2
	AudioKindRemote  uint8 = 3
	MaxAudioFrames         = 1024
	audioHeaderBytes       = 26
	maxAudioMessage        = audioHeaderBytes + MaxAudioFrames*StereoFrameBytes
)

// AudioFrame carries interleaved stereo S32_LE at 44.1 kHz. Local frames go
// toward the host; common frames go back after mixing. Transport encryption
// and peer pinning are supplied by the caller's TLS connection.
type AudioFrame struct {
	Kind        uint8
	Sequence    uint64
	SampleStart uint64
	PCM         []byte
}

func (f AudioFrame) validate() error {
	frames := len(f.PCM) / StereoFrameBytes
	if (f.Kind != AudioKindLocal && f.Kind != AudioKindCommon && f.Kind != AudioKindRemote) || f.Sequence == 0 ||
		len(f.PCM)%StereoFrameBytes != 0 || frames == 0 || frames > MaxAudioFrames ||
		f.SampleStart > ^uint64(0)-uint64(frames) {
		return errors.New("invalid audio frame")
	}
	return nil
}

func SendAudioFrame(w io.Writer, frame AudioFrame) error {
	if err := frame.validate(); err != nil {
		return err
	}
	var header [2 + audioHeaderBytes]byte
	binary.BigEndian.PutUint16(header[:2], uint16(audioHeaderBytes+len(frame.PCM)))
	copy(header[2:6], "PLA1")
	header[6] = frame.Kind
	binary.BigEndian.PutUint64(header[10:18], frame.Sequence)
	binary.BigEndian.PutUint64(header[18:26], frame.SampleStart)
	binary.BigEndian.PutUint16(header[26:28], uint16(len(frame.PCM)/StereoFrameBytes))
	if err := writeAll(w, header[:]); err != nil {
		return err
	}
	return writeAll(w, frame.PCM)
}

func ReadAudioFrame(r io.Reader, gate *AudioGate) (AudioFrame, error) {
	if gate == nil {
		return AudioFrame{}, errors.New("audio gate required")
	}
	var prefix [2]byte
	if _, err := io.ReadFull(r, prefix[:]); err != nil {
		return AudioFrame{}, err
	}
	size := int(binary.BigEndian.Uint16(prefix[:]))
	if size < audioHeaderBytes+StereoFrameBytes || size > maxAudioMessage {
		return AudioFrame{}, errors.New("invalid audio message size")
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(r, data); err != nil {
		return AudioFrame{}, err
	}
	if string(data[:4]) != "PLA1" || data[5] != 0 || data[6] != 0 || data[7] != 0 {
		return AudioFrame{}, errors.New("invalid audio header")
	}
	frames := int(binary.BigEndian.Uint16(data[24:26]))
	if frames*StereoFrameBytes != size-audioHeaderBytes {
		return AudioFrame{}, errors.New("audio frame length mismatch")
	}
	frame := AudioFrame{
		Kind: data[4], Sequence: binary.BigEndian.Uint64(data[8:16]),
		SampleStart: binary.BigEndian.Uint64(data[16:24]), PCM: data[audioHeaderBytes:],
	}
	if err := frame.validate(); err != nil {
		return AudioFrame{}, err
	}
	if !gate.Accept(frame) {
		return AudioFrame{}, errors.New("stale audio frame")
	}
	return frame, nil
}

// AudioGate rejects repeats and backwards sample positions independently for
// local and common streams. New authenticated sessions use a new gate.
type AudioGate struct {
	lastSequence [4]uint64
	lastEnd      [4]uint64
}

func (g *AudioGate) Accept(frame AudioFrame) bool {
	if err := frame.validate(); err != nil {
		return false
	}
	kind := frame.Kind
	if frame.Sequence <= g.lastSequence[kind] ||
		(g.lastSequence[kind] != 0 && frame.SampleStart < g.lastEnd[kind]) {
		return false
	}
	g.lastSequence[kind] = frame.Sequence
	g.lastEnd[kind] = frame.SampleStart + uint64(len(frame.PCM)/StereoFrameBytes)
	return true
}

func writeAll(w io.Writer, data []byte) error {
	for len(data) != 0 {
		n, err := w.Write(data)
		if err != nil {
			return err
		}
		if n <= 0 {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}
