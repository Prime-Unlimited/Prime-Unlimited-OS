package audio

import (
	"errors"
	"net"
	"os"
	"syscall"
	"time"
)

// AttachOutputRing authenticates to the root-owned Modloader Unix broker and
// receives one read-only descriptor. The scoped token is sent only over the
// local socket and never appears in process arguments or a URL.
func AttachOutputRing(socketPath, token string) (*Ring, error) {
	file, err := requestRingDescriptor(socketPath, token)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return MapOutputRing(file)
}

// AttachRemoteRing receives a scoped writable FD from the remote input
// broker. It does not open the root-owned ring path by name.
func AttachRemoteRing(socketPath, token string) (*RemoteRingWriter, error) {
	file, err := requestRingDescriptor(socketPath, token)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return MapRemoteRingWriter(file)
}

// AttachStemRing receives only a read-only calibrated local-stem descriptor.
func AttachStemRing(socketPath, token string) (*StemRing, error) {
	file, err := requestRingDescriptor(socketPath, token)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return MapStemRing(file)
}

func requestRingDescriptor(socketPath, token string) (*os.File, error) {
	if socketPath == "" || len(token) != 64 {
		return nil, errors.New("invalid audio broker credentials")
	}
	for _, c := range token {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return nil, errors.New("invalid audio broker token")
		}
	}
	conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: socketPath, Net: "unix"})
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if n, err := conn.Write([]byte(token + "\n")); err != nil || n != 65 {
		return nil, errors.New("audio broker request failed")
	}
	var data [1]byte
	oob := make([]byte, syscall.CmsgSpace(4))
	n, oobn, flags, _, err := conn.ReadMsgUnix(data[:], oob)
	if err != nil {
		return nil, err
	}
	messages, err := syscall.ParseSocketControlMessage(oob[:oobn])
	if err != nil {
		return nil, err
	}
	var descriptors []int
	for _, message := range messages {
		fds, parseErr := syscall.ParseUnixRights(&message)
		if parseErr != nil {
			for _, fd := range descriptors {
				_ = syscall.Close(fd)
			}
			return nil, parseErr
		}
		descriptors = append(descriptors, fds...)
	}
	if n != 1 || data[0] != 1 || flags&syscall.MSG_CTRUNC != 0 {
		for _, fd := range descriptors {
			_ = syscall.Close(fd)
		}
		return nil, errors.New("audio ring access denied")
	}
	if len(descriptors) != 1 {
		for _, fd := range descriptors {
			_ = syscall.Close(fd)
		}
		return nil, errors.New("expected one audio ring descriptor")
	}
	syscall.CloseOnExec(descriptors[0])
	return os.NewFile(uintptr(descriptors[0]), "prime-link-audio-ring"), nil
}
