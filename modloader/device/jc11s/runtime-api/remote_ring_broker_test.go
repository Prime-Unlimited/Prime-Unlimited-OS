package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemoteRingRequiresPrimeLinkCapabilityAndIdentity(t *testing.T) {
	s, root, item, record := serviceAPIFixture(t)
	item.Service.Capability = "prime-link-audio"
	saveServiceFixture(t, root, item)
	s.catalog.Catalog.Mods[0].Service = item.Service
	if s.ringAuthorized(record.Credentials.BrokerToken, "prime-link-audio", "prime-link") {
		t.Fatal("different mod received Prime Link input")
	}
	if s.ringAuthorized(strings.Repeat("0", 64), "prime-link-audio", item.ID) {
		t.Fatal("invalid token received input")
	}
	item.Service.Capability = "deck-audio"
	saveServiceFixture(t, root, item)
	s.catalog.Catalog.Mods[0].Service = item.Service
	if s.ringAuthorized(record.Credentials.BrokerToken, "prime-link-audio", item.ID) {
		t.Fatal("deck-audio capability received writable input")
	}
}

func TestRemoteRingRejectsUnsafeExistingObject(t *testing.T) {
	old := remoteRingPath
	remoteRingPath = filepath.Join(t.TempDir(), "remote-ring")
	t.Cleanup(func() { remoteRingPath = old })
	file, err := openOrCreateRemoteRing()
	if err != nil {
		t.Fatal(err)
	}
	file.Close()
	file, err = os.OpenFile(remoteRingPath, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	var active [4]byte
	binary.LittleEndian.PutUint32(active[:], 1)
	if _, err := file.WriteAt(active[:], 20); err != nil {
		t.Fatal(err)
	}
	file.Close()
	file, err = openOrCreateRemoteRing()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.ReadAt(active[:], 20); err != nil || binary.LittleEndian.Uint32(active[:]) != 0 {
		t.Fatal("new session inherited active input")
	}
	file.Close()
	if err := os.Chmod(remoteRingPath, 0o644); err != nil {
		t.Fatal(err)
	}
	if file, err := openOrCreateRemoteRing(); err == nil {
		file.Close()
		t.Fatal("permissive input ring accepted")
	}
	if err := os.Remove(remoteRingPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(t.TempDir(), "target"), remoteRingPath); err != nil {
		t.Fatal(err)
	}
	if file, err := openOrCreateRemoteRing(); err == nil {
		file.Close()
		t.Fatal("symlinked input ring accepted")
	}
}
