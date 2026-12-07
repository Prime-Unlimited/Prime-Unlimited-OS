package peer

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"prime-unlimited/prime-link/peer/audio"
)

// Controller starts one direct session via authenticated loopback requests.
// The peer fingerprint must be confirmed out of band before either request.
type Controller struct {
	bridge        *LocalBridge
	identity      tls.Certificate
	fingerprint   string
	mu            sync.Mutex
	session       *DirectSession
	cancel        context.CancelFunc
	listener      net.Listener
	audioListener net.Listener
	audioSource   func() (audio.FrameSource, io.Closer, error)
	audioSink     func() (audio.RemoteFrameSink, error)
	commonMix     audio.LatestMix
	remoteAudio   audio.LatestMix
	streamDone    chan struct{}
	phase         string
	lastError     string
}

// EnableStemAudioBroker is the only sender setup for a calibrated local stem.
// It refuses to start while the producer has not activated its safety gate.
func (c *Controller) EnableStemAudioBroker(socket, token string) {
	c.audioSource = func() (audio.FrameSource, io.Closer, error) {
		ring, err := audio.AttachStemRing(socket, token)
		if err != nil {
			return nil, nil, err
		}
		source, err := audio.NewStemSource(ring)
		if err != nil {
			_ = ring.Close()
			return nil, nil, err
		}
		return source, ring, nil
	}
}

// EnableRemoteAudioBroker opens the writable Deck 4 ring only after the
// separate media connection has authenticated its pinned peer.
func (c *Controller) EnableRemoteAudioBroker(socket, token string) {
	c.audioSink = func() (audio.RemoteFrameSink, error) {
		return audio.AttachRemoteRing(socket, token)
	}
}

func NewController(bridge *LocalBridge) (*Controller, error) {
	if bridge == nil {
		return nil, errors.New("local bridge required")
	}
	identity, fingerprint, err := NewSessionIdentity()
	if err != nil {
		return nil, err
	}
	return &Controller{bridge: bridge, identity: identity, fingerprint: fingerprint}, nil
}

func (c *Controller) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !c.bridge.Authorize(w, r) {
		return
	}
	switch r.URL.Path {
	case "/v1/identity":
		if r.Method != http.MethodGet {
			break
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"fingerprint": c.fingerprint})
		return
	case "/v1/remote":
		if r.Method != http.MethodGet {
			break
		}
		c.mu.Lock()
		session := c.session
		c.mu.Unlock()
		if session == nil {
			http.Error(w, "no session", http.StatusNotFound)
			return
		}
		status, updated, ready := session.LatestRemote()
		if !ready {
			http.Error(w, "no remote snapshot", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct {
			Status  DeckStatus `json:"status"`
			Updated time.Time  `json:"updated"`
		}{status, updated})
		return
	case "/v1/session":
		if r.Method != http.MethodGet {
			break
		}
		c.mu.Lock()
		phase, lastError := c.phase, c.lastError
		c.mu.Unlock()
		if phase == "" {
			phase = "idle"
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"phase": phase, "error": lastError})
		return
	case "/v1/audio/status", "/v1/audio/remote/status":
		if r.Method != http.MethodGet {
			break
		}
		selected := &c.commonMix
		if r.URL.Path == "/v1/audio/remote/status" {
			selected = &c.remoteAudio
		}
		frame, updated, ready := selected.Load()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct {
			Ready    bool      `json:"ready"`
			Updated  time.Time `json:"updated"`
			Sequence uint64    `json:"sequence"`
			Frames   int       `json:"frames"`
		}{ready, updated, frame.Sequence, len(frame.PCM) / audio.StereoFrameBytes})
		return
	case "/v1/audio/stream", "/v1/audio/wav", "/v1/audio/remote/stream", "/v1/audio/remote/wav":
		if r.Method != http.MethodGet {
			break
		}
		c.mu.Lock()
		done := c.streamDone
		c.mu.Unlock()
		if done == nil || c.audioSource == nil {
			http.Error(w, "no active session", http.StatusConflict)
			return
		}
		selected := &c.commonMix
		if r.URL.Path == "/v1/audio/remote/stream" || r.URL.Path == "/v1/audio/remote/wav" {
			selected = &c.remoteAudio
		}
		frames, unsubscribe := selected.Subscribe()
		defer unsubscribe()
		wav := r.URL.Path == "/v1/audio/wav" || r.URL.Path == "/v1/audio/remote/wav"
		if wav {
			w.Header().Set("Content-Type", "audio/wav")
		} else {
			w.Header().Set("Content-Type", "application/vnd.prime-link.audio-frames")
		}
		w.Header().Set("Cache-Control", "no-store")
		controller := http.NewResponseController(w)
		_ = controller.SetWriteDeadline(time.Time{})
		if wav {
			header := audio.StreamingWAVHeader()
			if _, err := w.Write(header[:]); err != nil {
				return
			}
		}
		if err := controller.Flush(); err != nil {
			return
		}
		for {
			select {
			case <-r.Context().Done():
				return
			case <-done:
				return
			case frame := <-frames:
				_ = controller.SetWriteDeadline(time.Now().Add(3 * time.Second))
				if wav {
					if err := audio.WriteWAV16Block(w, frame.PCM); err != nil {
						return
					}
				} else {
					if err := audio.SendAudioFrame(w, frame); err != nil {
						return
					}
				}
				if err := controller.Flush(); err != nil {
					return
				}
				_ = controller.SetWriteDeadline(time.Time{})
			}
		}
	case "/v1/host", "/v1/join":
		if r.Method != http.MethodPost {
			break
		}
		var input struct {
			Address         string `json:"address"`
			AudioAddress    string `json:"audioAddress"`
			PeerFingerprint string `json:"peerFingerprint"`
		}
		decoder := json.NewDecoder(io.LimitReader(r.Body, 513))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		if _, err := pinVerifier(input.PeerFingerprint); err != nil {
			http.Error(w, "invalid fingerprint", http.StatusBadRequest)
			return
		}
		if !validLiteralAddress(input.Address) {
			http.Error(w, "IP address and port required", http.StatusBadRequest)
			return
		}
		if input.AudioAddress != "" && (!validLiteralAddress(input.AudioAddress) || input.AudioAddress == input.Address) {
			http.Error(w, "distinct audio IP address and port required", http.StatusBadRequest)
			return
		}
		if err := c.start(r.URL.Path == "/v1/host", input.Address, input.AudioAddress, input.PeerFingerprint); err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusAccepted)
		return
	case "/v1/stop":
		if r.Method != http.MethodPost {
			break
		}
		c.Stop()
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
}

func validLiteralAddress(address string) bool {
	host, port, err := net.SplitHostPort(address)
	if err != nil || port == "" {
		return false
	}
	return net.ParseIP(host) != nil
}

func (c *Controller) start(host bool, address, audioAddress, pin string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session != nil {
		return errors.New("session already active")
	}
	var listener net.Listener
	var audioListener net.Listener
	var source audio.FrameSource
	var sourceCloser io.Closer
	var err error
	if audioAddress != "" {
		if c.audioSource == nil {
			return errors.New("audio capability unavailable")
		}
		source, sourceCloser, err = c.audioSource()
		if err != nil {
			return err
		}
		if host {
			audioListener, err = ListenDirect(audioAddress, c.identity, pin)
			if err != nil {
				_ = sourceCloser.Close()
				return err
			}
		}
	}
	if host {
		listener, err = ListenDirect(address, c.identity, pin)
		if err != nil {
			if audioListener != nil {
				_ = audioListener.Close()
			}
			if sourceCloser != nil {
				_ = sourceCloser.Close()
			}
			return err
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	session := new(DirectSession)
	c.session, c.cancel, c.listener, c.audioListener = session, cancel, listener, audioListener
	c.streamDone = make(chan struct{})
	c.lastError = ""
	if host {
		c.phase = "listening"
	} else {
		c.phase = "connecting"
	}
	go func() {
		if sourceCloser != nil {
			defer sourceCloser.Close()
		}
		var connection *tls.Conn
		if host {
			accepted, acceptErr := listener.Accept()
			if acceptErr != nil {
				c.finishSession(session, acceptErr)
				return
			}
			connection = accepted.(*tls.Conn)
		} else {
			var dialErr error
			connection, dialErr = DialDirect(ctx, address, c.identity, pin)
			if dialErr != nil {
				c.finishSession(session, dialErr)
				return
			}
		}
		if err := connection.HandshakeContext(ctx); err != nil {
			_ = connection.Close()
			c.finishSession(session, err)
			return
		}
		c.mu.Lock()
		if c.session == session {
			c.phase = "connected"
		}
		c.mu.Unlock()
		if source != nil {
			go func() {
				var media *tls.Conn
				var mediaErr error
				if host {
					var accepted net.Conn
					accepted, mediaErr = audioListener.Accept()
					if mediaErr == nil {
						media = accepted.(*tls.Conn)
					}
				} else {
					media, mediaErr = DialDirect(ctx, audioAddress, c.identity, pin)
				}
				if mediaErr == nil {
					mediaErr = media.HandshakeContext(ctx)
				}
				if mediaErr == nil {
					var sink audio.RemoteFrameSink
					if c.audioSink != nil {
						sink, mediaErr = c.audioSink()
					}
					if mediaErr == nil {
						if host {
							mediaErr = audio.RunHostAudioWithSink(ctx, media, source, &c.commonMix, &c.remoteAudio, sink)
						} else {
							mediaErr = audio.RunGuestAudioWithSink(ctx, media, source, &c.commonMix, &c.remoteAudio, sink)
						}
					}
				}
				if media != nil {
					_ = media.Close()
				}
				c.finishSession(session, mediaErr)
			}()
		}
		c.finishSession(session, session.Run(ctx, connection, c.bridge.Updates()))
	}()
	return nil
}

func (c *Controller) Stop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stopLocked()
}

func (c *Controller) finishSession(session *DirectSession, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session == session {
		c.stopLocked()
		if err != nil {
			c.lastError = err.Error()
		}
	}
}

func (c *Controller) stopLocked() {
	if c.cancel != nil {
		c.cancel()
	}
	if c.listener != nil {
		_ = c.listener.Close()
	}
	if c.audioListener != nil {
		_ = c.audioListener.Close()
	}
	if c.streamDone != nil {
		close(c.streamDone)
		c.streamDone = nil
	}
	c.commonMix.Reset()
	c.remoteAudio.Reset()
	c.session, c.cancel, c.listener, c.audioListener = nil, nil, nil, nil
	c.phase = "idle"
	c.lastError = ""
}
