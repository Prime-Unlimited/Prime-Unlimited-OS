package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func overlayFixture(t *testing.T) (string, installedMod) {
	t.Helper()
	root := t.TempDir()
	item := installedMod{ID: "clock-test", Version: "0.1.0", PackageSHA256: strings.Repeat("a", 64), CatalogID: "test", Architecture: "armv7l", ABI: "gnueabihf", Entrypoint: "start.sh", Overlay: "ui/PrimeClock.qml", Root: "mods/installed/clock-test/0.1.0", Enabled: true, InstalledAt: 1}
	overlay := filepath.Join(root, filepath.FromSlash(item.Root), "ui", "PrimeClock.qml")
	if err := os.MkdirAll(filepath.Dir(overlay), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(overlay, []byte("import QtQuick 2.12\nItem {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeAtomicJSON(filepath.Join(root, "registry", "state.json"), registryState{SchemaVersion: 1, Mods: map[string]installedMod{item.ID: item}}); err != nil {
		t.Fatal(err)
	}
	return root, item
}

func TestOverlaySettingsRequireAuthorizationAndPersist(t *testing.T) {
	root, item := overlayFixture(t)
	token := strings.Repeat("b", 64)
	handler := &server{root: root, authToken: token}

	request := httptest.NewRequest(http.MethodPost, "/api/v1/overlay-settings/"+item.ID, strings.NewReader(`{"x":123,"y":45}`))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized settings write: %d", response.Code)
	}
	request = httptest.NewRequest(http.MethodPost, "/api/v1/overlay-settings/"+item.ID, strings.NewReader(`{"x":123,"y":45}`))
	request.Header.Set("Authorization", "Bearer "+token)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("settings write: %d %s", response.Code, response.Body.String())
	}
	request = httptest.NewRequest(http.MethodGet, "/api/v1/overlay-settings/"+item.ID, nil)
	request.Header.Set("Authorization", "Bearer "+token)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"x":123`) {
		t.Fatalf("settings read: %d %s", response.Code, response.Body.String())
	}
}

func TestMonotonicEndpoint(t *testing.T) {
	response := httptest.NewRecorder()
	(&server{}).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/monotonic", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "milliseconds") {
		t.Fatalf("monotonic response: %d %s", response.Code, response.Body.String())
	}
}

func TestEnabledOverlaysReturnsValidatedEnabledSources(t *testing.T) {
	root, item := overlayFixture(t)
	overlays, err := enabledOverlays(root)
	if err != nil || len(overlays) != 1 || overlays[0].ID != item.ID || overlays[0].Source != "file://"+filepath.Join(root, filepath.FromSlash(item.Root), filepath.FromSlash(item.Overlay)) {
		t.Fatalf("overlays: %#v %v", overlays, err)
	}
	if _, err := setSafeMode(root, true); err != nil {
		t.Fatal(err)
	}
	overlays, err = enabledOverlays(root)
	if err != nil || len(overlays) != 0 {
		t.Fatalf("safe mode overlays: %#v %v", overlays, err)
	}
}

func TestMediaImportOverlayUsesStableHotLoadIdentity(t *testing.T) {
	root, item := overlayFixture(t)
	item.ID = "usb-copy-jc11s"
	item.Version = "0.1.5"
	item.Service = &serviceSpec{Capability: "media-import", Binary: "usb-copy/bin/server", SHA256: strings.Repeat("a", 64)}
	item.Root = "mods/installed/usb-copy-jc11s/0.1.5"
	item.Overlay = "usb-copy/ui/USBCopy.qml"
	path := filepath.Join(root, filepath.FromSlash(item.Root), filepath.FromSlash(item.Overlay))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("import QtQuick 2.12\nItem {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeAtomicJSON(filepath.Join(root, "registry", "state.json"), registryState{SchemaVersion: 1, Mods: map[string]installedMod{item.ID: item}}); err != nil {
		t.Fatal(err)
	}
	overlays, err := enabledOverlays(root)
	if err != nil || len(overlays) != 1 || overlays[0].ID != "usb-copy" {
		t.Fatalf("overlays: %#v %v", overlays, err)
	}
}

func writeOSNotice(t *testing.T, root, body string, noticeMode, qmlMode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, "os", "ui"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "os", "notice.json"), []byte(body), noticeMode); err != nil {
		t.Fatal(err)
	}
	if qmlMode != 0 {
		if err := os.WriteFile(filepath.Join(root, "os", "ui", "UpdateNotice.qml"), []byte("import QtQuick 2.12\nItem {}\n"), qmlMode); err != nil {
			t.Fatal(err)
		}
	}
}

func overlayIDs(t *testing.T, root string) (int, []string) {
	t.Helper()
	response := httptest.NewRecorder()
	(&server{root: root}).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/overlays", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("overlays status %d %s", response.Code, response.Body.String())
	}
	var payload struct {
		Overlays []overlayRecord `json:"overlays"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(payload.Overlays))
	for _, item := range payload.Overlays {
		ids = append(ids, item.ID)
		if item.ID == "prime-os-notice" {
			if !item.System || item.Version != "0.1.0" || item.Source != "file://"+filepath.Join(root, "os", "ui", "UpdateNotice.qml") {
				t.Fatalf("system notice record: %#v", item)
			}
		}
		if item.ID == "clock-test" && item.System {
			t.Fatal("mod overlay was marked system")
		}
	}
	return response.Code, ids
}

func TestSystemNoticeIsAppendedAndFailsSoft(t *testing.T) {
	root, _ := overlayFixture(t)
	body := `{"installed":"0.0.1","available":"0.1.0","channel":"stable","restart":"none","snoozed":false}` + "\n"
	writeOSNotice(t, root, body, 0o600, 0o600)
	_, ids := overlayIDs(t, root)
	if strings.Join(ids, ",") != "clock-test,prime-os-notice" {
		t.Fatalf("ids: %v", ids)
	}

	if _, err := setSafeMode(root, true); err != nil {
		t.Fatal(err)
	}
	_, ids = overlayIDs(t, root)
	if strings.Join(ids, ",") != "prime-os-notice" {
		t.Fatalf("safe mode ids: %v", ids)
	}
	if _, err := setSafeMode(root, false); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name       string
		body       string
		noticeMode os.FileMode
		qmlMode    os.FileMode
	}{
		{"garbage", "{", 0o600, 0o600},
		{"world-writable", body, 0o666, 0o600},
		{"qml-writable", body, 0o600, 0o644},
		{"snoozed", `{"installed":"0.0.1","available":"0.1.0","channel":"stable","restart":"none","snoozed":true}` + "\n", 0o600, 0o600},
		{"unknown", `{"installed":"0.0.1","available":"0.1.0","channel":"stable","restart":"none","snoozed":false,"extra":1}` + "\n", 0o600, 0o600},
		{"missing-qml", body, 0o600, 0},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			if err := os.RemoveAll(filepath.Join(root, "os")); err != nil {
				t.Fatal(err)
			}
			writeOSNotice(t, root, item.body, item.noticeMode, item.qmlMode)
			_, ids := overlayIDs(t, root)
			if strings.Join(ids, ",") != "clock-test" {
				t.Fatalf("ids: %v", ids)
			}
		})
	}
}

func TestEnabledOverlaysRejectsUnsafePayload(t *testing.T) {
	root, item := overlayFixture(t)
	path := filepath.Join(root, filepath.FromSlash(item.Root), filepath.FromSlash(item.Overlay))
	if err := os.Chmod(path, 0o666); err != nil {
		t.Fatal(err)
	}
	if _, err := enabledOverlays(root); err == nil {
		t.Fatal("unsafe overlay was exposed")
	}
}
