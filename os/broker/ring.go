package main

import (
	"encoding/binary"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

const (
	ringMagic       = "PR10"
	ringABI         = 1
	ringHeaderBytes = 64
	eventFrameBytes = 32
	eventCapacity   = 1024

	streamCapture  = 1
	streamButton   = 2
	streamEncoder  = 3
	streamMIDI     = 4
	streamHardware = 5
)

type event struct {
	Kind       uint16
	Code       uint16
	Value      int32
	TimeMS     uint32
	MIDIStatus uint8
	Data1      uint8
	Data2      uint8
	Port       uint8
	Deck       uint8
}

type ring struct {
	mu       sync.Mutex
	file     *os.File
	data     []byte
	seq      *uint32
	capacity uint32
}

func openEventRing(path string) (*ring, error) {
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		file.Close()
		return nil, err
	}
	size := ringHeaderBytes + eventCapacity*eventFrameBytes
	if err := file.Truncate(int64(size)); err != nil {
		file.Close()
		return nil, err
	}
	data, err := syscall.Mmap(int(file.Fd()), 0, size, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		file.Close()
		return nil, err
	}
	out := &ring{file: file, data: data, capacity: eventCapacity}
	out.seq = (*uint32)(unsafe.Pointer(uintptr(unsafe.Pointer(&data[0])) + 20))
	if !headerMatches(data, eventCapacity, eventFrameBytes) {
		for i := range data {
			data[i] = 0
		}
		copy(data[0:4], ringMagic)
		binary.LittleEndian.PutUint16(data[4:6], ringABI)
		binary.LittleEndian.PutUint16(data[6:8], 1)
		binary.LittleEndian.PutUint32(data[12:16], eventFrameBytes)
		binary.LittleEndian.PutUint32(data[16:20], eventCapacity)
	}
	return out, nil
}

func headerMatches(data []byte, capacity, frameBytes uint32) bool {
	if len(data) < ringHeaderBytes || string(data[0:4]) != ringMagic {
		return false
	}
	if binary.LittleEndian.Uint16(data[4:6]) != ringABI {
		return false
	}
	return binary.LittleEndian.Uint32(data[12:16]) == frameBytes && binary.LittleEndian.Uint32(data[16:20]) == capacity
}

func captureReady(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	header := make([]byte, ringHeaderBytes)
	n, err := file.Read(header)
	if err != nil || n != len(header) {
		return false
	}
	if !headerMatches(header, binary.LittleEndian.Uint32(header[16:20]), 32) {
		return false
	}
	capacity := binary.LittleEndian.Uint32(header[16:20])
	return capacity > 0 && capacity&(capacity-1) == 0
}

func (r *ring) write(ev event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	seq := atomic.LoadUint32(r.seq)
	index := seq & (r.capacity - 1)
	off := ringHeaderBytes + int(index)*eventFrameBytes
	putEvent(r.data[off:off+eventFrameBytes], ev)
	atomic.StoreUint32(r.seq, seq+1)
}

func (r *ring) close() {
	if r == nil {
		return
	}
	_ = syscall.Munmap(r.data)
	_ = r.file.Close()
}

func putEvent(dst []byte, ev event) {
	for i := range dst {
		dst[i] = 0
	}
	binary.LittleEndian.PutUint16(dst[0:2], ev.Kind)
	binary.LittleEndian.PutUint16(dst[2:4], ev.Code)
	binary.LittleEndian.PutUint32(dst[4:8], uint32(ev.Value))
	binary.LittleEndian.PutUint32(dst[8:12], ev.TimeMS)
	dst[12] = ev.MIDIStatus
	dst[13] = ev.Data1
	dst[14] = ev.Data2
	dst[15] = ev.Port
	dst[16] = ev.Deck
}

func decodeEvent(src []byte) event {
	return event{
		Kind:       binary.LittleEndian.Uint16(src[0:2]),
		Code:       binary.LittleEndian.Uint16(src[2:4]),
		Value:      int32(binary.LittleEndian.Uint32(src[4:8])),
		TimeMS:     binary.LittleEndian.Uint32(src[8:12]),
		MIDIStatus: src[12],
		Data1:      src[13],
		Data2:      src[14],
		Port:       src[15],
		Deck:       src[16],
	}
}

func readEventRing(path string) (uint32, []event, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, nil, err
	}
	if len(data) < ringHeaderBytes || !headerMatches(data, eventCapacity, eventFrameBytes) {
		return 0, nil, os.ErrInvalid
	}
	seq := binary.LittleEndian.Uint32(data[20:24])
	count := seq
	if count > eventCapacity {
		count = eventCapacity
	}
	start := seq - count
	out := make([]event, 0, count)
	for i := uint32(0); i < count; i++ {
		index := (start + i) & (eventCapacity - 1)
		off := ringHeaderBytes + int(index)*eventFrameBytes
		out = append(out, decodeEvent(data[off:off+eventFrameBytes]))
	}
	return seq, out, nil
}
