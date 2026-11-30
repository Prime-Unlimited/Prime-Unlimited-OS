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
)

// Controller starts one direct session via authenticated loopback requests.
// The peer fingerprint must be confirmed out of band before either request.
type Controller struct {
	bridge      *LocalBridge
	identity    tls.Certificate
	fingerprint string
	mu          sync.Mutex
	session     *DirectSession
	cancel      context.CancelFunc
	listener    net.Listener
	phase       string
	lastError   string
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
	case "/v1/host", "/v1/join":
		if r.Method != http.MethodPost {
			break
		}
		var input struct {
			Address         string `json:"address"`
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
		if err := c.start(r.URL.Path == "/v1/host", input.Address, input.PeerFingerprint); err != nil {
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

func (c *Controller) start(host bool, address, pin string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session != nil {
		return errors.New("session already active")
	}
	var listener net.Listener
	var err error
	if host {
		listener, err = ListenDirect(address, c.identity, pin)
		if err != nil {
			return err
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	session := new(DirectSession)
	c.session, c.cancel, c.listener = session, cancel, listener
	c.lastError = ""
	if host {
		c.phase = "listening"
	} else {
		c.phase = "connecting"
	}
	go func() {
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
	c.session, c.cancel, c.listener = nil, nil, nil
	c.phase = "idle"
	c.lastError = ""
}
