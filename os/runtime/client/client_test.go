package runtimeclient

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestDiscoverSubscribeReleaseAndAttach(t *testing.T) {
	client, ops := startBroker(t, false, nil)
	version, caps, err := client.Discover()
	if err != nil || version != "0.1.1" || len(caps) != 1 || caps[0].ID != "midi.observe" || !caps[0].Implemented {
		t.Fatalf("discover: %q %#v %v", version, caps, err)
	}
	if err := client.Subscribe("meter", "1", []Need{{ID: "midi.observe", Mode: "shared"}}); err != nil {
		t.Fatal(err)
	}
	granted, files, err := client.Attach("meter")
	if err != nil || len(granted) != 1 || granted[0] != "midi.observe" || len(files) != 1 {
		t.Fatalf("attach: %#v %d %v", granted, len(files), err)
	}
	buf := make([]byte, 8)
	n, readErr := files[0].Read(buf)
	_ = files[0].Close()
	if readErr != nil || string(buf[:n]) != "ring-ok" {
		t.Fatalf("ring: %q %v", buf[:n], readErr)
	}
	if err := client.Release("meter"); err != nil {
		t.Fatal(err)
	}
	if err := client.Subscribe("meter", "2", []Need{{ID: "midi.observe", Mode: "shared"}}); err == nil || err.Error() != "runtime abi mismatch" {
		t.Fatalf("abi: %v", err)
	}
	if got := ops.snapshot(); !sameOps(got, []string{"list", "grant", "subscribe", "attach", "release"}) {
		t.Fatalf("ops: %#v", got)
	}
}

func TestBrokerErrorStopsBeforeSubscribe(t *testing.T) {
	client, ops := startBroker(t, true, nil)
	err := client.Subscribe("meter", "1", []Need{{ID: "audio.process", Mode: "exclusive"}})
	if err == nil || err.Error() != "capability not implemented" {
		t.Fatalf("error: %v", err)
	}
	if got := ops.snapshot(); !sameOps(got, []string{"grant"}) {
		t.Fatalf("ops: %#v", got)
	}
}

func TestRejectedToken(t *testing.T) {
	dir := tempSockDir(t)
	token := strings.Repeat("ab", 32)
	sock := filepath.Join(dir, "b.sock")
	ln := listen(t, sock)
	go serveBroker(ln, token, filepath.Join(dir, "ring"), false, nil, nil)
	bad, err := Dial(sock, "nope")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bad.Close() })
	if _, _, err := bad.Discover(); err == nil || err.Error() != "runtime request refused" {
		t.Fatalf("token: %v", err)
	}
}

func TestKeepAlivePong(t *testing.T) {
	var pongs atomic.Int32
	client, _ := startBroker(t, false, &pongs)
	client.KeepAlive(20 * time.Millisecond)
	deadline := time.Now().Add(time.Second)
	for pongs.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if pongs.Load() < 2 {
		t.Fatalf("pongs: %d", pongs.Load())
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
}

type opLog struct {
	mu  sync.Mutex
	ops []string
}

func (o *opLog) add(op string) {
	o.mu.Lock()
	o.ops = append(o.ops, op)
	o.mu.Unlock()
}

func (o *opLog) snapshot() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	out := make([]string, len(o.ops))
	copy(out, o.ops)
	return out
}

func sameOps(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func tempSockDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/home/pi/.cache/go-tmp", "rt")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func listen(t *testing.T, sock string) *net.UnixListener {
	t.Helper()
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: sock, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	return ln
}

func startBroker(t *testing.T, rejectProcess bool, pongs *atomic.Int32) (*Client, *opLog) {
	t.Helper()
	dir := tempSockDir(t)
	token := strings.Repeat("ab", 32)
	ring := filepath.Join(dir, "ring")
	if err := os.WriteFile(ring, []byte("ring-ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	ops := &opLog{}
	sock := filepath.Join(dir, "b.sock")
	ln := listen(t, sock)
	go serveBroker(ln, token, ring, rejectProcess, ops, pongs)
	client, err := Dial(sock, token)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client, ops
}

func serveBroker(ln *net.UnixListener, token, ring string, rejectProcess bool, ops *opLog, pongs *atomic.Int32) {
	conn, err := ln.AcceptUnix()
	if err != nil {
		return
	}
	defer conn.Close()
	reader := bufio.NewReader(conn)
	for {
		raw, err := reader.ReadBytes('\n')
		if err != nil {
			return
		}
		var req map[string]any
		if json.Unmarshal(raw, &req) != nil {
			_, _ = conn.Write([]byte("{\"ok\":false}\n"))
			continue
		}
		op, _ := req["op"].(string)
		if op == "pong" {
			if pongs != nil {
				pongs.Add(1)
			}
			_, _ = conn.Write([]byte("{\"ok\":true}\n"))
			continue
		}
		if req["token"] != token {
			_, _ = conn.Write([]byte("{\"ok\":false}\n"))
			continue
		}
		if ops != nil {
			ops.add(op)
		}
		switch op {
		case "list":
			_, _ = conn.Write([]byte("{\"op\":\"heartbeat\",\"ok\":true}\n"))
			_, _ = conn.Write([]byte("{\"ok\":true,\"version\":\"0.1.1\",\"capabilities\":[{\"id\":\"midi.observe\",\"class\":\"observe\",\"sharing\":\"shared\",\"restart\":\"none\",\"since\":\"1.1.0\",\"implemented\":true}]}\n"))
		case "grant":
			body, _ := json.Marshal(req["capabilities"])
			if rejectProcess && strings.Contains(string(body), "audio.process") {
				_, _ = conn.Write([]byte("{\"ok\":false,\"error\":\"capability not implemented\",\"id\":\"audio.process\"}\n"))
				continue
			}
			_, _ = conn.Write([]byte("{\"ok\":true,\"granted\":[\"midi.observe\"],\"restart\":\"none\"}\n"))
		case "subscribe":
			_, _ = conn.Write([]byte("{\"ok\":true,\"id\":\"midi.observe\",\"restart\":\"none\"}\n"))
		case "release":
			_, _ = conn.Write([]byte("{\"ok\":true}\n"))
		case "attach":
			file, openErr := os.Open(ring)
			if openErr != nil {
				_, _ = conn.Write([]byte("{\"ok\":false,\"error\":\"restart required\"}\n"))
				continue
			}
			rights := syscall.UnixRights(int(file.Fd()))
			_, _, _ = conn.WriteMsgUnix([]byte("{\"ok\":true,\"granted\":[\"midi.observe\"],\"restart\":\"none\"}\n"), rights, nil)
			_ = file.Close()
		default:
			_, _ = conn.Write([]byte("{\"ok\":false,\"error\":\"capability unknown\"}\n"))
		}
	}
}
