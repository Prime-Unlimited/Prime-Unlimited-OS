package audio

import (
	"encoding/binary"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

const (
	headerBytes = 64
	channels    = 8
	rate        = 44100
	frameBytes  = channels * 4
	capacity    = 16384
	ringBytes   = headerBytes + capacity*frameBytes
)

var ErrBusy = errors.New("output ring changed during read")
var ErrCursor = errors.New("output ring cursor is ahead of writer")

// Ring maps a read-only descriptor supplied by a trusted broker. It does not
// open the root-owned shared-memory object by path or expose mutable samples.
type Ring struct {
	mu   sync.Mutex
	data []byte
}

func MapOutputRing(file *os.File) (*Ring, error) {
	if file == nil {
		return nil, errors.New("output ring descriptor required")
	}
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() != ringBytes {
		return nil, errors.New("invalid output ring size or type")
	}
	data, err := syscall.Mmap(int(file.Fd()), 0, ringBytes, syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		return nil, err
	}
	if string(data[:4]) != "PLO1" || binary.LittleEndian.Uint16(data[4:6]) != 1 ||
		binary.LittleEndian.Uint16(data[6:8]) != channels ||
		binary.LittleEndian.Uint32(data[8:12]) != rate ||
		binary.LittleEndian.Uint32(data[12:16]) != frameBytes ||
		binary.LittleEndian.Uint32(data[16:20]) != capacity {
		_ = syscall.Munmap(data)
		return nil, errors.New("invalid output ring header")
	}
	return &Ring{data: data}, nil
}

// CurrentSequence starts a new observer at the next frame, avoiding a false
// overrun report for samples written before the observer attached.
func (r *Ring) CurrentSequence() (uint64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.data == nil {
		return 0, errors.New("output ring closed")
	}
	for attempt := 0; attempt < 3; attempt++ {
		guard := atomic.LoadUint64((*uint64)(unsafe.Pointer(&r.data[40])))
		if guard&1 != 0 {
			continue
		}
		seq := atomic.LoadUint64((*uint64)(unsafe.Pointer(&r.data[24])))
		if atomic.LoadUint64((*uint64)(unsafe.Pointer(&r.data[40]))) == guard {
			return seq, nil
		}
	}
	return 0, ErrBusy
}

// ReadSince copies up to maxFrames. Lost counts overwritten frames skipped to
// the oldest available position; a changed write guard yields ErrBusy.
func (r *Ring) ReadSince(cursor uint64, maxFrames uint32) ([]byte, uint64, uint64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.data == nil {
		return nil, cursor, 0, errors.New("output ring closed")
	}
	if maxFrames == 0 || maxFrames > 1024 {
		return nil, cursor, 0, errors.New("invalid frame request")
	}
	for attempt := 0; attempt < 3; attempt++ {
		guard := atomic.LoadUint64((*uint64)(unsafe.Pointer(&r.data[40])))
		if guard&1 != 0 {
			continue
		}
		seq := atomic.LoadUint64((*uint64)(unsafe.Pointer(&r.data[24])))
		if cursor > seq {
			return nil, cursor, 0, ErrCursor
		}
		start := cursor
		oldest := uint64(0)
		if seq > capacity {
			oldest = seq - capacity
		}
		if start < oldest {
			start = oldest
		}
		lost := start - cursor
		count := seq - start
		if count > uint64(maxFrames) {
			count = uint64(maxFrames)
		}
		frames := make([]byte, count*frameBytes)
		offset := start & (capacity - 1)
		first := uint64(capacity) - offset
		if count <= first {
			copy(frames, r.data[headerBytes+offset*frameBytes:headerBytes+(offset+count)*frameBytes])
		} else {
			copy(frames, r.data[headerBytes+offset*frameBytes:])
			copy(frames[first*frameBytes:], r.data[headerBytes:headerBytes+(count-first)*frameBytes])
		}
		if atomic.LoadUint64((*uint64)(unsafe.Pointer(&r.data[40]))) == guard {
			return frames, start + count, lost, nil
		}
	}
	return nil, cursor, 0, ErrBusy
}

func (r *Ring) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.data == nil {
		return nil
	}
	err := syscall.Munmap(r.data)
	r.data = nil
	return err
}
