package audio

import (
	"encoding/binary"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const stemHeaderBytes = 64
const stemCapacity = 16384
const stemRingBytes = stemHeaderBytes + stemCapacity*StereoFrameBytes

var ErrStemInactive = errors.New("calibrated local stem inactive")
var ErrStemOverrun = errors.New("calibrated local stem overrun")

// StemRing maps a broker-supplied read-only descriptor. Its activation and
// Engine generation are controlled only by the calibrated producer.
type StemRing struct {
	mu         sync.Mutex
	data       []byte
	generation uint64
}

func MapStemRing(file *os.File) (*StemRing, error) {
	if file == nil {
		return nil, errors.New("local stem descriptor required")
	}
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() != stemRingBytes {
		return nil, errors.New("invalid local stem ring size or type")
	}
	data, err := syscall.Mmap(int(file.Fd()), 0, stemRingBytes, syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		return nil, err
	}
	if string(data[:4]) != "PLS1" || binary.LittleEndian.Uint16(data[4:6]) != 1 ||
		binary.LittleEndian.Uint16(data[6:8]) != 2 || binary.LittleEndian.Uint32(data[8:12]) != 44100 ||
		binary.LittleEndian.Uint32(data[12:16]) != StereoFrameBytes ||
		binary.LittleEndian.Uint32(data[16:20]) != stemCapacity {
		_ = syscall.Munmap(data)
		return nil, errors.New("invalid local stem ring header")
	}
	return &StemRing{data: data}, nil
}

func (r *StemRing) snapshot() (uint64, uint64, error) {
	if r.data == nil {
		return 0, 0, errors.New("local stem ring closed")
	}
	if atomic.LoadUint32((*uint32)(unsafe.Pointer(&r.data[20]))) != 1 ||
		atomic.LoadUint32((*uint32)(unsafe.Pointer(&r.data[56]))) != 0 {
		return 0, 0, ErrStemInactive
	}
	for i := 0; i < 3; i++ {
		guard := atomic.LoadUint64((*uint64)(unsafe.Pointer(&r.data[40])))
		if guard&1 != 0 {
			continue
		}
		sequence := atomic.LoadUint64((*uint64)(unsafe.Pointer(&r.data[24])))
		generation := atomic.LoadUint64((*uint64)(unsafe.Pointer(&r.data[48])))
		if generation != 0 && atomic.LoadUint64((*uint64)(unsafe.Pointer(&r.data[40]))) == guard &&
			atomic.LoadUint32((*uint32)(unsafe.Pointer(&r.data[20]))) == 1 &&
			atomic.LoadUint32((*uint32)(unsafe.Pointer(&r.data[56]))) == 0 {
			return sequence, generation, nil
		}
	}
	return 0, 0, ErrBusy
}

func (r *StemRing) CurrentSequence() (uint64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	sequence, generation, err := r.snapshot()
	if err == nil {
		r.generation = generation
	}
	return sequence, err
}

func (r *StemRing) ReadSince(cursor uint64, maxFrames uint32) ([]byte, uint64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if maxFrames == 0 || maxFrames > 1024 {
		return nil, cursor, errors.New("invalid stem frame request")
	}
	for i := 0; i < 3; i++ {
		if r.data == nil {
			return nil, cursor, errors.New("local stem ring closed")
		}
		if atomic.LoadUint32((*uint32)(unsafe.Pointer(&r.data[20]))) != 1 ||
			atomic.LoadUint32((*uint32)(unsafe.Pointer(&r.data[56]))) != 0 {
			return nil, cursor, ErrStemInactive
		}
		guard := atomic.LoadUint64((*uint64)(unsafe.Pointer(&r.data[40])))
		if guard&1 != 0 {
			continue
		}
		sequence := atomic.LoadUint64((*uint64)(unsafe.Pointer(&r.data[24])))
		generation := atomic.LoadUint64((*uint64)(unsafe.Pointer(&r.data[48])))
		if generation == 0 || generation != r.generation {
			return nil, cursor, ErrStemInactive
		}
		if cursor > sequence {
			return nil, cursor, ErrCursor
		}
		if sequence-cursor > stemCapacity {
			return nil, cursor, ErrStemOverrun
		}
		count := sequence - cursor
		if count > uint64(maxFrames) {
			count = uint64(maxFrames)
		}
		block := make([]byte, count*StereoFrameBytes)
		offset := cursor & (stemCapacity - 1)
		first := uint64(stemCapacity) - offset
		if first > count {
			first = count
		}
		copy(block, r.data[stemHeaderBytes+int(offset*StereoFrameBytes):stemHeaderBytes+int((offset+first)*StereoFrameBytes)])
		if first < count {
			copy(block[int(first*StereoFrameBytes):], r.data[stemHeaderBytes:stemHeaderBytes+int((count-first)*StereoFrameBytes)])
		}
		if atomic.LoadUint64((*uint64)(unsafe.Pointer(&r.data[40]))) == guard &&
			atomic.LoadUint32((*uint32)(unsafe.Pointer(&r.data[20]))) == 1 &&
			atomic.LoadUint32((*uint32)(unsafe.Pointer(&r.data[56]))) == 0 &&
			atomic.LoadUint64((*uint64)(unsafe.Pointer(&r.data[48]))) == generation {
			return block, cursor + count, nil
		}
	}
	return nil, cursor, ErrBusy
}

func (r *StemRing) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.data == nil {
		return nil
	}
	err := syscall.Munmap(r.data)
	r.data = nil
	return err
}

// StemSource emits only continuous PCM from the calibrated local channels.
type StemSource struct {
	ring             *StemRing
	cursor, sequence uint64
	lastAdvance      time.Time
}

func NewStemSource(ring *StemRing) (*StemSource, error) {
	if ring == nil {
		return nil, errors.New("local stem ring required")
	}
	cursor, err := ring.CurrentSequence()
	if err != nil {
		return nil, err
	}
	return &StemSource{ring: ring, cursor: cursor, lastAdvance: time.Now()}, nil
}

func (s *StemSource) Next(maxFrames uint32) (*AudioFrame, uint64, error) {
	if s == nil || s.ring == nil {
		return nil, 0, errors.New("local stem source unavailable")
	}
	block, next, err := s.ring.ReadSince(s.cursor, maxFrames)
	if err != nil {
		return nil, 0, err
	}
	start := s.cursor
	s.cursor = next
	if len(block) == 0 {
		if time.Since(s.lastAdvance) > 250*time.Millisecond {
			return nil, 0, errors.New("local stem stalled")
		}
		return nil, 0, nil
	}
	s.lastAdvance = time.Now()
	s.sequence++
	return &AudioFrame{Kind: AudioKindLocal, Sequence: s.sequence, SampleStart: start, PCM: block}, 0, nil
}
