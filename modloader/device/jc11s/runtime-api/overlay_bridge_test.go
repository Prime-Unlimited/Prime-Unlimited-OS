package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOverlayBridgeTokenIsScopedAndAuthorized(t *testing.T) {
	s, root, item, record := serviceAPIFixture(t)
	item.Service = &serviceSpec{Binary: item.Service.Binary, SHA256: item.Service.SHA256, Capability: "deck-telemetry"}
	item.Overlay = "ui/DeckTelemetry.qml"
	saveServiceFixture(t, root, item)
	s.catalog.Catalog.Mods[0].Service = item.Service
	request := func(token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/api/v1/overlay-bridge/"+item.ID, nil)
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	if got := request(""); got.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous token request: %d", got.Code)
	}
	if got := request(record.Credentials.BrokerToken); got.Code != http.StatusUnauthorized {
		t.Fatalf("scoped token granted root access: %d", got.Code)
	}
	got := request(s.authToken)
	if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), record.Credentials.BrokerToken) || got.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("trusted host token request: %d %s", got.Code, got.Body.String())
	}
	item.Enabled = false
	saveServiceFixture(t, root, item)
	if got := request(s.authToken); got.Code != http.StatusForbidden {
		t.Fatalf("disabled service leaked token: %d", got.Code)
	}
}

func TestDeckTelemetryServiceAllowsIPv6OnlyForItsCapability(t *testing.T) {
	calls := mockServices(t)
	root, item := serviceFixture(t)
	item.Service.Capability = "deck-telemetry"
	saveServiceFixture(t, root, item)
	if err := reconcileServices(root); err != nil {
		t.Fatal(err)
	}
	record, err := loadServiceRecord(root, item.ID)
	if err != nil || record.Credentials.AudioSocket != "" {
		t.Fatal("deck-only service received audio broker access")
	}
	commands := strings.Join(*calls, "\n")
	if !strings.Contains(commands, "RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX") {
		t.Fatal("deck service missing IPv6")
	}
	if err := validateServiceSpec(&serviceSpec{Binary: item.Service.Binary, SHA256: item.Service.SHA256, Capability: "unrestricted"}); err == nil {
		t.Fatal("unbounded service capability accepted")
	}
}

func TestDeckAudioServiceGetsScopedSocket(t *testing.T) {
	mockServices(t)
	root, item := serviceFixture(t)
	item.Service.Capability = "deck-audio"
	saveServiceFixture(t, root, item)
	if err := reconcileServices(root); err != nil {
		t.Fatal(err)
	}
	record, err := loadServiceRecord(root, item.ID)
	if err != nil || record.Credentials.AudioSocket != audioRingSocketPath() || record.Credentials.AudioSource != "post-mix-playback" {
		t.Fatal("deck-audio service missing broker socket")
	}
}

func TestDeckAudioOverlayToken(t *testing.T) {
	s, root, item, record := serviceAPIFixture(t)
	item.Service = &serviceSpec{Binary: item.Service.Binary, SHA256: item.Service.SHA256, Capability: "deck-audio"}
	item.Overlay = "ui/DeckTelemetry.qml"
	saveServiceFixture(t, root, item)
	s.catalog.Catalog.Mods[0].Service = item.Service
	r := httptest.NewRequest(http.MethodGet, "/api/v1/overlay-bridge/"+item.ID, nil)
	r.Header.Set("Authorization", "Bearer "+s.authToken)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), record.Credentials.BrokerToken) {
		t.Fatalf("deck-audio overlay token: %d", w.Code)
	}
}

func TestPrimeLinkAudioOverlayCapabilityIsIdentityScoped(t *testing.T) {
	spec := &serviceSpec{Capability: "prime-link-audio"}
	if !overlayBridgeCapable("prime-link", spec) {
		t.Fatal("Prime Link audio service lost its deck overlay")
	}
	if overlayBridgeCapable("another-mod", spec) || overlayBridgeCapable("prime-link", nil) {
		t.Fatal("unrelated service gained Prime Link overlay access")
	}
}
