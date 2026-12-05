package peer

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"prime-unlimited/prime-link/peer/audio"
)

type onceAudioSource struct {
	mu    sync.Mutex
	frame *audio.AudioFrame
}

type controllerRemoteSink struct {
	mu     sync.Mutex
	frames int
	active bool
}

func (s *controllerRemoteSink) WriteRemote(frame audio.AudioFrame) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if frame.Kind != audio.AudioKindRemote {
		return io.ErrUnexpectedEOF
	}
	s.frames++
	return nil
}
func (s *controllerRemoteSink) Activate() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.active = true
	return nil
}
func (s *controllerRemoteSink) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.active = false
	return nil
}

func (s *onceAudioSource) Next(uint32) (*audio.AudioFrame, uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.frame
	s.frame = nil
	return f, 0, nil
}

func controllerRequest(c *Controller, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("Authorization", "Bearer "+testToken)
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	return w
}

func freeTCPAddress(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := l.Addr().String()
	_ = l.Close()
	return address
}

func TestControllerDeckAndAudioSession(t *testing.T) {
	hostBridge, _ := NewLocalBridge(testToken)
	guestBridge, _ := NewLocalBridge(testToken)
	host, err := NewController(hostBridge)
	if err != nil {
		t.Fatal(err)
	}
	guest, err := NewController(guestBridge)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Stop()
	defer guest.Stop()
	makeSource := func(value int32) func() (audio.FrameSource, io.Closer, error) {
		return func() (audio.FrameSource, io.Closer, error) {
			pcm := make([]byte, 256*audio.StereoFrameBytes)
			for i := 0; i < len(pcm); i += 4 {
				binary.LittleEndian.PutUint32(pcm[i:], uint32(value))
			}
			return &onceAudioSource{frame: &audio.AudioFrame{Kind: audio.AudioKindLocal, Sequence: 1, PCM: pcm}}, io.NopCloser(strings.NewReader("")), nil
		}
	}
	host.audioSource = makeSource(1000)
	guest.audioSource = makeSource(3000)
	hostSink, guestSink := new(controllerRemoteSink), new(controllerRemoteSink)
	host.audioSink = func() (audio.RemoteFrameSink, error) { return hostSink, nil }
	guest.audioSink = func() (audio.RemoteFrameSink, error) { return guestSink, nil }
	deckAddress, audioAddress := freeTCPAddress(t), freeTCPAddress(t)
	hostBody := `{"address":"` + deckAddress + `","audioAddress":"` + audioAddress + `","peerFingerprint":"` + guest.fingerprint + `"}`
	guestBody := `{"address":"` + deckAddress + `","audioAddress":"` + audioAddress + `","peerFingerprint":"` + host.fingerprint + `"}`
	if got := controllerRequest(host, http.MethodPost, "/v1/host", hostBody); got.Code != http.StatusAccepted {
		t.Fatalf("host: %d %s", got.Code, got.Body.String())
	}
	if got := controllerRequest(guest, http.MethodPost, "/v1/join", guestBody); got.Code != http.StatusAccepted {
		t.Fatalf("guest: %d %s", got.Code, got.Body.String())
	}
	deadline := time.After(3 * time.Second)
	for {
		frame, _, ready := guest.commonMix.Load()
		if ready {
			if binary.LittleEndian.Uint32(frame.PCM[:4]) != 2000 {
				t.Fatalf("wrong mix: %d", binary.LittleEndian.Uint32(frame.PCM[:4]))
			}
			break
		}
		select {
		case <-deadline:
			t.Fatal("common mix timed out")
		case <-time.After(time.Millisecond):
		}
	}
	if got := controllerRequest(guest, http.MethodGet, "/v1/audio/status", ""); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"frames":256`) {
		t.Fatalf("audio status: %d %s", got.Code, got.Body.String())
	}
	remote, _, ready := guest.remoteAudio.Load()
	if !ready || remote.Kind != audio.AudioKindRemote || binary.LittleEndian.Uint32(remote.PCM[:4]) != 1000 {
		t.Fatalf("guest remote stem: %+v ready=%t", remote, ready)
	}
	remote, _, ready = host.remoteAudio.Load()
	if !ready || remote.Kind != audio.AudioKindRemote || binary.LittleEndian.Uint32(remote.PCM[:4]) != 3000 {
		t.Fatalf("host remote stem: %+v ready=%t", remote, ready)
	}
	for _, sink := range []*controllerRemoteSink{hostSink, guestSink} {
		sink.mu.Lock()
		frames, active := sink.frames, sink.active
		sink.mu.Unlock()
		if frames == 0 || !active {
			t.Fatalf("remote ring sink inactive: frames=%d active=%t", frames, active)
		}
	}
}

func TestAudioStreamRequiresTokenAndEmitsFramedPCM(t *testing.T) {
	bridge, err := NewLocalBridge(testToken)
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewController(bridge)
	if err != nil {
		t.Fatal(err)
	}
	c.audioSource = func() (audio.FrameSource, io.Closer, error) { return nil, nil, nil }
	c.streamDone = make(chan struct{})
	defer close(c.streamDone)
	server := httptest.NewServer(c)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/v1/audio/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("without token: %d", response.StatusCode)
	}
	request.Header.Set("Authorization", "Bearer "+testToken)
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("stream: %d", response.StatusCode)
	}
	pcm := make([]byte, 256*audio.StereoFrameBytes)
	c.commonMix.Store(audio.AudioFrame{Kind: audio.AudioKindCommon, Sequence: 1, PCM: pcm})
	var gate audio.AudioGate
	frame, err := audio.ReadAudioFrame(response.Body, &gate)
	if err != nil {
		t.Fatal(err)
	}
	if frame.Kind != audio.AudioKindCommon || len(frame.PCM) != len(pcm) {
		t.Fatalf("wrong stream frame: %+v", frame)
	}
	wavRequest, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/v1/audio/wav", nil)
	if err != nil {
		t.Fatal(err)
	}
	wavRequest.Header.Set("Authorization", "Bearer "+testToken)
	wavResponse, err := http.DefaultClient.Do(wavRequest)
	if err != nil {
		t.Fatal(err)
	}
	defer wavResponse.Body.Close()
	if wavResponse.StatusCode != http.StatusOK || wavResponse.Header.Get("Content-Type") != "audio/wav" {
		t.Fatalf("wav response: %d %s", wavResponse.StatusCode, wavResponse.Header.Get("Content-Type"))
	}
	wavHeader := make([]byte, 44)
	if _, err := io.ReadFull(wavResponse.Body, wavHeader); err != nil {
		t.Fatal(err)
	}
	if string(wavHeader[:4]) != "RIFF" || string(wavHeader[8:12]) != "WAVE" {
		t.Fatalf("wrong wav header: %x", wavHeader)
	}
	wavSamples := make([]byte, 256*4)
	if _, err := io.ReadFull(wavResponse.Body, wavSamples); err != nil {
		t.Fatal(err)
	}
	binary.LittleEndian.PutUint32(pcm[:4], 0x12340000)
	c.commonMix.Store(audio.AudioFrame{Kind: audio.AudioKindCommon, Sequence: 2, SampleStart: 256, PCM: pcm})
	if _, err := io.ReadFull(wavResponse.Body, wavSamples); err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint16(wavSamples[:2]) != 0x1234 {
		t.Fatalf("wrong wav sample: %x", wavSamples[:4])
	}
	remoteRequest, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/v1/audio/remote/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	remoteRequest.Header.Set("Authorization", "Bearer "+testToken)
	remoteResponse, err := http.DefaultClient.Do(remoteRequest)
	if err != nil {
		t.Fatal(err)
	}
	defer remoteResponse.Body.Close()
	c.remoteAudio.Store(audio.AudioFrame{Kind: audio.AudioKindRemote, Sequence: 1, PCM: pcm})
	var remoteGate audio.AudioGate
	remoteFrame, err := audio.ReadAudioFrame(remoteResponse.Body, &remoteGate)
	if err != nil {
		t.Fatal(err)
	}
	if remoteFrame.Kind != audio.AudioKindRemote || binary.LittleEndian.Uint32(remoteFrame.PCM[:4]) != 0x12340000 {
		t.Fatalf("wrong remote stream frame: %+v", remoteFrame)
	}
}
