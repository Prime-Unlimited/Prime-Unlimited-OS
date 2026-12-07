package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestStemRingBrokerRejectsUnsafeObject(t *testing.T) {
	old := stemRingPath
	stemRingPath = filepath.Join(t.TempDir(), "stem")
	t.Cleanup(func() { stemRingPath = old })
	file, err := os.OpenFile(stemRingPath, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(stemRingBytes); err != nil {
		t.Fatal(err)
	}
	header := make([]byte, 20)
	copy(header, "PLS1")
	binary.LittleEndian.PutUint16(header[4:6], 1)
	binary.LittleEndian.PutUint16(header[6:8], 2)
	binary.LittleEndian.PutUint32(header[8:12], 44100)
	binary.LittleEndian.PutUint32(header[12:16], 8)
	binary.LittleEndian.PutUint32(header[16:20], 16384)
	if _, err := file.WriteAt(header, 0); err != nil {
		t.Fatal(err)
	}
	file.Close()
	read, err := openStemRing()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := read.WriteAt([]byte{1}, 0); err == nil {
		t.Fatal("stem descriptor was writable")
	}
	read.Close()
	if err := os.Chmod(stemRingPath, 0o644); err != nil {
		t.Fatal(err)
	}
	if read, err := openStemRing(); err == nil {
		read.Close()
		t.Fatal("permissive stem ring accepted")
	}
	if err := os.Remove(stemRingPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(t.TempDir(), "target"), stemRingPath); err != nil {
		t.Fatal(err)
	}
	if read, err := openStemRing(); err == nil {
		read.Close()
		t.Fatal("symlinked stem ring accepted")
	}
}

func TestStemSocketProvisionedOnlyForPrimeLinkIdentity(t *testing.T) {
	for _, id := range []string{"launch-test", "prime-link"} {
		t.Run(id, func(t *testing.T) {
			mockServices(t)
			root, item := serviceFixture(t)
			if id == "prime-link" {
				oldParent := filepath.Join(root, "mods", "installed", item.ID)
				newParent := filepath.Join(root, "mods", "installed", id)
				if err := os.Rename(oldParent, newParent); err != nil {
					t.Fatal(err)
				}
				item.Root = filepath.Join("mods", "installed", id, item.Version)
			}
			item.ID = id
			item.Service.Capability = "prime-link-audio"
			saveServiceFixture(t, root, item)
			if err := reconcileServices(root); err != nil {
				t.Fatal(err)
			}
			record, err := loadServiceRecord(root, id)
			if err != nil {
				t.Fatal(err)
			}
			if id == "prime-link" {
				if record.Credentials.StemAudioSocket != stemRingSocketPath() ||
					record.Credentials.RemoteAudioSocket != remoteRingSocketPath() ||
					record.Credentials.AudioSource != "" {
					t.Fatal("Prime Link socket missing or sender unexpectedly enabled")
				}
			} else if record.Credentials.StemAudioSocket != "" || record.Credentials.RemoteAudioSocket != "" {
				t.Fatal("unrelated service received Prime Link ring sockets")
			}
		})
	}
}
