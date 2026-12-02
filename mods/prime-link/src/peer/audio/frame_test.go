package audio

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestAudioFrameRoundTripAndSequenceGate(t *testing.T) {
	pcm := make([]byte, 2*StereoFrameBytes)
	binary.LittleEndian.PutUint32(pcm[:4], 123)
	frame := AudioFrame{Kind: AudioKindLocal, Sequence: 1, SampleStart: 256, PCM: pcm}
	var encoded bytes.Buffer
	if err := SendAudioFrame(&encoded, frame); err != nil {
		t.Fatal(err)
	}
	var gate AudioGate
	got, err := ReadAudioFrame(&encoded, &gate)
	if err != nil || got.Kind != AudioKindLocal || got.Sequence != 1 || got.SampleStart != 256 || !bytes.Equal(got.PCM, pcm) {
		t.Fatalf("round trip: %+v %v", got, err)
	}
	if gate.Accept(frame) {
		t.Fatal("accepted duplicate")
	}
	if gate.Accept(AudioFrame{Kind: AudioKindLocal, Sequence: 2, SampleStart: 257, PCM: pcm}) {
		t.Fatal("accepted overlapping samples")
	}
	if !gate.Accept(AudioFrame{Kind: AudioKindCommon, Sequence: 1, SampleStart: 0, PCM: pcm}) {
		t.Fatal("rejected independent common stream")
	}
}

func TestAudioFrameRejectsMalformedAndOversized(t *testing.T) {
	if err := SendAudioFrame(&bytes.Buffer{}, AudioFrame{Kind: AudioKindLocal, Sequence: 1, PCM: make([]byte, (MaxAudioFrames+1)*StereoFrameBytes)}); err == nil {
		t.Fatal("accepted oversized frame")
	}
	var encoded bytes.Buffer
	if err := SendAudioFrame(&encoded, AudioFrame{Kind: AudioKindLocal, Sequence: 1, PCM: make([]byte, StereoFrameBytes)}); err != nil {
		t.Fatal(err)
	}
	data := encoded.Bytes()
	data[8] = 1 // Reserved header byte.
	if _, err := ReadAudioFrame(bytes.NewReader(data), new(AudioGate)); err == nil {
		t.Fatal("accepted reserved header")
	}
	data[8] = 0
	data[27] = 2 // Declared two frames, payload contains one.
	if _, err := ReadAudioFrame(bytes.NewReader(data), new(AudioGate)); err == nil {
		t.Fatal("accepted length mismatch")
	}
}
