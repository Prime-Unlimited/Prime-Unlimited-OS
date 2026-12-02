package audio

import (
	"encoding/binary"
	"errors"
	"io"
)

// StreamingWAVHeader describes stereo signed 16-bit PCM at 44.1 kHz. The
// maximum RIFF length is a streaming placeholder; clients must use the HTTP
// connection close as the end of the live stream.
func StreamingWAVHeader() [44]byte {
	var header [44]byte
	copy(header[0:4], "RIFF")
	binary.LittleEndian.PutUint32(header[4:8], ^uint32(0))
	copy(header[8:12], "WAVE")
	copy(header[12:16], "fmt ")
	binary.LittleEndian.PutUint32(header[16:20], 16)
	binary.LittleEndian.PutUint16(header[20:22], 1)
	binary.LittleEndian.PutUint16(header[22:24], 2)
	binary.LittleEndian.PutUint32(header[24:28], 44100)
	binary.LittleEndian.PutUint32(header[28:32], 44100*4)
	binary.LittleEndian.PutUint16(header[32:34], 4)
	binary.LittleEndian.PutUint16(header[34:36], 16)
	copy(header[36:40], "data")
	binary.LittleEndian.PutUint32(header[40:44], ^uint32(0))
	return header
}

// WriteWAV16Block converts one bounded stereo S32_LE common block to
// interleaved S16_LE without changing the stored common PCM.
func WriteWAV16Block(w io.Writer, pcm []byte) error {
	if len(pcm) == 0 || len(pcm)%StereoFrameBytes != 0 || len(pcm) > MaxAudioFrames*StereoFrameBytes {
		return errors.New("invalid common PCM block")
	}
	converted := make([]byte, len(pcm)/2)
	for i := 0; i < len(pcm); i += 4 {
		sample := int32(binary.LittleEndian.Uint32(pcm[i : i+4]))
		binary.LittleEndian.PutUint16(converted[i/2:i/2+2], uint16(int16(sample>>16)))
	}
	return writeAll(w, converted)
}
