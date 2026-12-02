package audio

import (
	"encoding/binary"
	"sync/atomic"
	"testing"
	"unsafe"
)

func TestSourceSelectsNewRingFramesForTransport(t *testing.T) {
	ring, data := fixture(t)
	atomic.StoreUint64((*uint64)(unsafe.Pointer(&data[24])), 2)
	source, err := NewSource(ring, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if frame, _, err := source.Next(256); err != nil || frame != nil {
		t.Fatalf("old samples sent: %+v %v", frame, err)
	}
	for index := uint64(2); index < 4; index++ {
		base := headerBytes + index*frameBytes
		binary.LittleEndian.PutUint32(data[base:], uint32(100+index))
		binary.LittleEndian.PutUint32(data[base+4:], uint32(200+index))
	}
	atomic.StoreUint64((*uint64)(unsafe.Pointer(&data[24])), 4)
	frame, lost, err := source.Next(256)
	if err != nil || lost != 0 || frame == nil || frame.Kind != AudioKindLocal || frame.Sequence != 1 || frame.SampleStart != 2 || len(frame.PCM) != 2*StereoFrameBytes {
		t.Fatalf("source frame: %+v lost=%d err=%v", frame, lost, err)
	}
	if left, right := binary.LittleEndian.Uint32(frame.PCM[:4]), binary.LittleEndian.Uint32(frame.PCM[4:8]); left != 102 || right != 202 {
		t.Fatalf("wrong selected samples: %d %d", left, right)
	}
	var gate AudioGate
	if !gate.Accept(*frame) {
		t.Fatal("source produced invalid transport frame")
	}
}
