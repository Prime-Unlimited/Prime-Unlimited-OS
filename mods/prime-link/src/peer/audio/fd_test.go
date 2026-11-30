package audio

import (
	"encoding/binary"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestAttachOutputRingReceivesDescriptor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ring")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := file.Truncate(ringBytes); err != nil {
		t.Fatal(err)
	}
	header := make([]byte, headerBytes)
	copy(header, "PLO1")
	binary.LittleEndian.PutUint16(header[4:6], 1)
	binary.LittleEndian.PutUint16(header[6:8], channels)
	binary.LittleEndian.PutUint32(header[8:12], rate)
	binary.LittleEndian.PutUint32(header[12:16], frameBytes)
	binary.LittleEndian.PutUint32(header[16:20], capacity)
	if _, err := file.WriteAt(header, 0); err != nil {
		t.Fatal(err)
	}
	socketFile, err := os.CreateTemp("/tmp", "pl-audio-*.sock")
	if err != nil {
		t.Fatal(err)
	}
	socket := socketFile.Name()
	_ = socketFile.Close()
	_ = os.Remove(socket)
	t.Cleanup(func() { _ = os.Remove(socket) })
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	token := strings.Repeat("a", 64)
	done := make(chan error, 1)
	go func() {
		conn, acceptErr := listener.AcceptUnix()
		if acceptErr != nil {
			done <- acceptErr
			return
		}
		defer conn.Close()
		var request [65]byte
		_, readErr := conn.Read(request[:])
		if readErr != nil || string(request[:]) != token+"\n" {
			done <- readErr
			return
		}
		_, _, writeErr := conn.WriteMsgUnix([]byte{1}, syscall.UnixRights(int(file.Fd())), nil)
		done <- writeErr
	}()
	ring, err := AttachOutputRing(socket, token)
	if err != nil {
		t.Fatal(err)
	}
	defer ring.Close()
	if seq, err := ring.CurrentSequence(); err != nil || seq != 0 {
		t.Fatalf("attached ring: %d %v", seq, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := AttachOutputRing(socket, "wrong"); err == nil {
		t.Fatal("accepted weak token")
	}
}
