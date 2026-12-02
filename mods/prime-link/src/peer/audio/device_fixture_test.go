package audio

import (
	"encoding/binary"
	"os"
	"testing"
)

func TestDeviceOutputTapFixture(t *testing.T) {
	path := os.Getenv("PRIME_LINK_TAP_DEVICE_SHM")
	if path == "" {
		t.Skip("device fixture not requested")
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	ring, err := MapOutputRing(file)
	if err != nil {
		t.Fatal(err)
	}
	defer ring.Close()
	frames, next, lost, err := ring.ReadSince(0, 256)
	if err != nil || next != 2 || lost != 0 || len(frames) != 2*frameBytes {
		t.Fatalf("C ring read: next=%d lost=%d frames=%d err=%v", next, lost, len(frames), err)
	}
	if first, second := binary.LittleEndian.Uint32(frames[:4]), binary.LittleEndian.Uint32(frames[frameBytes:frameBytes+4]); first != 1000 || second != 1008 {
		t.Fatalf("C sample values: %d %d", first, second)
	}
}
