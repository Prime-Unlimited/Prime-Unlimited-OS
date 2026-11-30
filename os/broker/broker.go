package main

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const version = "0.1.1"

const (
	productionRoot    = "/data/prime-unlimited"
	productionSock    = "/run/prime-unlimited/broker.sock"
	productionRuntime = "/run/prime-unlimited/runtime.sock"
	productionCapture = "/dev/shm/prime-runtime-capture"
	productionEvents  = "/dev/shm/prime-runtime-events"
)

type capability struct {
	ID          string `json:"id"`
	Class       string `json:"class"`
	Sharing     string `json:"sharing"`
	Restart     string `json:"restart"`
	Since       string `json:"since"`
	Implemented bool   `json:"implemented"`
}

var capabilityTable = []capability{
	{ID: "audio.capture.observe", Class: "observe", Sharing: "shared", Restart: "engine", Since: "1.0.0", Implemented: true},
	{ID: "audio.capture.primary", Class: "observe", Sharing: "exclusive", Restart: "engine", Since: "1.0.0", Implemented: true},
	{ID: "audio.process", Class: "mutate", Sharing: "exclusive", Restart: "engine", Since: "1.0.0", Implemented: false},
	{ID: "audio.route", Class: "mutate", Sharing: "exclusive", Restart: "engine", Since: "1.0.0", Implemented: false},
	{ID: "midi.observe", Class: "observe", Sharing: "shared", Restart: "none", Since: "1.1.0", Implemented: true},
	{ID: "midi.inject", Class: "mutate", Sharing: "exclusive", Restart: "none", Since: "1.0.0", Implemented: false},
	{ID: "hw.controls", Class: "observe", Sharing: "shared", Restart: "none", Since: "1.1.0", Implemented: true},
	{ID: "led.display", Class: "mutate", Sharing: "exclusive", Restart: "none", Since: "1.0.0", Implemented: false},
	{ID: "deck.state", Class: "observe", Sharing: "shared", Restart: "none", Since: "1.0.0", Implemented: false},
	{ID: "deck.transport", Class: "mutate", Sharing: "exclusive", Restart: "none", Since: "1.0.0", Implemented: false},
	{ID: "beat.track", Class: "observe", Sharing: "shared", Restart: "none", Since: "1.0.0", Implemented: false},
	{ID: "ui.overlay", Class: "observe", Sharing: "shared", Restart: "none", Since: "1.0.0", Implemented: true},
	{ID: "system.notify", Class: "observe", Sharing: "shared", Restart: "none", Since: "1.0.0", Implemented: true},
	{ID: "net.client", Class: "mutate", Sharing: "shared", Restart: "none", Since: "1.0.0", Implemented: false},
	{ID: "storage.read", Class: "observe", Sharing: "shared", Restart: "none", Since: "1.0.0", Implemented: false},
	{ID: "storage.write", Class: "mutate", Sharing: "exclusive", Restart: "none", Since: "1.0.0", Implemented: false},
	{ID: "service.manage", Class: "mutate", Sharing: "exclusive", Restart: "none", Since: "1.0.0", Implemented: false},
	{ID: "ipc.subscribe", Class: "observe", Sharing: "shared", Restart: "none", Since: "1.0.0", Implemented: false},
	{ID: "mod.lifecycle", Class: "observe", Sharing: "shared", Restart: "none", Since: "1.0.0", Implemented: true},
}

var capabilityByID = indexCapabilities(capabilityTable)

func indexCapabilities(table []capability) map[string]capability {
	out := make(map[string]capability, len(table))
	for _, item := range table {
		out[item.ID] = item
	}
	return out
}

type asked struct {
	ID   string
	Mode string
}

type connState struct {
	mod  string
	uid  int
	subs map[string]int
}

type broker struct {
	root        string
	sock        string
	token       string
	runtimeSock string
	captureSHM  string
	eventSHM    string
	heartbeat   time.Duration
	overrides   map[uint16]source

	mu      sync.Mutex
	ln      net.Listener
	events  *ring
	rt      rtClient
	grants  map[string]map[string]string
	uids    map[string]int
	refs    map[uint16]int
	active  map[uint16]source
	conns   map[*connState]struct{}
	writeMu sync.Mutex
}

type request struct {
	Op           string          `json:"op"`
	Mod          string          `json:"mod,omitempty"`
	ABI          string          `json:"abi,omitempty"`
	Capabilities json.RawMessage `json:"capabilities,omitempty"`
	Token        string          `json:"token,omitempty"`
	ID           string          `json:"id,omitempty"`
	UID          *int            `json:"uid,omitempty"`
}

type response struct {
	Op           string       `json:"op,omitempty"`
	OK           bool         `json:"ok"`
	Granted      []string     `json:"granted,omitempty"`
	Restart      string       `json:"restart,omitempty"`
	Error        string       `json:"error,omitempty"`
	ID           string       `json:"id,omitempty"`
	Holder       string       `json:"holder,omitempty"`
	Version      string       `json:"version,omitempty"`
	Capabilities []capability `json:"capabilities,omitempty"`
}

func (b *broker) serve(stop <-chan struct{}) error {
	if err := b.prepare(); err != nil {
		return err
	}
	socketDir := filepath.Dir(b.sock)
	if err := os.MkdirAll(socketDir, 0o755); err != nil {
		return err
	}
	// DynamicUser service mods need directory traversal to reach the
	// authenticated broker socket. This does not expose either token or rings.
	if err := os.Chmod(socketDir, 0o755); err != nil {
		return err
	}
	if info, err := os.Lstat(b.sock); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return errors.New("listen refused")
		}
		_ = os.Remove(b.sock)
	}
	ln, err := net.Listen("unix", b.sock)
	if err != nil {
		return err
	}
	// Service mods run under systemd DynamicUser identities. The socket only
	// exposes the authenticated protocol; the 256-bit root-owned token is still
	// required for every request, and ring files are passed as read-only FDs.
	if err := os.Chmod(b.sock, 0o666); err != nil {
		_ = ln.Close()
		return err
	}
	if b.root == productionRoot {
		fmt.Fprintf(os.Stderr, "broker: ready\n")
	}
	b.mu.Lock()
	b.ln = ln
	b.mu.Unlock()
	go func() {
		<-stop
		_ = ln.Close()
	}()
	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-stop:
				return nil
			default:
			}
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		unixConn, ok := conn.(*net.UnixConn)
		if !ok {
			_ = conn.Close()
			continue
		}
		go b.handle(unixConn)
	}
}

func (b *broker) prepare() error {
	if b.root == productionRoot {
		if b.sock != "" && b.sock != productionSock {
			return errors.New("listen refused")
		}
		b.sock = productionSock
		b.runtimeSock = productionRuntime
		b.captureSHM = productionCapture
		b.eventSHM = productionEvents
	} else {
		if b.root == "" || b.sock == "" || b.sock == productionSock || b.captureSHM == "" || b.eventSHM == "" {
			return errors.New("root refused")
		}
	}
	if err := b.ensureToken(); err != nil {
		return err
	}
	events, err := openEventRing(b.eventSHM)
	if err != nil {
		return err
	}
	b.events = events
	b.rt = rtClient{path: b.runtimeSock}
	b.grants = map[string]map[string]string{}
	b.uids = map[string]int{}
	b.refs = map[uint16]int{}
	b.active = map[uint16]source{}
	b.conns = map[*connState]struct{}{}
	return nil
}

func (b *broker) ensureToken() error {
	if b.token != "" {
		if !validToken(b.token) {
			return errors.New("token refused")
		}
		return nil
	}
	path := filepath.Join(b.root, "os", "broker.token")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if b.root != productionRoot {
			return errors.New("token refused")
		}
		return b.createToken(path)
	}
	info, statErr := os.Lstat(path)
	if statErr != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 {
		return errors.New("token refused")
	}
	b.token = strings.TrimSpace(string(data))
	if !validToken(b.token) {
		return errors.New("token refused")
	}
	return nil
}

func (b *broker) createToken(path string) error {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return err
	}
	text := hex.EncodeToString(buf) + "\n"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		return err
	}
	b.token = strings.TrimSpace(text)
	return nil
}

func validToken(value string) bool {
	raw, err := hex.DecodeString(value)
	return err == nil && len(raw) == 32 && len(value) == 64
}

func tokenMatches(got, want string) bool {
	gb, err1 := hex.DecodeString(got)
	wb, err2 := hex.DecodeString(want)
	if err1 != nil || err2 != nil || len(gb) != 32 || len(wb) != 32 {
		return false
	}
	return subtle.ConstantTimeCompare(gb, wb) == 1
}

func (b *broker) handle(conn *net.UnixConn) {
	defer conn.Close()
	state := &connState{subs: map[string]int{}, uid: -1}
	peer, err := peerUID(conn)
	if err == nil {
		state.uid = peer
	}
	b.mu.Lock()
	b.conns[state] = struct{}{}
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		delete(b.conns, state)
		b.dropSubs(state)
		b.mu.Unlock()
	}()
	done := make(chan struct{})
	defer close(done)
	var idle atomic.Bool
	if b.heartbeat > 0 {
		go b.beat(conn, &idle, done)
	}
	misses := 0
	for {
		if b.heartbeat > 0 {
			_ = conn.SetReadDeadline(time.Now().Add(2 * b.heartbeat))
		}
		idle.Store(true)
		line, err := readLine(conn, 4096)
		idle.Store(false)
		if err != nil {
			if b.heartbeat > 0 && isTimeout(err) {
				misses++
				if misses >= 2 {
					return
				}
				continue
			}
			return
		}
		misses = 0
		var req request
		dec := json.NewDecoder(bytes.NewReader(line))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			_ = b.reply(conn, response{OK: false}, nil)
			continue
		}
		var extra struct{}
		if err := dec.Decode(&extra); err != io.EOF {
			_ = b.reply(conn, response{OK: false}, nil)
			continue
		}
		resp, files := b.dispatch(state, req)
		_ = b.reply(conn, resp, files)
		for _, file := range files {
			_ = file.Close()
		}
	}
}

func (b *broker) beat(conn *net.UnixConn, idle *atomic.Bool, done <-chan struct{}) {
	ticker := time.NewTicker(b.heartbeat)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			if !idle.Load() {
				continue
			}
			_ = b.reply(conn, response{Op: "heartbeat", OK: true}, nil)
		}
	}
}

func (b *broker) dispatch(state *connState, req request) (response, []*os.File) {
	if req.Op == "pong" {
		return response{OK: true}, nil
	}
	if !tokenMatches(req.Token, b.token) {
		return response{OK: false}, nil
	}
	switch req.Op {
	case "list":
		return response{OK: true, Version: version, Capabilities: capabilityTable}, nil
	case "grant":
		return b.grant(req), nil
	case "release":
		return b.release(req.Mod), nil
	case "attach":
		return b.attach(state, req.Mod)
	case "detach":
		b.mu.Lock()
		b.dropSubs(state)
		b.mu.Unlock()
		return response{OK: true}, nil
	case "subscribe":
		return b.subscribe(state, req), nil
	case "unsubscribe":
		return b.unsubscribe(state, req.ID), nil
	default:
		return response{OK: false}, nil
	}
}

func (b *broker) grant(req request) response {
	if !validMod(req.Mod) || req.ABI != "1" {
		if req.ABI != "1" {
			return response{OK: false, Error: "runtime abi mismatch"}
		}
		return response{OK: false}
	}
	askedCaps, failure := parseCaps(req.Capabilities)
	if failure.Error != "" || !failure.OK {
		return failure
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, item := range askedCaps {
		info := capabilityByID[item.ID]
		if !info.Implemented {
			return response{OK: false, Error: "capability not implemented", ID: item.ID}
		}
		if info.Sharing == "exclusive" && item.Mode == "shared" {
			return response{OK: false, Error: "capability conflict", ID: item.ID}
		}
		if holder, conflict := b.conflict(req.Mod, item); conflict {
			resp := response{OK: false, Error: "capability conflict", ID: item.ID}
			if holder != "" {
				resp.Holder = holder
			}
			return resp
		}
	}
	for _, item := range askedCaps {
		if item.ID == "audio.capture.observe" || item.ID == "audio.capture.primary" {
			if !captureReady(b.captureSHM) {
				return response{OK: false, Error: "restart required"}
			}
		}
	}
	b.replaceGrant(req.Mod, askedCaps, req.UID)
	granted := make([]string, 0, len(askedCaps))
	for _, item := range askedCaps {
		granted = append(granted, item.ID)
	}
	return response{OK: true, Granted: granted, Restart: "none"}
}

func (b *broker) conflict(self string, item asked) (string, bool) {
	info := capabilityByID[item.ID]
	for mod, caps := range b.grants {
		if mod == self {
			continue
		}
		held, ok := caps[item.ID]
		if !ok {
			continue
		}
		if item.Mode == "exclusive" || held == "exclusive" || info.Sharing == "exclusive" {
			return mod, true
		}
	}
	return "", false
}

func (b *broker) replaceGrant(mod string, caps []asked, uid *int) {
	for state := range b.conns {
		if state.mod == mod {
			b.dropSubs(state)
		}
	}
	next := make(map[string]string, len(caps))
	for _, item := range caps {
		next[item.ID] = item.Mode
	}
	b.grants[mod] = next
	if uid != nil {
		b.uids[mod] = *uid
	} else {
		delete(b.uids, mod)
	}
}

func (b *broker) release(mod string) response {
	if !validMod(mod) {
		return response{OK: false}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for state := range b.conns {
		if state.mod == mod {
			b.dropSubs(state)
		}
	}
	delete(b.grants, mod)
	delete(b.uids, mod)
	return response{OK: true}
}

func (b *broker) attach(state *connState, mod string) (response, []*os.File) {
	if !validMod(mod) {
		return response{OK: false}, nil
	}
	b.mu.Lock()
	caps := copyCaps(b.grants[mod])
	uid, uidSet := b.uids[mod]
	b.mu.Unlock()
	if len(caps) == 0 {
		return response{OK: false}, nil
	}
	if uidSet && uid != state.uid {
		return response{OK: false}, nil
	}
	var files []*os.File
	if caps["audio.capture.observe"] != "" || caps["audio.capture.primary"] != "" {
		if !captureReady(b.captureSHM) {
			return response{OK: false, Error: "restart required"}, nil
		}
		file, err := os.Open(b.captureSHM)
		if err != nil {
			return response{OK: false, Error: "restart required"}, nil
		}
		files = append(files, file)
	}
	if caps["midi.observe"] != "" || caps["hw.controls"] != "" {
		file, err := os.Open(b.eventSHM)
		if err != nil {
			for _, open := range files {
				_ = open.Close()
			}
			return response{OK: false}, nil
		}
		files = append(files, file)
	}
	b.mu.Lock()
	state.mod = mod
	b.mu.Unlock()
	return response{OK: true, Granted: capNames(caps), Restart: "none"}, files
}

func (b *broker) subscribe(state *connState, req request) response {
	info, known := capabilityByID[req.ID]
	if !known {
		return response{OK: false, Error: "capability unknown"}
	}
	if !info.Implemented {
		return response{OK: false, Error: "capability not implemented", ID: req.ID}
	}
	if !validMod(req.Mod) {
		return response{OK: false}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.grants[req.Mod][req.ID] == "" {
		return response{OK: false}
	}
	if state.mod == "" {
		state.mod = req.Mod
	}
	if state.mod != req.Mod {
		return response{OK: false}
	}
	if err := b.addStreams(streamsFor(req.ID)); err != nil {
		return response{OK: false, Error: "restart required"}
	}
	state.subs[req.ID]++
	return response{OK: true, ID: req.ID, Restart: "none"}
}

func (b *broker) unsubscribe(state *connState, id string) response {
	b.mu.Lock()
	defer b.mu.Unlock()
	if state.subs[id] == 0 {
		return response{OK: true}
	}
	b.removeStreams(streamsFor(id))
	state.subs[id]--
	if state.subs[id] == 0 {
		delete(state.subs, id)
	}
	return response{OK: true}
}

func (b *broker) dropSubs(state *connState) {
	for id, count := range state.subs {
		for i := 0; i < count; i++ {
			b.removeStreams(streamsFor(id))
		}
	}
	state.subs = map[string]int{}
}

func (b *broker) addStreams(streams []uint16) error {
	added := make([]uint16, 0, len(streams))
	for _, stream := range streams {
		if err := b.addStream(stream); err != nil {
			for _, started := range added {
				b.removeStream(started)
			}
			return err
		}
		added = append(added, stream)
	}
	return nil
}

func (b *broker) removeStreams(streams []uint16) {
	for _, stream := range streams {
		b.removeStream(stream)
	}
}

func (b *broker) addStream(stream uint16) error {
	if stream == streamCapture {
		if err := b.rt.subscribe(); err != nil {
			return err
		}
		b.refs[stream]++
		return nil
	}
	if b.refs[stream] > 0 {
		b.refs[stream]++
		return nil
	}
	src := b.makeSource(stream)
	if err := src.Start(func(ev event) {
		if ev.Kind == 0 {
			ev.Kind = stream
		}
		b.publish(ev)
	}); err != nil {
		return err
	}
	b.refs[stream] = 1
	b.active[stream] = src
	return nil
}

func (b *broker) removeStream(stream uint16) {
	if b.refs[stream] == 0 {
		return
	}
	b.refs[stream]--
	if stream == streamCapture {
		b.rt.unsubscribe()
		return
	}
	if b.refs[stream] == 0 {
		if src := b.active[stream]; src != nil {
			src.Stop()
		}
		delete(b.active, stream)
	}
}

func (b *broker) makeSource(stream uint16) source {
	if src := b.overrides[stream]; src != nil {
		return src
	}
	cfg := loadCaptureConfig(b.root)
	return newPathSource(stream, cfg.pathFor(stream))
}

func (b *broker) publish(ev event) {
	if ev.TimeMS == 0 {
		ev.TimeMS = uint32(time.Now().UnixMilli())
	}
	if ev.Kind != streamHardware {
		ev.Deck = 0
	}
	if b.events != nil {
		b.events.write(ev)
	}
}

func streamsFor(id string) []uint16 {
	switch id {
	case "audio.capture.observe", "audio.capture.primary":
		return []uint16{streamCapture}
	case "midi.observe":
		return []uint16{streamMIDI}
	case "hw.controls":
		return []uint16{streamButton, streamEncoder, streamHardware}
	default:
		return nil
	}
}

func parseCaps(raw json.RawMessage) ([]asked, response) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, response{OK: false}
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil || len(items) == 0 || len(items) > 16 {
		return nil, response{OK: false}
	}
	out := make([]asked, 0, len(items))
	seen := map[string]bool{}
	for _, item := range items {
		var name string
		if json.Unmarshal(item, &name) == nil {
			info, ok := capabilityByID[name]
			if !ok {
				return nil, response{OK: false, Error: "capability unknown", ID: name}
			}
			if seen[name] {
				return nil, response{OK: false}
			}
			seen[name] = true
			out = append(out, asked{ID: name, Mode: info.Sharing})
			continue
		}
		dec := json.NewDecoder(bytes.NewReader(item))
		dec.DisallowUnknownFields()
		var obj struct {
			ID   string `json:"id"`
			Mode string `json:"mode"`
		}
		if err := dec.Decode(&obj); err != nil || obj.ID == "" {
			return nil, response{OK: false}
		}
		info, ok := capabilityByID[obj.ID]
		if !ok {
			return nil, response{OK: false, Error: "capability unknown", ID: obj.ID}
		}
		mode := obj.Mode
		if mode == "" {
			mode = info.Sharing
		}
		if mode != "shared" && mode != "exclusive" {
			return nil, response{OK: false}
		}
		if seen[obj.ID] {
			return nil, response{OK: false}
		}
		seen[obj.ID] = true
		out = append(out, asked{ID: obj.ID, Mode: mode})
	}
	return out, response{OK: true}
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

func copyCaps(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

func capNames(caps map[string]string) []string {
	names := make([]string, 0, len(caps))
	for _, item := range capabilityTable {
		if caps[item.ID] != "" {
			names = append(names, item.ID)
		}
	}
	return names
}

func peerUID(conn *net.UnixConn) (int, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return -1, err
	}
	var uid int
	var out error
	err = raw.Control(func(fd uintptr) {
		cred, credErr := syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
		if credErr != nil {
			out = credErr
			return
		}
		uid = int(cred.Uid)
	})
	if err != nil {
		return -1, err
	}
	return uid, out
}

func (b *broker) reply(conn *net.UnixConn, resp response, files []*os.File) error {
	payload, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	payload = append(payload, '\n')
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	if len(files) == 0 {
		_, err = conn.Write(payload)
		return err
	}
	fds := make([]int, 0, len(files))
	for _, file := range files {
		fds = append(fds, int(file.Fd()))
	}
	raw, err := conn.SyscallConn()
	if err != nil {
		return err
	}
	var sendErr error
	ctrlErr := raw.Write(func(fd uintptr) bool {
		err := syscall.Sendmsg(int(fd), payload, syscall.UnixRights(fds...), nil, 0)
		if err == syscall.EAGAIN || err == syscall.EWOULDBLOCK {
			return false
		}
		sendErr = err
		return true
	})
	if ctrlErr != nil {
		return ctrlErr
	}
	return sendErr
}

func readLine(conn net.Conn, max int) ([]byte, error) {
	buf := make([]byte, 0, 128)
	one := make([]byte, 1)
	for len(buf) <= max {
		n, err := conn.Read(one)
		if n == 1 {
			if one[0] == '\n' {
				return buf, nil
			}
			buf = append(buf, one[0])
			continue
		}
		if err != nil {
			return nil, err
		}
	}
	return nil, errors.New("line too long")
}
