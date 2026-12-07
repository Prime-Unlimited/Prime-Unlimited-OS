package main

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

const stemRingBytes = 64 + 16384*8

var stemRingPath = "/dev/shm/prime-link-local-stem"

func stemRingSocketPath() string {
	return filepath.Join(serviceRunBase, "prime-link-stem-ring.sock")
}

func (s *server) serveStemRingClient(conn *net.UnixConn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	var request [65]byte
	if _, err := io.ReadFull(conn, request[:]); err != nil || request[64] != '\n' ||
		!s.ringAuthorized(string(request[:64]), "prime-link-audio", "prime-link") {
		_, _, _ = conn.WriteMsgUnix([]byte{0}, nil, nil)
		return
	}
	file, err := openStemRing()
	if err != nil {
		_, _, _ = conn.WriteMsgUnix([]byte{0}, nil, nil)
		return
	}
	defer file.Close()
	_, _, _ = conn.WriteMsgUnix([]byte{1}, syscall.UnixRights(int(file.Fd())), nil)
}

func openStemRing() (*os.File, error) {
	fd, err := syscall.Open(stemRingPath, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), stemRingPath)
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 || info.Size() != stemRingBytes {
		file.Close()
		return nil, errors.New("invalid local stem ring")
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uint32(os.Geteuid()) {
		file.Close()
		return nil, errors.New("local stem ring owner mismatch")
	}
	var header [20]byte
	if _, err := file.ReadAt(header[:], 0); err != nil || string(header[:4]) != "PLS1" ||
		binary.LittleEndian.Uint16(header[4:6]) != 1 ||
		binary.LittleEndian.Uint16(header[6:8]) != 2 ||
		binary.LittleEndian.Uint32(header[8:12]) != 44100 ||
		binary.LittleEndian.Uint32(header[12:16]) != 8 ||
		binary.LittleEndian.Uint32(header[16:20]) != 16384 {
		file.Close()
		return nil, errors.New("local stem ring header mismatch")
	}
	return file, nil
}

func startStemRingBroker(s *server) (*net.UnixListener, error) {
	if err := ensureTraverseDirectory(serviceRunBase); err != nil {
		return nil, err
	}
	path := stemRingSocketPath()
	if info, err := os.Lstat(path); err == nil {
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok || stat.Uid != uint32(os.Geteuid()) || info.Mode()&os.ModeSocket == 0 {
			return nil, errors.New("unsafe local stem broker socket")
		}
		if probe, dialErr := net.DialTimeout("unix", path, 200*time.Millisecond); dialErr == nil {
			probe.Close()
			return nil, errors.New("local stem broker already active")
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
				go func() { defer func() { <-slots }(); s.serveStemRingClient(conn) }()
			default:
				conn.Close()
			}
		}
	}()
	return listener, nil
}
