package audio

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestStreamingWAVHeaderAndPCMConversion(t *testing.T) {
	header := StreamingWAVHeader()
	if string(header[:4]) != "RIFF" || string(header[8:12]) != "WAVE" ||
		binary.LittleEndian.Uint32(header[24:28]) != 44100 ||
		binary.LittleEndian.Uint16(header[22:24]) != 2 ||
		binary.LittleEndian.Uint16(header[34:36]) != 16 {
		t.Fatalf("invalid WAV header: %v", header)
	}
	pcm := make([]byte, StereoFrameBytes)
	binary.LittleEndian.PutUint32(pcm[:4], uint32(int32(0x12345678)))
	binary.LittleEndian.PutUint32(pcm[4:8], 0xffff0000)
	var output bytes.Buffer
	if err := WriteWAV16Block(&output, pcm); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(output.Bytes(), []byte{0x34, 0x12, 0xff, 0xff}) {
		t.Fatalf("wrong 16-bit samples: %x", output.Bytes())
	}
	if err := WriteWAV16Block(&output, nil); err == nil {
		t.Fatal("empty block accepted")
	}
}
