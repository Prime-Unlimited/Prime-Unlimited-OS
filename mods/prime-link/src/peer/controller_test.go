package peer

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestControllerRequiresTokenAndStopsHost(t *testing.T) {
	bridge, err := NewLocalBridge(testToken)
	if err != nil {
		t.Fatal(err)
	}
	controller, err := NewController(bridge)
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, token, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:1234"
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		controller.ServeHTTP(w, r)
		return w
	}
	if got := request(http.MethodGet, "/v1/identity", "", ""); got.Code != http.StatusUnauthorized {
		t.Fatalf("identity without token: %d", got.Code)
	}
	if got := request(http.MethodGet, "/v1/identity", testToken, ""); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), controller.fingerprint) {
		t.Fatalf("identity: %d", got.Code)
	}
	if got := request(http.MethodGet, "/v1/session", testToken, ""); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"phase":"idle"`) {
		t.Fatalf("idle status: %d %s", got.Code, got.Body.String())
	}
	_, pin, err := NewSessionIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if got := request(http.MethodPost, "/v1/host", testToken, `{"address":"127.0.0.1:0","peerFingerprint":"`+pin+`"}`); got.Code != http.StatusAccepted {
		t.Fatalf("host: %d %s", got.Code, got.Body.String())
	}
	if got := request(http.MethodGet, "/v1/session", testToken, ""); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"phase":"listening"`) {
		t.Fatalf("listening status: %d %s", got.Code, got.Body.String())
	}
	if got := request(http.MethodPost, "/v1/host", testToken, `{"address":"127.0.0.1:0","peerFingerprint":"`+pin+`"}`); got.Code != http.StatusConflict {
		t.Fatalf("second host: %d", got.Code)
	}
	if got := request(http.MethodPost, "/v1/stop", testToken, ""); got.Code != http.StatusNoContent {
		t.Fatalf("stop: %d", got.Code)
	}
	if got := request(http.MethodPost, "/v1/host", testToken, `{"address":"127.0.0.1:0","peerFingerprint":"`+pin+`"}`); got.Code != http.StatusAccepted {
		t.Fatalf("restart: %d", got.Code)
	}
	controller.Stop()
}
