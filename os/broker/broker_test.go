package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "prime-runtime-broker-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

type fixture struct {
	t      *testing.T
	dir    string
	token  string
	broker *broker
	stop   chan struct{}
	conn   *net.UnixConn
}

func startBroker(t *testing.T, heartbeat time.Duration, overrides map[uint16]source) *fixture {
	t.Helper()
	dir := shortDir(t)
	token := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	service := &broker{
		root:        dir,
		sock:        filepath.Join(dir, "b.sock"),
		token:       token,
		runtimeSock: filepath.Join(dir, "r.sock"),
		captureSHM:  filepath.Join(dir, "cap"),
		eventSHM:    filepath.Join(dir, "ev"),
		heartbeat:   heartbeat,
		overrides:   overrides,
	}
	stop := make(chan struct{})
	errc := make(chan error, 1)
	go func() { errc <- service.serve(stop) }()
	waitUnix(t, service.sock)
	conn := dialUnix(t, service.sock)
	fix := &fixture{t: t, dir: dir, token: token, broker: service, stop: stop, conn: conn}
	t.Cleanup(func() {
		_ = conn.Close()
		close(stop)
		<-errc
	})
	return fix
}

func waitUnix(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		conn, err := net.Dial("unix", path)
		if err == nil {
			_ = conn.Close()
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("socket %s", path)
}

func dialUnix(t *testing.T, path string) *net.UnixConn {
	t.Helper()
	conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

func (f *fixture) call(req map[string]any) (response, []*os.File) {
	f.t.Helper()
	if _, ok := req["token"]; !ok {
		req["token"] = f.token
	}
	body, err := json.Marshal(req)
	if err != nil {
		f.t.Fatal(err)
	}
	if _, err := f.conn.Write(append(body, '\n')); err != nil {
		f.t.Fatal(err)
	}
	for {
		line, files, err := recvLine(f.conn)
		if err != nil {
			f.t.Fatal(err)
		}
		var resp response
		if err := json.Unmarshal(line, &resp); err != nil {
			f.t.Fatalf("response %q: %v", line, err)
		}
		if resp.Op == "heartbeat" {
			closeFiles(files)
			continue
		}
		return resp, files
	}
}

func recvLine(conn *net.UnixConn) ([]byte, []*os.File, error) {
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 8192)
	oob := make([]byte, 2048)
	raw, err := conn.SyscallConn()
	if err != nil {
		return nil, nil, err
	}
	var n, oobn int
	var recvErr error
	ctrlErr := raw.Read(func(fd uintptr) bool {
		var callErr error
		n, oobn, _, _, callErr = syscall.Recvmsg(int(fd), buf, oob, 0)
		if callErr == syscall.EAGAIN || callErr == syscall.EWOULDBLOCK {
			return false
		}
		recvErr = callErr
		return true
	})
	if ctrlErr != nil {
		return nil, nil, ctrlErr
	}
	if recvErr != nil {
		return nil, nil, recvErr
	}
	var files []*os.File
	if oobn > 0 {
		msgs, err := syscall.ParseSocketControlMessage(oob[:oobn])
		if err != nil {
			return nil, nil, err
		}
		for _, msg := range msgs {
			fds, err := syscall.ParseUnixRights(&msg)
			if err != nil {
				continue
			}
			for _, fd := range fds {
				files = append(files, os.NewFile(uintptr(fd), "ring"))
			}
		}
	}
	line := buf[:n]
	if i := bytes.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}
	return line, files, nil
}

func closeFiles(files []*os.File) {
	for _, file := range files {
		_ = file.Close()
	}
}

func writeCapture(t *testing.T, path string) {
	t.Helper()
	buf := make([]byte, ringHeaderBytes)
	copy(buf[0:4], ringMagic)
	binary.LittleEndian.PutUint16(buf[4:6], ringABI)
	binary.LittleEndian.PutUint16(buf[6:8], 8)
	binary.LittleEndian.PutUint32(buf[8:12], 44100)
	binary.LittleEndian.PutUint32(buf[12:16], 32)
	binary.LittleEndian.PutUint32(buf[16:20], 16384)
	if err := os.WriteFile(path, buf, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestListReportsImplementedCapture(t *testing.T) {
	fix := startBroker(t, 0, nil)
	info, err := os.Stat(fix.broker.sock)
	if err != nil || info.Mode().Perm() != 0o666 {
		t.Fatalf("service socket mode: %v %v", info, err)
	}
	dirInfo, err := os.Stat(filepath.Dir(fix.broker.sock))
	if err != nil || dirInfo.Mode().Perm() != 0o755 {
		t.Fatalf("service socket directory mode: %v %v", dirInfo, err)
	}
	resp, _ := fix.call(map[string]any{"op": "list"})
	if !resp.OK || resp.Version != version {
		t.Fatalf("list %#v", resp)
	}
	seen := map[string]capability{}
	for _, item := range resp.Capabilities {
		seen[item.ID] = item
	}
	for _, id := range []string{"audio.capture.observe", "audio.capture.primary", "midi.observe", "hw.controls", "ui.overlay", "system.notify", "mod.lifecycle"} {
		if !seen[id].Implemented {
			t.Fatalf("%s not implemented", id)
		}
	}
	for _, id := range []string{"audio.process", "audio.route", "midi.inject", "led.display"} {
		if seen[id].Implemented {
			t.Fatalf("%s should stay off", id)
		}
	}
	if seen["midi.observe"].Since != "1.1.0" || seen["hw.controls"].Since != "1.1.0" {
		t.Fatal("capture since")
	}
	refused := &broker{root: productionRoot, sock: filepath.Join(fix.dir, "x")}
	if err := refused.prepare(); err == nil || err.Error() != "listen refused" {
		t.Fatal(err)
	}
	refused = &broker{root: fix.dir, sock: productionSock, captureSHM: fix.broker.captureSHM, eventSHM: fix.broker.eventSHM}
	if err := refused.prepare(); err == nil || err.Error() != "root refused" {
		t.Fatal(err)
	}
}

func TestAudioGrantNeedsRingAndSocket(t *testing.T) {
	fix := startBroker(t, 0, nil)
	resp, _ := fix.call(map[string]any{
		"op": "grant", "mod": "meter", "abi": "1",
		"capabilities": []any{"audio.capture.observe"},
	})
	if resp.OK || resp.Error != "restart required" {
		t.Fatalf("missing ring %#v", resp)
	}
	writeCapture(t, fix.broker.captureSHM)
	resp, _ = fix.call(map[string]any{
		"op": "grant", "mod": "meter", "abi": "1",
		"capabilities": []any{"audio.capture.observe"},
	})
	if !resp.OK || len(resp.Granted) != 1 || resp.Restart != "none" {
		t.Fatalf("grant %#v", resp)
	}
	resp, _ = fix.call(map[string]any{"op": "subscribe", "mod": "meter", "id": "audio.capture.observe"})
	if resp.OK || resp.Error != "restart required" {
		t.Fatalf("missing runtime %#v", resp)
	}
	runtime := serveRuntime(t, fix.broker.runtimeSock)
	resp, _ = fix.call(map[string]any{"op": "subscribe", "mod": "meter", "id": "audio.capture.observe"})
	if !resp.OK {
		t.Fatalf("subscribe %#v", resp)
	}
	if runtime.subscribes != 1 {
		t.Fatalf("runtime subscribes %d", runtime.subscribes)
	}
	resp, _ = fix.call(map[string]any{"op": "unsubscribe", "mod": "meter", "id": "audio.capture.observe"})
	if !resp.OK || runtime.unsubscribes != 1 {
		t.Fatalf("unsubscribe %#v runtime %d", resp, runtime.unsubscribes)
	}
}

func TestSharingConflictAndABI(t *testing.T) {
	fix := startBroker(t, 0, nil)
	writeCapture(t, fix.broker.captureSHM)
	resp, _ := fix.call(map[string]any{
		"op": "grant", "mod": "dvs", "abi": "1",
		"capabilities": []any{map[string]string{"id": "audio.capture.primary", "mode": "shared"}},
	})
	if resp.Error != "capability conflict" || resp.ID != "audio.capture.primary" {
		t.Fatalf("loosen %#v", resp)
	}
	resp, _ = fix.call(map[string]any{
		"op": "grant", "mod": "dvs", "abi": "1",
		"capabilities": []any{"audio.capture.primary"},
	})
	if !resp.OK {
		t.Fatalf("primary %#v", resp)
	}
	other := dialUnix(t, fix.broker.sock)
	defer other.Close()
	second := &fixture{t: t, token: fix.token, conn: other}
	resp, _ = second.call(map[string]any{
		"op": "grant", "mod": "other", "abi": "1",
		"capabilities": []any{"audio.capture.primary"},
	})
	if resp.Error != "capability conflict" || resp.Holder != "dvs" {
		t.Fatalf("conflict %#v", resp)
	}
	resp, _ = fix.call(map[string]any{
		"op": "grant", "mod": "buttons", "abi": "1",
		"capabilities": []any{map[string]string{"id": "hw.controls", "mode": "exclusive"}},
	})
	if !resp.OK {
		t.Fatalf("exclusive observe %#v", resp)
	}
	resp, _ = second.call(map[string]any{
		"op": "grant", "mod": "other-hw", "abi": "1",
		"capabilities": []any{"hw.controls"},
	})
	if resp.Error != "capability conflict" || resp.Holder != "buttons" {
		t.Fatalf("shared blocked %#v", resp)
	}
	resp, _ = fix.call(map[string]any{
		"op": "grant", "mod": "bad", "abi": "2",
		"capabilities": []any{"ui.overlay"},
	})
	if resp.Error != "runtime abi mismatch" {
		t.Fatalf("abi %#v", resp)
	}
	resp, _ = fix.call(map[string]any{
		"op": "grant", "mod": "bad", "abi": "1",
		"capabilities": []any{"not.a.capability"},
	})
	if resp.Error != "capability unknown" {
		t.Fatalf("unknown %#v", resp)
	}
	resp, _ = fix.call(map[string]any{
		"op": "grant", "mod": "bad", "abi": "1",
		"capabilities": []any{"midi.inject"},
	})
	if resp.Error != "capability not implemented" || resp.ID != "midi.inject" {
		t.Fatalf("inject %#v", resp)
	}
}

func TestBadTokenLooksUngranted(t *testing.T) {
	fix := startBroker(t, 0, nil)
	resp, _ := fix.call(map[string]any{"op": "attach", "mod": "meter", "token": "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"})
	if resp.OK || resp.Error != "" {
		t.Fatalf("bad token %#v", resp)
	}
	resp, _ = fix.call(map[string]any{"op": "attach", "mod": "meter"})
	if resp.OK || resp.Error != "" {
		t.Fatalf("missing grant %#v", resp)
	}
}

func TestAttachOrdersFDsAndChecksUID(t *testing.T) {
	fix := startBroker(t, 0, nil)
	writeCapture(t, fix.broker.captureSHM)
	resp, _ := fix.call(map[string]any{
		"op": "grant", "mod": "meter", "abi": "1", "uid": 1,
		"capabilities": []any{"audio.capture.observe", "hw.controls"},
	})
	if !resp.OK {
		t.Fatalf("grant %#v", resp)
	}
	if os.Getuid() != 1 {
		resp, _ = fix.call(map[string]any{"op": "attach", "mod": "meter"})
		if resp.OK || resp.Error != "" {
			t.Fatalf("uid %#v", resp)
		}
	}
	resp, _ = fix.call(map[string]any{
		"op": "grant", "mod": "meter", "abi": "1", "uid": os.Getuid(),
		"capabilities": []any{"audio.capture.observe", "hw.controls"},
	})
	resp, files := fix.call(map[string]any{"op": "attach", "mod": "meter"})
	if !resp.OK || len(files) != 2 {
		t.Fatalf("attach %#v files %d", resp, len(files))
	}
	defer closeFiles(files)
	first := make([]byte, 20)
	second := make([]byte, 20)
	if _, err := files[0].Read(first); err != nil {
		t.Fatal(err)
	}
	if _, err := files[1].Read(second); err != nil {
		t.Fatal(err)
	}
	if string(first[0:4]) != ringMagic || binary.LittleEndian.Uint32(first[16:20]) != 16384 {
		t.Fatalf("audio fd %x", first)
	}
	if string(second[0:4]) != ringMagic || binary.LittleEndian.Uint32(second[16:20]) != eventCapacity {
		t.Fatalf("event fd %x", second)
	}
	info, err := os.Stat(fix.broker.eventSHM)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("event mode %v", info.Mode())
	}
}

func TestDynamicCaptureStartsAndStops(t *testing.T) {
	buttons := &fakeSource{}
	encoders := &fakeSource{}
	midi := &fakeSource{}
	hardware := &fakeSource{}
	fix := startBroker(t, 0, map[uint16]source{
		streamButton:   buttons,
		streamEncoder:  encoders,
		streamMIDI:     midi,
		streamHardware: hardware,
	})
	resp, _ := fix.call(map[string]any{
		"op": "grant", "mod": "panel", "abi": "1",
		"capabilities": []any{"hw.controls", "midi.observe"},
	})
	if !resp.OK {
		t.Fatalf("grant %#v", resp)
	}
	if buttons.Running() || midi.Running() {
		t.Fatal("sources armed before subscribe")
	}
	resp, _ = fix.call(map[string]any{"op": "subscribe", "mod": "panel", "id": "hw.controls"})
	if !resp.OK || !buttons.Running() || !encoders.Running() || !hardware.Running() || midi.Running() {
		t.Fatalf("hw arm %#v button %v midi %v", resp, buttons.Running(), midi.Running())
	}
	if !buttons.Push(event{Code: 42, Value: 1}) {
		t.Fatal("button push")
	}
	waitEvent(t, fix.broker.eventSHM, func(ev event) bool {
		return ev.Kind == streamButton && ev.Code == 42 && ev.Value == 1 && ev.Deck == 0
	})
	resp, _ = fix.call(map[string]any{"op": "subscribe", "mod": "panel", "id": "midi.observe"})
	if !resp.OK || !midi.Running() {
		t.Fatal("midi arm")
	}
	if !midi.Push(event{MIDIStatus: 0x95, Data1: 0x3C, Data2: 0x7F, Deck: 4}) {
		t.Fatal("midi push")
	}
	waitEvent(t, fix.broker.eventSHM, func(ev event) bool {
		return ev.Kind == streamMIDI && ev.MIDIStatus == 0x95 && ev.Data1 == 0x3C && ev.Deck == 0
	})
	if !hardware.Push(event{Kind: streamHardware, Code: 7, Deck: 2}) {
		t.Fatal("hardware push")
	}
	waitEvent(t, fix.broker.eventSHM, func(ev event) bool {
		return ev.Kind == streamHardware && ev.Code == 7 && ev.Deck == 2
	})
	other := dialUnix(t, fix.broker.sock)
	defer other.Close()
	second := &fixture{t: t, token: fix.token, conn: other}
	resp, _ = second.call(map[string]any{
		"op": "grant", "mod": "panel-2", "abi": "1",
		"capabilities": []any{"midi.observe"},
	})
	resp, _ = second.call(map[string]any{"op": "subscribe", "mod": "panel-2", "id": "midi.observe"})
	if !resp.OK {
		t.Fatal(resp.Error)
	}
	resp, _ = fix.call(map[string]any{"op": "unsubscribe", "mod": "panel", "id": "midi.observe"})
	if !resp.OK || !midi.Running() {
		t.Fatal("midi still needed")
	}
	resp, _ = second.call(map[string]any{"op": "unsubscribe", "mod": "panel-2", "id": "midi.observe"})
	if !resp.OK || midi.Running() {
		t.Fatal("midi still running")
	}
	if midi.Push(event{MIDIStatus: 0x95, Data1: 1, Data2: 1, Deck: 4}) {
		t.Fatal("midi accepted an event after the last subscriber")
	}
	resp, _ = fix.call(map[string]any{"op": "detach", "mod": "panel"})
	if !resp.OK || buttons.Running() || encoders.Running() || hardware.Running() {
		t.Fatal("detach left controls running")
	}
}

func TestDeviceReadersFollowSubscribers(t *testing.T) {
	fix := startBroker(t, 0, nil)
	buttonPath := filepath.Join(fix.dir, "buttons")
	midiPath := filepath.Join(fix.dir, "midi")
	hwPath := filepath.Join(fix.dir, "hw.sock")
	if err := syscall.Mkfifo(buttonPath, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(midiPath, 0o600); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(captureConfig{Buttons: buttonPath, MIDI: midiPath, Hardware: hwPath})
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(fix.dir, "os", "capture.json")
	if err := os.MkdirAll(filepath.Dir(configPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, append(body, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	resp, _ := fix.call(map[string]any{
		"op": "grant", "mod": "panel", "abi": "1",
		"capabilities": []any{"hw.controls", "midi.observe"},
	})
	if !resp.OK {
		t.Fatal(resp.Error)
	}
	resp, _ = fix.call(map[string]any{"op": "subscribe", "mod": "panel", "id": "hw.controls"})
	if !resp.OK {
		t.Fatal(resp.Error)
	}
	if _, err := openWrite(buttonPath, 200*time.Millisecond); err == nil {
		t.Fatal("loose capture.json opened a device")
	}
	if err := os.Chmod(configPath, 0o600); err != nil {
		t.Fatal(err)
	}
	resp, _ = fix.call(map[string]any{"op": "unsubscribe", "mod": "panel", "id": "hw.controls"})
	resp, _ = fix.call(map[string]any{"op": "subscribe", "mod": "panel", "id": "hw.controls"})
	if !resp.OK {
		t.Fatal(resp.Error)
	}
	writer := waitWrite(t, buttonPath)
	frame := make([]byte, inputEventSize())
	off := len(frame) - 8
	binary.LittleEndian.PutUint16(frame[off:], evKey)
	binary.LittleEndian.PutUint16(frame[off+2:], 9)
	binary.LittleEndian.PutUint32(frame[off+4:], 1)
	if _, err := writer.Write(frame); err != nil {
		t.Fatal(err)
	}
	_ = writer.Close()
	waitEvent(t, fix.broker.eventSHM, func(ev event) bool {
		return ev.Kind == streamButton && ev.Code == 9 && ev.Value == 1 && ev.Deck == 0
	})
	resp, _ = fix.call(map[string]any{"op": "unsubscribe", "mod": "panel", "id": "hw.controls"})
	if !resp.OK {
		t.Fatal(resp.Error)
	}
	if _, err := openWrite(buttonPath, 150*time.Millisecond); err == nil {
		t.Fatal("button reader stayed open")
	}
	ln, err := net.Listen("unix", hwPath)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	accepted := make(chan struct{})
	go func() {
		conn, err := ln.Accept()
		if err == nil {
			close(accepted)
			_ = conn.Close()
		}
	}()
	select {
	case <-accepted:
		t.Fatal("hardware dialed before subscribe")
	case <-time.After(150 * time.Millisecond):
	}
	resp, _ = fix.call(map[string]any{"op": "subscribe", "mod": "panel", "id": "hw.controls"})
	select {
	case <-accepted:
	case <-time.After(time.Second):
		t.Fatal("hardware did not dial")
	}
	resp, _ = fix.call(map[string]any{"op": "subscribe", "mod": "panel", "id": "midi.observe"})
	midiWriter := waitWrite(t, midiPath)
	if _, err := midiWriter.Write([]byte{0x95, 0x3C, 0x7F}); err != nil {
		t.Fatal(err)
	}
	_ = midiWriter.Close()
	waitEvent(t, fix.broker.eventSHM, func(ev event) bool {
		return ev.MIDIStatus == 0x95 && ev.Data1 == 0x3C && ev.Data2 == 0x7F && ev.Deck == 0
	})
}

func TestParsersKeepChannelFiveOffDeckFour(t *testing.T) {
	var notes []event
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	readMIDI(bytes.NewReader([]byte{0x95, 0x3C, 0x7F, 0x3E, 0x10}), ctx, func(ev event) {
		notes = append(notes, ev)
	})
	if len(notes) != 2 || notes[0].Deck != 0 || notes[1].Deck != 0 || notes[0].MIDIStatus != 0x95 || notes[1].MIDIStatus != 0x95 || notes[1].Data1 != 0x3E {
		t.Fatalf("midi %#v", notes)
	}
	button := make([]byte, 16)
	binary.LittleEndian.PutUint16(button[8:], evKey)
	binary.LittleEndian.PutUint16(button[10:], 4)
	binary.LittleEndian.PutUint32(button[12:], 1)
	ev, ok := parseInputEvent(button, streamButton, evKey)
	if !ok || ev.Code != 4 || ev.Value != 1 || ev.Deck != 0 {
		t.Fatalf("arm button %#v", ev)
	}
	encoder := make([]byte, 24)
	binary.LittleEndian.PutUint16(encoder[16:], evRel)
	binary.LittleEndian.PutUint16(encoder[18:], 1)
	value := int32(-3)
	binary.LittleEndian.PutUint32(encoder[20:], uint32(value))
	ev, ok = parseInputEvent(encoder, streamEncoder, evRel)
	if !ok || ev.Value != -3 || ev.Deck != 0 {
		t.Fatalf("encoder %#v", ev)
	}
}

func TestSilentPeerLosesCapture(t *testing.T) {
	buttons := &fakeSource{}
	fix := startBroker(t, 30*time.Millisecond, map[uint16]source{streamButton: buttons, streamEncoder: &fakeSource{}, streamHardware: &fakeSource{}})
	resp, _ := fix.call(map[string]any{
		"op": "grant", "mod": "panel", "abi": "1",
		"capabilities": []any{"hw.controls"},
	})
	resp, _ = fix.call(map[string]any{"op": "subscribe", "mod": "panel", "id": "hw.controls"})
	if !resp.OK || !buttons.Running() {
		t.Fatalf("subscribe %#v running %v", resp, buttons.Running())
	}
	deadline := time.Now().Add(time.Second)
	for buttons.Running() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if buttons.Running() {
		t.Fatal("silent peer kept the button source")
	}
}

func TestCatalogV3LeavesV2Alone(t *testing.T) {
	for _, name := range []string{"modloader/catalog/jc11s.json", "modloader/catalog/jp24.json"} {
		data, err := os.ReadFile(filepath.Join("../..", name))
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if json.Unmarshal(data, &doc) != nil || doc["schemaVersion"] != float64(2) {
			t.Fatalf("%s is no longer a v2 catalog", name)
		}
	}
	for _, name := range []string{"../../os/catalog/jc11s-v3.example.json", "../../os/catalog/jp24-v3.example.json"} {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := validateCatalogV3(data); err != nil {
			t.Fatal(err)
		}
	}
	bad := bytes.ReplaceAll(mustRead(t, "../../os/catalog/jc11s-v3.example.json"), []byte(`"mods"`), []byte(`"extra":1,"mods"`))
	if err := validateCatalogV3(bad); err == nil {
		t.Fatal("v3 accepted an unknown field")
	}
	loose := []byte(`{"schemaVersion":3,"model":"JC11S","mods":[{"id":"x","runtime":{"abi":"1","min":"1.1.0","restart":"none","capabilities":[{"id":"audio.capture.primary","mode":"shared"}]}}]}`)
	if err := validateCatalogV3(loose); err == nil || err.Error() != "capability conflict" {
		t.Fatalf("loosen %v", err)
	}
	inject := []byte(`{"schemaVersion":3,"model":"JP24","mods":[],"runtime":{"abi":"1","min":"1.1.0","restart":"none","capabilities":[{"id":"midi.inject","mode":"exclusive"}]}}`)
	if err := validateCatalogV3(inject); err == nil || err.Error() != "capability not implemented" {
		t.Fatalf("inject %v", err)
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func waitEvent(t *testing.T, path string, match func(event) bool) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		_, events, err := readEventRing(path)
		if err == nil {
			for _, ev := range events {
				if match(ev) {
					return
				}
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	_, events, _ := readEventRing(path)
	t.Fatalf("missing event in %#v", events)
}

func openWrite(path string, wait time.Duration) (*os.File, error) {
	deadline := time.Now().Add(wait)
	var last error
	for {
		fd, err := syscall.Open(path, syscall.O_WRONLY|syscall.O_NONBLOCK, 0)
		if err == nil {
			return os.NewFile(uintptr(fd), path), nil
		}
		last = err
		if time.Now().After(deadline) {
			return nil, last
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func waitWrite(t *testing.T, path string) *os.File {
	t.Helper()
	file, err := openWrite(path, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

type runtimeFake struct {
	subscribes   int
	unsubscribes int
}

func serveRuntime(t *testing.T, path string) *runtimeFake {
	t.Helper()
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	fake := &runtimeFake{}
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			head := make([]byte, 8)
			if _, err := io.ReadFull(conn, head); err != nil {
				return
			}
			size := binary.LittleEndian.Uint32(head[0:4])
			kind := binary.LittleEndian.Uint32(head[4:8])
			body := make([]byte, size)
			if size > 0 {
				if _, err := io.ReadFull(conn, body); err != nil {
					return
				}
			}
			reply := kind
			switch kind {
			case 1:
				if size != 12 || string(body[4:10]) != "broker" {
					reply = 255
				}
				writeRT(conn, reply, body[:4])
			case 2:
				fake.subscribes++
				writeRT(conn, reply, body[:2])
			case 3:
				fake.unsubscribes++
				writeRT(conn, reply, body[:2])
			default:
				writeRT(conn, 255, nil)
			}
		}
	}()
	return fake
}

func writeRT(conn net.Conn, kind uint32, body []byte) {
	head := make([]byte, 8)
	binary.LittleEndian.PutUint32(head[0:4], uint32(len(body)))
	binary.LittleEndian.PutUint32(head[4:8], kind)
	_, _ = conn.Write(head)
	if len(body) > 0 {
		_, _ = conn.Write(body)
	}
}
