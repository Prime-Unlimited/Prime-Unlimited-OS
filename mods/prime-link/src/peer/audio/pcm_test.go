package audio

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestExtractStereoS32SelectsRequestedChannels(t *testing.T) {
	input := make([]byte, 2*frameBytes)
	for frame := 0; frame < 2; frame++ {
		for channel := 0; channel < channels; channel++ {
			binary.LittleEndian.PutUint32(input[frame*frameBytes+channel*4:], uint32(frame*100+channel))
		}
	}
	output, err := ExtractStereoS32(input, 2, 7)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []uint32{2, 7, 102, 107} {
		if got := binary.LittleEndian.Uint32(output[i*4:]); got != want {
			t.Fatalf("sample %d: got %d want %d", i, got, want)
		}
	}
	if binary.LittleEndian.Uint32(input[2*4:]) != 2 {
		t.Fatal("source changed")
	}
	if _, err := ExtractStereoS32(input, 8, 0); err == nil {
		t.Fatal("accepted invalid channel")
	}
}

func TestMixStereoS32GainAndSaturation(t *testing.T) {
	local := make([]byte, 16)
	remote := make([]byte, 16)
	for i, value := range []int32{1000, -1000, math.MaxInt32, math.MinInt32} {
		binary.LittleEndian.PutUint32(local[i*4:], uint32(value))
	}
	for i, value := range []int32{1000, -1000, math.MaxInt32, math.MinInt32} {
		binary.LittleEndian.PutUint32(remote[i*4:], uint32(value))
	}
	mixed, err := MixStereoS32(local, remote, 32768, 32768)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []int32{2000, -2000, math.MaxInt32, math.MinInt32} {
		if got := int32(binary.LittleEndian.Uint32(mixed[i*4:])); got != want {
			t.Fatalf("sample %d: got %d want %d", i, got, want)
		}
	}
	balanced, err := MixStereoS32(local[:8], remote[:8], 16384, 16384)
	if err != nil || int32(binary.LittleEndian.Uint32(balanced[:4])) != 1000 {
		t.Fatalf("balanced mix: %v", err)
	}
	if _, err := MixStereoS32(local, remote[:8], 32768, 32768); err == nil {
		t.Fatal("accepted unequal blocks")
	}
}
