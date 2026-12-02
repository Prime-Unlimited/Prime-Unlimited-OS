package audio

import "errors"

// Source turns a mapped eight-channel JP24 ring into bounded local stereo
// frames. Channel selection is explicit until the program pair is confirmed.
type Source struct {
	ring             *Ring
	left, right      uint8
	cursor, sequence uint64
}

func NewSource(ring *Ring, left, right uint8) (*Source, error) {
	if ring == nil || left >= channels || right >= channels || left == right {
		return nil, errors.New("invalid audio source")
	}
	cursor, err := ring.CurrentSequence()
	if err != nil {
		return nil, err
	}
	return &Source{ring: ring, left: left, right: right, cursor: cursor}, nil
}

// Next returns only frames written since the source attached. A nil frame
// means no new samples; lost reports overwritten frames before this read.
func (s *Source) Next(maxFrames uint32) (*AudioFrame, uint64, error) {
	if s == nil || s.ring == nil {
		return nil, 0, errors.New("audio source unavailable")
	}
	block, next, lost, err := s.ring.ReadSince(s.cursor, maxFrames)
	if err != nil {
		return nil, 0, err
	}
	start := s.cursor + lost
	s.cursor = next
	if len(block) == 0 {
		return nil, lost, nil
	}
	stereo, err := ExtractStereoS32(block, s.left, s.right)
	if err != nil {
		return nil, lost, err
	}
	s.sequence++
	frame := &AudioFrame{Kind: AudioKindLocal, Sequence: s.sequence, SampleStart: start, PCM: stereo}
	return frame, lost, nil
}
