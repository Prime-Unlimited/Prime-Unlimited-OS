package main

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestAudioRingBrokerScopesReadOnlyDescriptor(t *testing.T) {
	s, root, item, record := serviceAPIFixture(t)
	item.Service = &serviceSpec{Binary: item.Service.Binary, SHA256: item.Service.SHA256, Capability: "deck-audio"}
	saveServiceFixture(t, root, item)
	s.catalog.Catalog.Mods[0].Service = item.Service
	shortRun, err := os.MkdirTemp("/tmp", "pl-ring-broker-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(shortRun) })
	serviceRunBase = shortRun
	oldPath := audioRingPath
	audioRingPath = filepath.Join(t.TempDir(), "output-ring")
	t.Cleanup(func() { audioRingPath = oldPath })
	ringFile, err := os.OpenFile(audioRingPath, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := ringFile.Truncate(audioRingBytes); err != nil {
		t.Fatal(err)
	}
	if _, err := ringFile.WriteAt([]byte("PLO1"), 0); err != nil {
		t.Fatal(err)
	}
	ringFile.Close()
	listener, err := startAudioRingBroker(s)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	request := func(token string) (byte, []int) {
		t.Helper()
		conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: audioRingSocketPath(), Net: "unix"})
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
		if _, err := conn.Write([]byte(token + "\n")); err != nil {
			t.Fatal(err)
		}
		var reply [1]byte
		oob := make([]byte, syscall.CmsgSpace(4))
		n, oobn, _, _, err := conn.ReadMsgUnix(reply[:], oob)
		if err != nil || n != 1 {
			t.Fatalf("broker reply: %d %v", n, err)
		}
		messages, err := syscall.ParseSocketControlMessage(oob[:oobn])
		if err != nil {
			t.Fatal(err)
		}
		var fds []int
		for _, message := range messages {
			got, parseErr := syscall.ParseUnixRights(&message)
			if parseErr != nil {
				t.Fatal(parseErr)
			}
			fds = append(fds, got...)
		}
		return reply[0], fds
	}
	if reply, fds := request(strings.Repeat("0", 64)); reply != 0 || len(fds) != 0 {
		t.Fatal("unauthorized ring access")
	}
	reply, fds := request(record.Credentials.BrokerToken)
	if reply != 1 || len(fds) != 1 {
		t.Fatalf("authorized descriptor: reply=%d fds=%d", reply, len(fds))
	}
	var magic [4]byte
	file := os.NewFile(uintptr(fds[0]), "ring")
	if _, err := file.ReadAt(magic[:], 0); err != nil || string(magic[:]) != "PLO1" {
		t.Fatalf("wrong descriptor: %q %v", magic, err)
	}
	file.Close()
	if err := os.Chmod(audioRingPath, 0o644); err != nil {
		t.Fatal(err)
	}
	if reply, fds := request(record.Credentials.BrokerToken); reply != 0 || len(fds) != 0 {
		t.Fatal("world-readable ring was granted")
	}
	if err := os.Chmod(audioRingPath, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(audioRingPath, audioRingPath+".real"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(audioRingPath+".real", audioRingPath); err != nil {
		t.Fatal(err)
	}
	if reply, fds := request(record.Credentials.BrokerToken); reply != 0 || len(fds) != 0 {
		t.Fatal("symlinked ring was granted")
	}
	if err := os.Remove(audioRingPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(audioRingPath+".real", audioRingPath); err != nil {
		t.Fatal(err)
	}
	item.Service.Capability = "deck-telemetry"
	saveServiceFixture(t, root, item)
	s.catalog.Catalog.Mods[0].Service = item.Service
	if reply, fds := request(record.Credentials.BrokerToken); reply != 0 || len(fds) != 0 {
		t.Fatal("deck-only service received audio descriptor")
	}
	item.Service.Capability = "deck-audio"
	saveServiceFixture(t, root, item)
	s.catalog.Catalog.Mods[0].Service = item.Service
	item.Enabled = false
	saveServiceFixture(t, root, item)
	if reply, fds := request(record.Credentials.BrokerToken); reply != 0 || len(fds) != 0 {
		t.Fatal("disabled service retained ring access")
	}
}
