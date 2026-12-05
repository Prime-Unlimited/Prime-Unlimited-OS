package main

import (
	"crypto/subtle"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

const audioRingBytes = 64 + 16384*32

var audioRingPath = "/dev/shm/prime-link-output"

func audioRingSocketPath() string { return filepath.Join(serviceRunBase, "prime-link-audio-ring.sock") }

// The root Modloader passes a read-only ring descriptor to an enabled,
// approved deck-audio service. No PCM bytes or root-owned path are exposed
// over HTTP, and the dynamic service never needs root filesystem privileges.
func (s *server) serveAudioRingClient(conn *net.UnixConn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	var request [65]byte
	if _, err := io.ReadFull(conn, request[:]); err != nil || request[64] != '\n' || !s.audioRingAuthorized(string(request[:64])) {
		_, _, _ = conn.WriteMsgUnix([]byte{0}, nil, nil)
		return
	}
	file, err := openAudioRing()
	if err != nil {
		_, _, _ = conn.WriteMsgUnix([]byte{0}, nil, nil)
		return
	}
	defer file.Close()
	_, _, _ = conn.WriteMsgUnix([]byte{1}, syscall.UnixRights(int(file.Fd())), nil)
}

func (s *server) audioRingAuthorized(token string) bool {
	return s.ringAuthorized(token, "deck-audio", "")
}

func (s *server) ringAuthorized(token, capability, modID string) bool {
	if len(token) != 64 {
		return false
	}
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	state, err := loadRegistry(filepath.Join(s.root, "registry", "state.json"))
	if err != nil {
		return false
	}
	safety, err := loadSafetyState(s.root)
	if err != nil || safety.SafeMode {
		return false
	}
	for id, item := range state.Mods {
		if (modID != "" && id != modID) || !item.Enabled || item.Service == nil ||
			item.Service.Capability != capability ||
			safety.Mods[id].Quarantined || !s.serviceApproved(item) {
			continue
		}
		record, err := loadServiceRecord(s.root, id)
		if err == nil && record.PackageSHA256 == item.PackageSHA256 &&
			subtle.ConstantTimeCompare([]byte(token), []byte(record.Credentials.BrokerToken)) == 1 {
			return true
		}
	}
	return false
}

func openAudioRing() (*os.File, error) {
	fd, err := syscall.Open(audioRingPath, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), audioRingPath)
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 || info.Size() != audioRingBytes {
		file.Close()
		return nil, errors.New("invalid output ring")
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uint32(os.Geteuid()) {
		file.Close()
		return nil, errors.New("output ring owner mismatch")
	}
	var magic [4]byte
	if _, err := file.ReadAt(magic[:], 0); err != nil || string(magic[:]) != "PLO1" {
		file.Close()
		return nil, errors.New("output ring header mismatch")
	}
	return file, nil
}

func startAudioRingBroker(s *server) (*net.UnixListener, error) {
	if err := ensureTraverseDirectory(serviceRunBase); err != nil {
		return nil, err
	}
	path := audioRingSocketPath()
	if info, err := os.Lstat(path); err == nil {
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok || stat.Uid != uint32(os.Geteuid()) || info.Mode()&os.ModeSocket == 0 {
			return nil, errors.New("unsafe audio broker socket")
		}
		if probe, dialErr := net.DialTimeout("unix", path, 200*time.Millisecond); dialErr == nil {
			probe.Close()
			return nil, errors.New("audio broker already active")
		}
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	listener.SetUnlinkOnClose(true)
	if err := os.Chmod(path, 0o666); err != nil {
		listener.Close()
		return nil, err
	}
	go func() {
		slots := make(chan struct{}, 8)
		for {
			conn, err := listener.AcceptUnix()
			if err != nil {
				return
			}
			select {
			case slots <- struct{}{}:
				go func() { defer func() { <-slots }(); s.serveAudioRingClient(conn) }()
			default:
				conn.Close()
			}
		}
	}()
	return listener, nil
}
