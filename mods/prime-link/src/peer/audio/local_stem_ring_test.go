package audio

import (
	"encoding/binary"
	"errors"
	"os"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func stemFixture(t *testing.T) (*StemRing, []byte) {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "stem-")
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(stemRingBytes); err != nil {
		t.Fatal(err)
	}
	write, err := syscall.Mmap(int(file.Fd()), 0, stemRingBytes, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Munmap(write); _ = file.Close() })
	copy(write, "PLS1")
	binary.LittleEndian.PutUint16(write[4:6], 1)
	binary.LittleEndian.PutUint16(write[6:8], 2)
	binary.LittleEndian.PutUint32(write[8:12], 44100)
	binary.LittleEndian.PutUint32(write[12:16], StereoFrameBytes)
	binary.LittleEndian.PutUint32(write[16:20], stemCapacity)
	ring, err := MapStemRing(file)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ring.Close() })
	return ring, write
}

func TestStemSourceRejectsInactiveFaultAndGenerationChange(t *testing.T) {
	ring, data := stemFixture(t)
	if _, err := NewStemSource(ring); !errors.Is(err, ErrStemInactive) {
		t.Fatalf("inactive ring accepted: %v", err)
	}
	atomic.StoreUint64((*uint64)(unsafe.Pointer(&data[48])), 42)
	atomic.StoreUint32((*uint32)(unsafe.Pointer(&data[20])), 1)
	source, err := NewStemSource(ring)
	if err != nil {
		t.Fatal(err)
	}
	binary.LittleEndian.PutUint32(data[64:68], 1234)
	atomic.StoreUint64((*uint64)(unsafe.Pointer(&data[24])), 1)
	frame, _, err := source.Next(256)
	if err != nil || frame == nil || len(frame.PCM) != StereoFrameBytes || binary.LittleEndian.Uint32(frame.PCM) != 1234 {
		t.Fatalf("local stem frame: %+v %v", frame, err)
	}
	atomic.StoreUint32((*uint32)(unsafe.Pointer(&data[56])), 1)
	if _, _, err := source.Next(256); !errors.Is(err, ErrStemInactive) {
		t.Fatalf("faulted ring accepted: %v", err)
	}
	atomic.StoreUint32((*uint32)(unsafe.Pointer(&data[56])), 0)
	atomic.StoreUint64((*uint64)(unsafe.Pointer(&data[48])), 43)
	if _, _, err := source.Next(256); !errors.Is(err, ErrStemInactive) {
		t.Fatalf("changed Engine accepted: %v", err)
	}
}

func TestStemSourceStopsOnOverrunAndStall(t *testing.T) {
	ring, data := stemFixture(t)
	atomic.StoreUint64((*uint64)(unsafe.Pointer(&data[48])), 42)
	atomic.StoreUint32((*uint32)(unsafe.Pointer(&data[20])), 1)
	source, err := NewStemSource(ring)
	if err != nil {
		t.Fatal(err)
	}
	source.lastAdvance = time.Now().Add(-time.Second)
	if _, _, err := source.Next(256); err == nil {
		t.Fatal("stalled source remained active")
	}
	atomic.StoreUint64((*uint64)(unsafe.Pointer(&data[24])), stemCapacity+1)
	if _, _, err := source.Next(256); !errors.Is(err, ErrStemOverrun) {
		t.Fatalf("overrun accepted: %v", err)
	}
}
