package audio

import (
	"encoding/binary"
	"errors"
	"math"
)

const StereoFrameBytes = 8

// ExtractStereoS32 selects one pair from the eight interleaved JP24 playback
// channels without interpreting which pair is master. The input remains intact.
func ExtractStereoS32(interleaved []byte, left, right uint8) ([]byte, error) {
	if left >= channels || right >= channels || left == right ||
		len(interleaved) == 0 || len(interleaved)%frameBytes != 0 || len(interleaved) > 1024*frameBytes {
		return nil, errors.New("invalid playback frames or channel pair")
	}
	frames := len(interleaved) / frameBytes
	stereo := make([]byte, frames*StereoFrameBytes)
	for frame := 0; frame < frames; frame++ {
		in := frame * frameBytes
		out := frame * StereoFrameBytes
		copy(stereo[out:out+4], interleaved[in+int(left)*4:in+int(left)*4+4])
		copy(stereo[out+4:out+8], interleaved[in+int(right)*4:in+int(right)*4+4])
	}
	return stereo, nil
}

// MixStereoS32 combines equal-length local and remote stereo blocks. Gains
// are Q15 (0..32768); overflow saturates instead of wrapping.
func MixStereoS32(local, remote []byte, localGain, remoteGain uint16) ([]byte, error) {
	if len(local) == 0 || len(local) != len(remote) || len(local)%StereoFrameBytes != 0 ||
		len(local) > 1024*StereoFrameBytes || localGain > 32768 || remoteGain > 32768 {
		return nil, errors.New("invalid stereo blocks or gains")
	}
	mixed := make([]byte, len(local))
	for offset := 0; offset < len(local); offset += 4 {
		a := int64(int32(binary.LittleEndian.Uint32(local[offset : offset+4])))
		b := int64(int32(binary.LittleEndian.Uint32(remote[offset : offset+4])))
		value := (a*int64(localGain) + b*int64(remoteGain)) / 32768
		if value > math.MaxInt32 {
			value = math.MaxInt32
		}
		if value < math.MinInt32 {
			value = math.MinInt32
		}
		binary.LittleEndian.PutUint32(mixed[offset:offset+4], uint32(int32(value)))
	}
	return mixed, nil
}
