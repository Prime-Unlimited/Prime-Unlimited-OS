package peer

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// LocalBridge accepts snapshots from the trusted Engine QML adapter. A scoped
// token must be passed by a future Modloader capability, never hardcoded in QML.
type LocalBridge struct {
	token   string
	epoch   string
	started time.Time
	mu      sync.Mutex
	latest  DeckStatus
	ready   bool
	updates chan DeckStatus
}

func NewLocalBridge(token string) (*LocalBridge, error) {
	if len(token) != 64 {
		return nil, errors.New("bridge token must be 32 random bytes in lowercase hex")
	}
	if decoded, err := hex.DecodeString(token); err != nil || len(decoded) != 32 || hex.EncodeToString(decoded) != token {
		return nil, errors.New("invalid bridge token")
	}
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return nil, err
	}
	return &LocalBridge{token: token, epoch: hex.EncodeToString(random), started: time.Now(), updates: make(chan DeckStatus, 1)}, nil
}

func (b *LocalBridge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/v1/decks" && r.URL.Path != "/v1/status" {
		http.NotFound(w, r)
		return
	}
	if (r.URL.Path == "/v1/decks" && r.Method != http.MethodPost) || (r.URL.Path == "/v1/status" && r.Method != http.MethodGet) {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !b.Authorize(w, r) {
		return
	}
	if r.URL.Path == "/v1/status" {
		status, ok := b.Latest()
		if !ok {
			http.Error(w, "no deck snapshot", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(status)
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		http.Error(w, "JSON required", http.StatusUnsupportedMediaType)
		return
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, MaxMessageBytes+1))
	if err != nil || len(data) > MaxMessageBytes {
		http.Error(w, "message too large", http.StatusRequestEntityTooLarge)
		return
	}
	var input struct {
		Decks []Deck `json:"decks"`
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		http.Error(w, "invalid deck snapshot", http.StatusBadRequest)
		return
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		http.Error(w, "trailing JSON", http.StatusBadRequest)
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	status := DeckStatus{Version: 1, Type: "deck_status", SessionEpoch: b.epoch,
		Sequence: b.latest.Sequence + 1, SentMonotonicMs: uint64(time.Since(b.started).Milliseconds()), Decks: input.Decks}
	if err := status.Validate(); err != nil {
		http.Error(w, "invalid deck values", http.StatusBadRequest)
		return
	}
	b.latest = cloneStatus(status)
	b.ready = true
	select {
	case b.updates <- cloneStatus(status):
	default:
		select {
		case <-b.updates:
		default:
		}
		b.updates <- cloneStatus(status)
	}
	w.WriteHeader(http.StatusNoContent)
}

// Authorize restricts local control endpoints to the scoped service token.
func (b *LocalBridge) Authorize(w http.ResponseWriter, r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		http.Error(w, "loopback only", http.StatusForbidden)
		return false
	}
	provided := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") || subtle.ConstantTimeCompare([]byte(provided), []byte(b.token)) != 1 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return false
	}
	w.Header().Set("Cache-Control", "no-store")
	return true
}

func (b *LocalBridge) Updates() <-chan DeckStatus { return b.updates }

func (b *LocalBridge) Latest() (DeckStatus, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return cloneStatus(b.latest), b.ready
}

func cloneStatus(status DeckStatus) DeckStatus {
	status.Decks = append([]Deck(nil), status.Decks...)
	for i := range status.Decks {
		deck := &status.Decks[i]
		if deck.BPM != nil {
			value := *deck.BPM
			deck.BPM = &value
		}
		if deck.Position != nil {
			value := *deck.Position
			deck.Position = &value
		}
		if deck.Length != nil {
			value := *deck.Length
			deck.Length = &value
		}
		if deck.PlayState != nil {
			value := *deck.PlayState
			deck.PlayState = &value
		}
	}
	return status
}
