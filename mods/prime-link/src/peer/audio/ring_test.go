package audio

import (
	"encoding/binary"
	"errors"
	"os"
	"sync/atomic"
	"syscall"
	"testing"
	"unsafe"
)

func fixture(t *testing.T) (*Ring, []byte) {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "ring-")
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(ringBytes); err != nil {
		t.Fatal(err)
	}
	write, err := syscall.Mmap(int(file.Fd()), 0, ringBytes, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Munmap(write); _ = file.Close() })
	copy(write[:4], "PLO1")
	binary.LittleEndian.PutUint16(write[4:6], 1)
	binary.LittleEndian.PutUint16(write[6:8], channels)
	binary.LittleEndian.PutUint32(write[8:12], rate)
	binary.LittleEndian.PutUint32(write[12:16], frameBytes)
	binary.LittleEndian.PutUint32(write[16:20], capacity)
	ring, err := MapOutputRing(file)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ring.Close() })
	return ring, write
}

func setFrame(data []byte, index uint64, value byte) {
	start := headerBytes + (index&(capacity-1))*frameBytes
	for i := uint64(0); i < frameBytes; i++ {
		data[start+i] = value
	}
}

func TestRingReadsWrapAndReportsOverrun(t *testing.T) {
	ring, data := fixture(t)
	setFrame(data, capacity-2, 1)
	setFrame(data, capacity-1, 2)
	setFrame(data, capacity, 3)
	setFrame(data, capacity+1, 4)
	atomic.StoreUint64((*uint64)(unsafe.Pointer(&data[24])), capacity+2)
	frames, next, lost, err := ring.ReadSince(capacity-2, 4)
	if err != nil || next != capacity+2 || lost != 0 || len(frames) != 4*frameBytes {
		t.Fatalf("wrapped read: next=%d lost=%d err=%v", next, lost, err)
	}
	for i, want := range []byte{1, 2, 3, 4} {
		if frames[i*frameBytes] != want {
			t.Fatalf("frame %d = %d", i, frames[i*frameBytes])
		}
	}
	setFrame(data, 10, 5)
	setFrame(data, 11, 6)
	atomic.StoreUint64((*uint64)(unsafe.Pointer(&data[24])), capacity+10)
	frames, next, lost, err = ring.ReadSince(0, 2)
	if err != nil || next != 12 || lost != 10 || len(frames) != 2*frameBytes || frames[0] != 5 || frames[frameBytes] != 6 {
		t.Fatalf("overrun: next=%d lost=%d frames=%v err=%v", next, lost, frames[:min(len(frames), 2)], err)
	}
}

func TestRingRejectsUnstableWriterAndBadCursor(t *testing.T) {
	ring, data := fixture(t)
	atomic.StoreUint64((*uint64)(unsafe.Pointer(&data[40])), 1)
	if _, err := ring.CurrentSequence(); !errors.Is(err, ErrBusy) {
		t.Fatalf("odd guard sequence: %v", err)
	}
	if _, _, _, err := ring.ReadSince(0, 1); !errors.Is(err, ErrBusy) {
		t.Fatalf("odd guard: %v", err)
	}
	atomic.StoreUint64((*uint64)(unsafe.Pointer(&data[40])), 2)
	if seq, err := ring.CurrentSequence(); err != nil || seq != 0 {
		t.Fatalf("current sequence: %d %v", seq, err)
	}
	if _, _, _, err := ring.ReadSince(1, 1); !errors.Is(err, ErrCursor) {
		t.Fatalf("future cursor: %v", err)
	}
	if err := ring.Close(); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := ring.ReadSince(0, 1); err == nil {
		t.Fatal("read closed ring")
	}
}

func TestRingRejectsInvalidHeader(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "ring-")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := file.Truncate(ringBytes); err != nil {
		t.Fatal(err)
	}
	if _, err := MapOutputRing(file); err == nil {
		t.Fatal("accepted zero header")
	}
}
