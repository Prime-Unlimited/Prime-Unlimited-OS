// Package runtimeclient speaks the Prime runtime broker.
// Mods discover capabilities, subscribe to them, and release them.
// The same calls serve every mod. There is no per-mod entry point.
package runtimeclient

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"sync"
	"syscall"
	"time"
)

const lineLimit = 4096

// Capability is one entry from the broker table.
type Capability struct {
	ID          string `json:"id"`
	Class       string `json:"class"`
	Sharing     string `json:"sharing"`
	Restart     string `json:"restart"`
	Since       string `json:"since"`
	Implemented bool   `json:"implemented"`
}

// Need is one capability a mod asks to hold.
type Need struct {
	ID   string `json:"id"`
	Mode string `json:"mode,omitempty"`
}

type request struct {
	Op           string `json:"op"`
	Mod          string `json:"mod,omitempty"`
	ABI          string `json:"abi,omitempty"`
	Token        string `json:"token,omitempty"`
	ID           string `json:"id,omitempty"`
	Capabilities []Need `json:"capabilities,omitempty"`
}

type response struct {
	Op           string       `json:"op"`
	OK           bool         `json:"ok"`
	Error        string       `json:"error"`
	ID           string       `json:"id"`
	Granted      []string     `json:"granted"`
	Restart      string       `json:"restart"`
	Version      string       `json:"version"`
	Capabilities []Capability `json:"capabilities"`
}

// Client is one broker connection. Subscriptions live only as long as it does.
type Client struct {
	conn      *net.UnixConn
	token     string
	mu        chan struct{}
	closed    chan struct{}
	closeOnce sync.Once
	pending   []byte
}

// Dial connects to the broker socket. token is the 64-character hex broker token.
func Dial(socketPath, token string) (*Client, error) {
	conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: socketPath, Net: "unix"})
	if err != nil {
		return nil, err
	}
	return &Client{conn: conn, token: token, mu: make(chan struct{}, 1), closed: make(chan struct{})}, nil
}

// KeepAlive sends pong often enough that the broker does not drop the connection.
// The production broker closes a quiet client after two 500ms read deadlines.
func (c *Client) KeepAlive(every time.Duration) {
	if every <= 0 {
		return
	}
	go func() {
		ticker := time.NewTicker(every)
		defer ticker.Stop()
		for {
			select {
			case <-c.closed:
				return
			case <-ticker.C:
				if _, _, err := c.roundTrip(request{Op: "pong"}); err != nil {
					return
				}
			}
		}
	}()
}

// Close drops the connection and every subscription it held.
func (c *Client) Close() error {
	var err error
	c.closeOnce.Do(func() {
		close(c.closed)
		err = c.conn.Close()
	})
	return err
}

// Discover returns the broker version and the capability table.
func (c *Client) Discover() (string, []Capability, error) {
	resp, files, err := c.roundTrip(request{Op: "list", Token: c.token})
	closeFiles(files)
	if err != nil {
		return "", nil, err
	}
	if err := brokerError(resp); err != nil {
		return "", nil, err
	}
	return resp.Version, resp.Capabilities, nil
}

// Subscribe grants every need and then subscribes each one.
// A failed subscribe releases the whole mod.
func (c *Client) Subscribe(mod, abi string, needs []Need) error {
	if abi != "1" {
		return errors.New("runtime abi mismatch")
	}
	if !validMod(mod) || len(needs) == 0 || len(needs) > 16 {
		return errors.New("runtime request refused")
	}
	resp, files, err := c.roundTrip(request{Op: "grant", Mod: mod, ABI: abi, Token: c.token, Capabilities: needs})
	closeFiles(files)
	if err != nil {
		return err
	}
	if err := brokerError(resp); err != nil {
		return err
	}
	for _, need := range needs {
		resp, files, err = c.roundTrip(request{Op: "subscribe", Mod: mod, ID: need.ID, Token: c.token})
		closeFiles(files)
		if err != nil || !resp.OK {
			_ = c.Release(mod)
			if err != nil {
				return err
			}
			return brokerError(resp)
		}
	}
	return nil
}

// Release drops the mod's grant and the subscriptions on this connection.
func (c *Client) Release(mod string) error {
	if !validMod(mod) {
		return errors.New("runtime request refused")
	}
	resp, files, err := c.roundTrip(request{Op: "release", Mod: mod, Token: c.token})
	closeFiles(files)
	if err != nil {
		return err
	}
	return brokerError(resp)
}

// Attach passes the read-only ring files for a mod that already holds a grant.
// The caller closes the returned files.
func (c *Client) Attach(mod string) ([]string, []*os.File, error) {
	if !validMod(mod) {
		return nil, nil, errors.New("runtime request refused")
	}
	resp, files, err := c.roundTrip(request{Op: "attach", Mod: mod, Token: c.token})
	if err != nil {
		closeFiles(files)
		return nil, nil, err
	}
	if err := brokerError(resp); err != nil {
		closeFiles(files)
		return nil, nil, err
	}
	return resp.Granted, files, nil
}

func (c *Client) roundTrip(payload request) (response, []*os.File, error) {
	select {
	case c.mu <- struct{}{}:
	case <-c.closed:
		return response{}, nil, errors.New("runtime request refused")
	}
	defer func() { <-c.mu }()
	data, err := json.Marshal(payload)
	if err != nil || len(data) > lineLimit-1 {
		return response{}, nil, errors.New("runtime request refused")
	}
	if _, err := c.conn.Write(append(data, '\n')); err != nil {
		return response{}, nil, err
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		if err := c.conn.SetReadDeadline(deadline); err != nil {
			return response{}, nil, err
		}
		line, files, err := c.readMsg()
		if err != nil {
			closeFiles(files)
			return response{}, nil, err
		}
		var resp response
		if json.Unmarshal(line, &resp) != nil {
			closeFiles(files)
			return response{}, nil, errors.New("runtime request refused")
		}
		if resp.Op == "heartbeat" {
			closeFiles(files)
			continue
		}
		_ = c.conn.SetReadDeadline(time.Time{})
		return resp, files, nil
	}
}

func brokerError(resp response) error {
	if resp.OK {
		return nil
	}
	switch resp.Error {
	case "capability not implemented", "capability unknown", "capability conflict", "runtime abi mismatch", "restart required":
		return errors.New(resp.Error)
	default:
		return errors.New("runtime request refused")
	}
}

func validMod(name string) bool {
	if name == "" || len(name) > 64 {
		return false
	}
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '+' || r == '-' {
			continue
		}
		return false
	}
	return true
}

func (c *Client) readMsg() ([]byte, []*os.File, error) {
	buf := make([]byte, 512)
	oob := make([]byte, syscall.CmsgSpace(256))
	line := c.pending
	c.pending = nil
	var files []*os.File
	for {
		if i := indexByte(line, '\n'); i >= 0 {
			c.pending = append([]byte(nil), line[i+1:]...)
			return line[:i], files, nil
		}
		n, oobn, _, _, err := c.conn.ReadMsgUnix(buf, oob)
		if oobn > 0 {
			got, parseErr := filesFromRights(oob[:oobn])
			if parseErr != nil {
				closeFiles(files)
				closeFiles(got)
				return nil, nil, parseErr
			}
			files = append(files, got...)
		}
		if n > 0 {
			line = append(line, buf[:n]...)
		}
		if len(line) > lineLimit {
			closeFiles(files)
			return nil, nil, errors.New("runtime request refused")
		}
		if err != nil {
			closeFiles(files)
			return nil, nil, err
		}
		if n == 0 && oobn == 0 {
			closeFiles(files)
			return nil, nil, errors.New("runtime request refused")
		}
	}
}

func filesFromRights(oob []byte) ([]*os.File, error) {
	msgs, err := syscall.ParseSocketControlMessage(oob)
	if err != nil {
		return nil, err
	}
	var files []*os.File
	for _, msg := range msgs {
		fds, err := syscall.ParseUnixRights(&msg)
		if err != nil {
			closeFiles(files)
			return nil, err
		}
		for _, fd := range fds {
			files = append(files, os.NewFile(uintptr(fd), "runtime"))
		}
	}
	return files, nil
}

func closeFiles(files []*os.File) {
	for _, file := range files {
		if file != nil {
			_ = file.Close()
		}
	}
}

func indexByte(buf []byte, needle byte) int {
	for i, b := range buf {
		if b == needle {
			return i
		}
	}
	return -1
}
