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

const remoteRingBytes = 40 + 16384*8

var remoteRingPath = "/dev/shm/prime-link-remote-audio"

func remoteRingSocketPath() string {
	return filepath.Join(serviceRunBase, "prime-link-remote-ring.sock")
}

func (s *server) serveRemoteRingClient(conn *net.UnixConn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	var request [65]byte
	if _, err := io.ReadFull(conn, request[:]); err != nil || request[64] != '\n' ||
		!s.ringAuthorized(string(request[:64]), "prime-link-audio", "prime-link") {
		_, _, _ = conn.WriteMsgUnix([]byte{0}, nil, nil)
		return
	}
	file, err := openOrCreateRemoteRing()
	if err != nil {
		_, _, _ = conn.WriteMsgUnix([]byte{0}, nil, nil)
		return
	}
	defer file.Close()
	_, _, _ = conn.WriteMsgUnix([]byte{1}, syscall.UnixRights(int(file.Fd())), nil)
}

func openOrCreateRemoteRing() (*os.File, error) {
	fd, err := syscall.Open(remoteRingPath,
		syscall.O_CREAT|syscall.O_EXCL|syscall.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0o600)
	created := err == nil
	if errors.Is(err, syscall.EEXIST) {
		fd, err = syscall.Open(remoteRingPath,
			syscall.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	}
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), remoteRingPath)
	if created {
		if err := file.Truncate(remoteRingBytes); err != nil {
			file.Close()
			_ = os.Remove(remoteRingPath)
			return nil, err
		}
		header := make([]byte, 40)
		copy(header, "PLR1")
		binary.LittleEndian.PutUint32(header[4:8], 1)
		binary.LittleEndian.PutUint32(header[8:12], 44100)
		binary.LittleEndian.PutUint32(header[12:16], 2)
		binary.LittleEndian.PutUint32(header[16:20], 16384)
		if _, err := file.WriteAt(header, 0); err != nil {
			file.Close()
			_ = os.Remove(remoteRingPath)
			return nil, err
		}
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 ||
		info.Size() != remoteRingBytes {
		file.Close()
		return nil, errors.New("invalid remote ring")
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uint32(os.Geteuid()) {
		file.Close()
		return nil, errors.New("remote ring owner mismatch")
	}
	var header [20]byte
	if _, err := file.ReadAt(header[:], 0); err != nil || string(header[:4]) != "PLR1" ||
		binary.LittleEndian.Uint32(header[4:8]) != 1 ||
		binary.LittleEndian.Uint32(header[8:12]) != 44100 ||
		binary.LittleEndian.Uint32(header[12:16]) != 2 ||
		binary.LittleEndian.Uint32(header[16:20]) != 16384 {
		file.Close()
		return nil, errors.New("remote ring header mismatch")
	}
	// A fresh descriptor request never inherits an active input from a prior
	// service session or a Modloader restart.
	var inactive [4]byte
	if _, err := file.WriteAt(inactive[:], 20); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

func startRemoteRingBroker(s *server) (*net.UnixListener, error) {
	if err := ensureTraverseDirectory(serviceRunBase); err != nil {
		return nil, err
	}
	path := remoteRingSocketPath()
	if info, err := os.Lstat(path); err == nil {
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok || stat.Uid != uint32(os.Geteuid()) || info.Mode()&os.ModeSocket == 0 {
			return nil, errors.New("unsafe remote broker socket")
		}
		if probe, dialErr := net.DialTimeout("unix", path, 200*time.Millisecond); dialErr == nil {
			probe.Close()
			return nil, errors.New("remote broker already active")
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
				go func() { defer func() { <-slots }(); s.serveRemoteRingClient(conn) }()
			default:
				conn.Close()
			}
		}
	}()
	return listener, nil
}
