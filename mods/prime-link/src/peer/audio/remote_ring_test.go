package audio

import (
	"encoding/binary"
	"os"
	"sync/atomic"
	"syscall"
	"testing"
	"unsafe"
)

func remoteFixture(t *testing.T) (*RemoteRingWriter, []byte) {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "remote-ring-")
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(remoteRingBytes); err != nil {
		t.Fatal(err)
	}
	data, err := syscall.Mmap(int(file.Fd()), 0, remoteRingBytes,
		syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Munmap(data); _ = file.Close() })
	copy(data[:4], "PLR1")
	binary.LittleEndian.PutUint32(data[4:8], 1)
	binary.LittleEndian.PutUint32(data[8:12], 44100)
	binary.LittleEndian.PutUint32(data[12:16], 2)
	binary.LittleEndian.PutUint32(data[16:20], remoteCapacity)
	writer, err := MapRemoteRingWriter(file)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = writer.Close() })
	return writer, data
}

func TestRemoteRingWriterKeepsOnlyContinuousRemotePCM(t *testing.T) {
	writer, data := remoteFixture(t)
	if err := writer.Activate(); err == nil {
		t.Fatal("activated before receiving remote audio")
	}
	pcm := make([]byte, 256*StereoFrameBytes)
	binary.LittleEndian.PutUint32(pcm[:4], 12345)
	frame := AudioFrame{Kind: AudioKindRemote, Sequence: 1, PCM: pcm}
	if err := writer.WriteRemote(frame); err != nil {
		t.Fatal(err)
	}
	if err := writer.Activate(); err != nil {
		t.Fatal(err)
	}
	if got := binary.LittleEndian.Uint32(data[remoteHeaderBytes:]); got != 12345 {
		t.Fatalf("remote sample = %d", got)
	}
	if got := atomic.LoadUint64((*uint64)(unsafe.Pointer(&data[24]))); got != 256 {
		t.Fatalf("write sequence = %d", got)
	}
	if got := atomic.LoadUint32((*uint32)(unsafe.Pointer(&data[20]))); got != 1 {
		t.Fatal("ring did not activate")
	}
	frame.Sequence, frame.SampleStart = 2, 256
	if err := writer.WriteRemote(frame); err != nil {
		t.Fatal(err)
	}
	frame.Sequence, frame.SampleStart = 4, 512
	if err := writer.WriteRemote(frame); err == nil {
		t.Fatal("accepted remote sequence gap")
	}
	if err := writer.Activate(); err == nil {
		t.Fatal("reactivated discontinuous stream")
	}
	if got := atomic.LoadUint32((*uint32)(unsafe.Pointer(&data[20]))); got != 0 {
		t.Fatal("ring remained active after discontinuity")
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteRemote(frame); err == nil {
		t.Fatal("accepted remote PCM after close")
	}
}
