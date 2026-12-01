package main

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestDetectorIsolatesChannelAndTone(t *testing.T) {
	var d detector
	block := make([]byte, windowFrames*32)
	for frame := 0; frame < windowFrames; frame++ {
		tone := int32(math.Sin(2*math.Pi*toneHz*float64(frame)/rate) * 0.01 * 2147483647)
		binary.LittleEndian.PutUint32(block[frame*32+4:frame*32+8], uint32(tone))
	}
	d.add(block)
	if d.windows != 1 || d.frames != windowFrames {
		t.Fatalf("windows=%d frames=%d", d.windows, d.frames)
	}
	if got := d.toneSum[1]; got < 0.009 || got > 0.011 {
		t.Fatalf("tone amplitude=%f", got)
	}
	for channel, value := range d.toneSum {
		if channel != 1 && value != 0 {
			t.Fatalf("channel %d leaked tone %f", channel, value)
		}
	}
}
