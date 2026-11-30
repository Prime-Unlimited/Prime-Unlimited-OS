package peer

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testToken = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func postDecks(bridge *LocalBridge, token, remote, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/v1/decks", strings.NewReader(body))
	request.RemoteAddr = remote
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+token)
	result := httptest.NewRecorder()
	bridge.ServeHTTP(result, request)
	return result
}

func TestLocalBridgeAcceptsBoundedSnapshot(t *testing.T) {
	bridge, err := NewLocalBridge(testToken)
	if err != nil {
		t.Fatal(err)
	}
	first := postDecks(bridge, testToken, "127.0.0.1:55000", `{"decks":[{"deck":1,"title":"Track","artist":"Artist","bpm":128,"position":12.5,"length":300,"playState":"playing"}]}`)
	if first.Code != http.StatusNoContent {
		t.Fatalf("first POST: %d %s", first.Code, first.Body.String())
	}
	status, ok := bridge.Latest()
	if !ok || status.Sequence != 1 || status.Decks[0].Title != "Track" || len(status.SessionEpoch) != 32 {
		t.Fatalf("unexpected first status: %+v", status)
	}
	request := httptest.NewRequest(http.MethodGet, "/v1/status", nil)
	request.RemoteAddr = "127.0.0.1:55002"
	request.Header.Set("Authorization", "Bearer "+testToken)
	readback := httptest.NewRecorder()
	bridge.ServeHTTP(readback, request)
	if readback.Code != http.StatusOK || !strings.Contains(readback.Body.String(), `"sequence":1`) {
		t.Fatalf("status readback: %d %s", readback.Code, readback.Body.String())
	}
	if second := postDecks(bridge, testToken, "[::1]:55001", `{"decks":[]}`); second.Code != http.StatusNoContent {
		t.Fatalf("second POST: %d", second.Code)
	}
	status, ok = bridge.Latest()
	if !ok || status.Sequence != 2 || len(status.Decks) != 0 {
		t.Fatalf("unexpected second status: %+v", status)
	}
	select {
	case update := <-bridge.Updates():
		if update.Sequence != 2 {
			t.Fatalf("expected newest update, got %d", update.Sequence)
		}
	default:
		t.Fatal("missing update")
	}
}

func TestLocalBridgeRejectsUnauthorizedAndOversized(t *testing.T) {
	bridge, err := NewLocalBridge(testToken)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		token, remote, body string
		want                int
	}{
		{"wrong", "127.0.0.1:55", `{"decks":[]}`, http.StatusUnauthorized},
		{testToken, "192.0.2.1:55", `{"decks":[]}`, http.StatusForbidden},
		{testToken, "127.0.0.1:55", `{"decks":[{"deck":1},{"deck":1}]}`, http.StatusBadRequest},
		{testToken, "127.0.0.1:55", `{"decks":[],"control":"play"}`, http.StatusBadRequest},
		{testToken, "127.0.0.1:55", strings.Repeat("x", MaxMessageBytes+1), http.StatusRequestEntityTooLarge},
	}
	for _, c := range cases {
		result := postDecks(bridge, c.token, c.remote, c.body)
		if result.Code != c.want {
			t.Fatalf("got %d, want %d for %q", result.Code, c.want, c.body[:min(len(c.body), 40)])
		}
	}
	if _, ok := bridge.Latest(); ok {
		t.Fatal("rejected requests changed bridge state")
	}
}
