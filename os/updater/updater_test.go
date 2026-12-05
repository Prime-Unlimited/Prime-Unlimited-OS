package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testUpdater(t *testing.T) *server {
	t.Helper()
	updater := &server{
		root:         t.TempDir(),
		model:        "JC11S",
		architecture: "armv7l",
		abi:          "gnueabihf",
		firmware:     "5.3.0",
		client:       &http.Client{},
	}
	if err := updater.prepare(); err != nil {
		t.Fatal(err)
	}
	return updater
}

func TestPromoteSlotUpdaterPersistsOnlyCurrentSignedSlot(t *testing.T) {
	root := t.TempDir()
	current := filepath.Join(root, "os", "slots", "b", "bin", "prime-os-updater")
	if err := os.MkdirAll(filepath.Dir(current), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "os", "current"), []byte("b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(current, []byte("new updater"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "bin", "prime-os-updater"), []byte("old updater"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := promoteSlotUpdater(root, current); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, "bin", "prime-os-updater"))
	if err != nil || string(got) != "new updater" {
		t.Fatalf("got %q, %v", got, err)
	}
	if err := promoteSlotUpdater(root, filepath.Join(root, "os", "slots", "a", "bin", "prime-os-updater")); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(filepath.Join(root, "bin", "prime-os-updater"))
	if string(got) != "new updater" {
		t.Fatalf("inactive slot replaced updater: %q", got)
	}
}

type published struct {
	srv    *httptest.Server
	hits   atomic.Int32
	setZip func([]byte)
	setSig func([]byte)
}

func servePackage(t *testing.T, updater *server, version, restart, channel string, files map[string][]byte) *published {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	trust, err := json.Marshal(trustKey{Algorithm: "ed25519", KeyID: osKeyID, PublicKey: base64.StdEncoding.EncodeToString(pub)})
	if err != nil {
		t.Fatal(err)
	}
	if err := writeAtomic(filepath.Join(updater.root, "os", "trust", "os-key.json"), append(trust, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	release := &published{}
	var manifestBody atomic.Value
	var signatureBody atomic.Value
	var zipBody atomic.Value
	manifestBody.Store([]byte("{}"))
	signatureBody.Store([]byte("{}"))
	zipBody.Store([]byte{})
	mux := http.NewServeMux()
	mux.HandleFunc("/manifest.json", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(manifestBody.Load().([]byte))
	})
	mux.HandleFunc("/manifest.sig.json", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(signatureBody.Load().([]byte))
	})
	mux.HandleFunc("/pkg.zip", func(w http.ResponseWriter, r *http.Request) {
		release.hits.Add(1)
		_, _ = w.Write(zipBody.Load().([]byte))
	})
	release.srv = httptest.NewServer(mux)
	t.Cleanup(release.srv.Close)
	release.setZip = func(data []byte) { zipBody.Store(data) }
	release.setSig = func(data []byte) { signatureBody.Store(data) }
	payload := makeZip(t, files)
	release.setZip(payload)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	listed := make([]file, 0, len(names))
	for _, name := range names {
		mode := "0644"
		if strings.HasPrefix(name, "bin/") {
			mode = "0755"
		}
		listed = append(listed, file{Path: name, SHA256: sha(files[name]), Mode: mode})
	}
	raw, err := json.Marshal(manifest{
		SchemaVersion:  1,
		Product:        productName,
		Version:        version,
		Channel:        channel,
		Notes:          "Phase 1 local package",
		EngineVersions: []string{"5.3.0"},
		Restart:        restart,
		KeyID:          osKeyID,
		Artifacts: []artifact{{
			Model: updater.model, Architecture: updater.architecture, ABI: updater.abi,
			URL: release.srv.URL + "/pkg.zip", Size: int64(len(payload)), SHA256: sha(payload), Files: listed,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	manifestBody.Store(raw)
	sig, err := json.Marshal(signature{Algorithm: "ed25519", KeyID: osKeyID, Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(priv, raw))})
	if err != nil {
		t.Fatal(err)
	}
	signatureBody.Store(sig)
	updater.stableURL = release.srv.URL + "/manifest.json"
	updater.developURL = updater.stableURL
	updater.allowURL = func(raw string) bool { return strings.HasPrefix(raw, release.srv.URL+"/") }
	return release
}

func makeZip(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(files[name]); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func assertJail(t *testing.T, root string) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if strings.Contains(rel, "Engine") || strings.Contains(rel, "LD_PRELOAD") || strings.Contains(rel, "runengine") {
			t.Fatalf("launcher path created: %s", rel)
		}
		if entry.IsDir() || rel == "." {
			return nil
		}
		if rel != "os-version" && rel != "os-version.qml" && !strings.HasPrefix(rel, "os"+string(os.PathSeparator)) {
			t.Fatalf("file outside os jail: %s", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestProductionBoundaries(t *testing.T) {
	if err := productionOK(productionRoot, productionListen); err != nil {
		t.Fatal(err)
	}
	if productionOK(t.TempDir(), productionListen) == nil || productionOK(productionRoot, "0.0.0.0:8100") == nil {
		t.Fatal("production boundary accepted a test target")
	}
	if allowedFetchURL("http://127.0.0.1/manifest.json") || !allowedFetchURL(defaultStableURL) {
		t.Fatal("fetch allowlist drifted")
	}
	if packagePath("bin/../../os-version") || packagePath("ui/"+strings.Repeat("a", 121)) || packagePath("lib/hook.so") {
		t.Fatal("package path accepted an unsafe name")
	}
	sum := strings.Repeat("ab", 32)
	if err := validateFiles([]file{{Path: "lib/hook.so", SHA256: sum, Mode: "0644"}}); err == nil || err.Error() != "restart required" {
		t.Fatal(err)
	}
	if err := validateFiles([]file{{Path: "bin/libprime-runtime.so", SHA256: sum, Mode: "0755"}}); err == nil || err.Error() != "restart required" {
		t.Fatal(err)
	}
	listener, err := listenLocal("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_ = listener.Close()
	if _, err := listenLocal("0.0.0.0:8100"); err == nil {
		t.Fatal("non-local listen accepted")
	}
}

func TestBadSignatureIsNotUnpacked(t *testing.T) {
	updater := testUpdater(t)
	release := servePackage(t, updater, "0.1.0", "none", "stable", map[string][]byte{"ui/marker.txt": []byte("hello")})
	release.setSig([]byte(`{"algorithm":"ed25519","keyId":"prime-unlimited-os-1","signature":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=="}`))
	if err := updater.check(context.Background()); err == nil || err.Error() != "signature invalid" {
		t.Fatal(err)
	}
	if release.hits.Load() != 0 {
		t.Fatal("package was downloaded")
	}
	if _, err := os.Stat(filepath.Join(updater.root, "os", "notice.json")); !os.IsNotExist(err) {
		t.Fatal("notice created for a bad signature")
	}
	if _, err := os.Stat(filepath.Join(updater.root, "os", "slots", "a", "ui", "marker.txt")); !os.IsNotExist(err) {
		t.Fatal("package extracted")
	}
}

func TestOfflineCheckDoesNotOpenANotice(t *testing.T) {
	updater := testUpdater(t)
	updater.allowURL = func(string) bool { return true }
	updater.stableURL = "http://127.0.0.1:9/manifest.json"
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := updater.check(ctx); err != nil {
		t.Fatal(err)
	}
	status := updater.snapshot()
	if !status.Offline || status.Error != "" {
		t.Fatalf("status: %#v", status)
	}
	if _, err := os.Stat(filepath.Join(updater.root, "os", "notice.json")); !os.IsNotExist(err) {
		t.Fatal("offline check created a notice")
	}
}

func TestDeviceAndFirmwareMismatch(t *testing.T) {
	updater := testUpdater(t)
	servePackage(t, updater, "0.1.0", "none", "stable", map[string][]byte{"ui/marker.txt": []byte("hello")})
	updater.firmware = "4.0.0"
	if err := updater.check(context.Background()); err == nil || err.Error() != "firmware mismatch" {
		t.Fatal(err)
	}
	updater.firmware = "5.3.0"
	updater.model = "JP24"
	if err := updater.check(context.Background()); err == nil || err.Error() != "device mismatch" {
		t.Fatal(err)
	}
}

func TestCurrentInstalledVersionToleratesLaggingFirmwareChannel(t *testing.T) {
	updater := testUpdater(t)
	servePackage(t, updater, "0.1.0", "none", "stable", map[string][]byte{"ui/marker.txt": []byte("hello")})
	if err := os.WriteFile(filepath.Join(updater.root, "os-version"), []byte("0.1.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	updater.firmware = "5.4.0"
	if err := updater.check(context.Background()); err != nil {
		t.Fatal(err)
	}
	status := updater.snapshot()
	if status.Error != "" || status.UpdateAvailable || status.Available != "0.1.0" {
		t.Fatalf("status: %#v", status)
	}
}

func TestRestartAndLibraryPayloadsAreNotExtracted(t *testing.T) {
	updater := testUpdater(t)
	release := servePackage(t, updater, "0.1.0", "engine", "stable", map[string][]byte{"ui/marker.txt": []byte("hello")})
	if err := updater.check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := updater.install(context.Background()); err == nil || err.Error() != "restart required" {
		t.Fatal(err)
	}
	if release.hits.Load() != 0 {
		t.Fatal("restart:engine package was downloaded")
	}
	if _, err := os.Stat(filepath.Join(updater.root, "os", "slots", "a", "ui", "marker.txt")); !os.IsNotExist(err) {
		t.Fatal("restart:engine package was extracted")
	}

	other := testUpdater(t)
	libRelease := servePackage(t, other, "0.1.0", "none", "stable", map[string][]byte{"lib/evil.so": []byte("no")})
	if err := other.check(context.Background()); err == nil || err.Error() != "restart required" {
		t.Fatal(err)
	}
	if libRelease.hits.Load() != 0 {
		t.Fatal("lib payload was downloaded")
	}
}

func TestInstallIsTransactional(t *testing.T) {
	updater := testUpdater(t)
	var reexecPath string
	updater.reexec = func(path string, args []string) error {
		reexecPath = path
		if len(args) == 0 {
			t.Fatal("reexec args missing")
		}
		return nil
	}
	files := map[string][]byte{"ui/marker.txt": []byte("hello"), "bin/prime-os-updater": []byte("updater")}
	servePackage(t, updater, "0.1.0", "none", "stable", files)
	if err := updater.install(context.Background()); err == nil || err.Error() != "check required" {
		t.Fatal(err)
	}
	if err := updater.check(context.Background()); err != nil {
		t.Fatal(err)
	}
	notice, err := os.ReadFile(filepath.Join(updater.root, "os", "notice.json"))
	if err != nil || !bytes.Contains(notice, []byte(`"available":"0.1.0"`)) {
		t.Fatalf("notice: %s %v", notice, err)
	}
	updater.mu.Lock()
	updater.checkedAt = updater.checkedAt.Add(-checkFresh - time.Second)
	updater.mu.Unlock()
	if err := updater.install(context.Background()); err == nil || err.Error() != "check required" {
		t.Fatal(err)
	}
	if err := updater.check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := updater.install(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(reexecPath, filepath.Join("slots", "a", "bin", "prime-os-updater")) {
		t.Fatalf("reexec path: %s", reexecPath)
	}
	version, err := os.ReadFile(filepath.Join(updater.root, "os-version"))
	if err != nil || string(version) != "0.1.0\n" {
		t.Fatalf("version: %q %v", version, err)
	}
	qml, err := os.ReadFile(filepath.Join(updater.root, "os-version.qml"))
	if err != nil || !bytes.Contains(qml, []byte(`version: "0.1.0"`)) || bytes.Contains(qml, []byte("Engine OS")) {
		t.Fatalf("qml: %s %v", qml, err)
	}
	marker, err := os.ReadFile(filepath.Join(updater.root, "os", "slots", "a", "ui", "marker.txt"))
	if err != nil || string(marker) != "hello" {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(updater.root, "os", "slots", "a", "bin", "prime-os-updater"))
	if err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("updater mode: %v %v", info, err)
	}
	if _, err := os.Stat(filepath.Join(updater.root, "os", "notice.json")); err != nil {
		t.Fatal("completion notice disappeared before confirmation", err)
	}
	if err := updater.dismissNotice(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(updater.root, "os", "notice.json")); !os.IsNotExist(err) {
		t.Fatal("completion notice remained after dismissal")
	}
	matches, _ := filepath.Glob(filepath.Join(updater.root, "os", "incoming", "*.partial"))
	if len(matches) != 0 {
		t.Fatal("partial remained")
	}
	assertJail(t, updater.root)

	reexecPath = ""
	updater.reexec = func(string, []string) error {
		t.Fatal("reexec without a shipped updater")
		return nil
	}
	servePackage(t, updater, "0.2.0", "none", "stable", map[string][]byte{"ui/marker.txt": []byte("next")})
	if err := updater.check(context.Background()); err != nil || updater.install(context.Background()) != nil {
		t.Fatal("second install")
	}
	current, err := os.ReadFile(filepath.Join(updater.root, "os", "current"))
	if err != nil || string(current) != "b\n" {
		t.Fatalf("current: %q %v", current, err)
	}
	if data, err := os.ReadFile(filepath.Join(updater.root, "os", "slots", "a", "ui", "marker.txt")); err != nil || string(data) != "hello" {
		t.Fatal("previous slot lost")
	}
}

func TestHealthFailureRollsBack(t *testing.T) {
	updater := testUpdater(t)
	updater.health = func() error { return errors.New("down") }
	updater.reexec = func(string, []string) error {
		t.Fatal("reexec after failed health")
		return nil
	}
	servePackage(t, updater, "0.1.0", "none", "stable", map[string][]byte{"ui/marker.txt": []byte("hello"), "bin/prime-os-updater": []byte("updater")})
	if err := updater.check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := updater.install(context.Background()); err == nil {
		t.Fatal("unhealthy install succeeded")
	}
	version, err := os.ReadFile(filepath.Join(updater.root, "os-version"))
	if err != nil || string(version) != "0.0.1\n" {
		t.Fatalf("version: %q %v", version, err)
	}
	if _, err := os.Stat(filepath.Join(updater.root, "os", "current")); !os.IsNotExist(err) {
		t.Fatal("current remained after first-install rollback")
	}
}

func TestCorruptDownloadLeavesNoPackage(t *testing.T) {
	updater := testUpdater(t)
	release := servePackage(t, updater, "0.1.0", "none", "stable", map[string][]byte{"ui/marker.txt": []byte("hello")})
	if err := updater.check(context.Background()); err != nil {
		t.Fatal(err)
	}
	release.setZip([]byte("truncated"))
	if err := updater.install(context.Background()); err == nil || err.Error() != "signature invalid" {
		t.Fatal(err)
	}
	matches, _ := filepath.Glob(filepath.Join(updater.root, "os", "incoming", "*"))
	if len(matches) != 0 {
		t.Fatalf("incoming left behind: %v", matches)
	}
	if _, err := os.Stat(filepath.Join(updater.root, "os-version")); !os.IsNotExist(err) {
		t.Fatal("version written for a corrupt package")
	}
}

func TestPartialIsIgnoredOnRecovery(t *testing.T) {
	updater := testUpdater(t)
	partial := filepath.Join(updater.root, "os", "incoming", "aa.partial")
	bin := filepath.Join(updater.root, "os", "incoming", "aa.bin")
	if err := os.WriteFile(partial, []byte("cut"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := updater.recover(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(partial); !os.IsNotExist(err) {
		t.Fatal("partial kept")
	}
	if data, err := os.ReadFile(bin); err != nil || string(data) != "ok" {
		t.Fatal("verified bin removed")
	}
}

func TestJournalRecovery(t *testing.T) {
	updater := testUpdater(t)
	if err := os.WriteFile(filepath.Join(updater.root, "os", "journal"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := updater.recover(); err != nil {
		t.Fatal(err)
	}
	journalData, err := os.ReadFile(filepath.Join(updater.root, "os", "journal"))
	if err != nil || !bytes.Contains(journalData, []byte(`"state":"idle"`)) {
		t.Fatalf("journal: %s %v", journalData, err)
	}

	if err := writeVersionFiles(updater.root, "0.1.0"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(updater.root, "os", "current"), []byte("b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeJSONFile(filepath.Join(updater.root, "os", "journal"), journal{State: "staged", Slot: "b", Version: "0.1.0", Previous: "a", PreviousVersion: "0.0.1"}); err != nil {
		t.Fatal(err)
	}
	if err := updater.recover(); err != nil {
		t.Fatal(err)
	}
	version, _ := os.ReadFile(filepath.Join(updater.root, "os-version"))
	current, _ := os.ReadFile(filepath.Join(updater.root, "os", "current"))
	if string(version) != "0.0.1\n" || string(current) != "a\n" {
		t.Fatalf("staged rollback version=%q current=%q", version, current)
	}

	if err := os.MkdirAll(filepath.Join(updater.root, "os", "slots", "b", "ui"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(updater.root, "os", "slots", "b", "ui", "note"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(updater.root, "os", "current"), []byte("a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeJSONFile(filepath.Join(updater.root, "os", "journal"), journal{State: "staged", Slot: "b", Version: "0.1.0", Previous: "", PreviousVersion: "0.0.1"}); err != nil {
		t.Fatal(err)
	}
	if err := updater.recover(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(updater.root, "os", "slots", "b", "ui", "note")); !os.IsNotExist(err) {
		t.Fatal("uncommitted slot kept")
	}

	note := []byte("good")
	if err := os.MkdirAll(filepath.Join(updater.root, "os", "slots", "b", "ui"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(updater.root, "os", "slots", "b", "ui", "note"), []byte("bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeVersionFiles(updater.root, "0.1.0"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(updater.root, "os", "current"), []byte("b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeJSONFile(filepath.Join(updater.root, "os", "journal"), journal{
		State: "committed", Slot: "b", Version: "0.1.0", Previous: "a", PreviousVersion: "0.0.1",
		Files: map[string]string{"ui/note": sha(note)},
	}); err != nil {
		t.Fatal(err)
	}
	if err := updater.recover(); err != nil {
		t.Fatal(err)
	}
	version, _ = os.ReadFile(filepath.Join(updater.root, "os-version"))
	current, _ = os.ReadFile(filepath.Join(updater.root, "os", "current"))
	if string(version) != "0.0.1\n" || string(current) != "a\n" {
		t.Fatalf("hash rollback version=%q current=%q", version, current)
	}

	if err := os.WriteFile(filepath.Join(updater.root, "os", "slots", "b", "ui", "note"), note, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(updater.root, "os", "current"), []byte("a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeVersionFiles(updater.root, "0.1.0"); err != nil {
		t.Fatal(err)
	}
	if err := writeJSONFile(filepath.Join(updater.root, "os", "journal"), journal{
		State: "committed", Slot: "b", Version: "0.2.0", Previous: "a", PreviousVersion: "0.1.0",
		Files: map[string]string{"ui/note": sha(note)},
	}); err != nil {
		t.Fatal(err)
	}
	if err := updater.recover(); err != nil {
		t.Fatal(err)
	}
	version, _ = os.ReadFile(filepath.Join(updater.root, "os-version"))
	current, _ = os.ReadFile(filepath.Join(updater.root, "os", "current"))
	idle, _ := os.ReadFile(filepath.Join(updater.root, "os", "journal"))
	if string(version) != "0.1.0\n" || string(current) != "a\n" || !bytes.Contains(idle, []byte(`"state":"idle"`)) {
		t.Fatalf("mismatch switch version=%q current=%q journal=%s", version, current, idle)
	}

	if err := os.WriteFile(filepath.Join(updater.root, "os", "current"), []byte("b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeJSONFile(filepath.Join(updater.root, "os", "journal"), journal{
		State: "committed", Slot: "b", Version: "0.2.0", Previous: "a", PreviousVersion: "0.1.0",
		Files: map[string]string{"ui/note": sha(note)},
	}); err != nil {
		t.Fatal(err)
	}
	if err := updater.recover(); err != nil {
		t.Fatal(err)
	}
	version, _ = os.ReadFile(filepath.Join(updater.root, "os-version"))
	if string(version) != "0.2.0\n" {
		t.Fatalf("committed version restored as %q", version)
	}
}

func TestSnoozeSuppressesTheSameVersion(t *testing.T) {
	updater := testUpdater(t)
	servePackage(t, updater, "0.1.0", "none", "stable", map[string][]byte{"ui/marker.txt": []byte("hello")})
	if err := updater.check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := updater.later(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(updater.root, "os", "notice.json")); !os.IsNotExist(err) {
		t.Fatal("snooze left the notice")
	}
	if err := updater.check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(updater.root, "os", "notice.json")); !os.IsNotExist(err) {
		t.Fatal("same version recreated the notice")
	}
	servePackage(t, updater, "0.2.0", "none", "stable", map[string][]byte{"ui/marker.txt": []byte("next")})
	if err := updater.check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(updater.root, "os", "notice.json")); err != nil {
		t.Fatal("newer version stayed snoozed")
	}
}

func TestDevelopmentChannelRequiresDeveloperMode(t *testing.T) {
	updater := testUpdater(t)
	if err := os.WriteFile(filepath.Join(updater.root, "os", "channel"), []byte("development\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	servePackage(t, updater, "0.1.0", "none", "development", map[string][]byte{"ui/marker.txt": []byte("hello")})
	if err := updater.check(context.Background()); err == nil || err.Error() != "device mismatch" {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(updater.root, "auth"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(updater.root, "auth", "developer.mode"), []byte("enabled\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := updater.check(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestStatusIsTheSourceOfTruth(t *testing.T) {
	updater := testUpdater(t)
	tokenData, err := os.ReadFile(filepath.Join(updater.root, "os", "auth.token"))
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimSpace(string(tokenData))
	ui, err := os.ReadFile(filepath.Join(updater.root, "os", "ui", "UpdateNotice.qml"))
	if err != nil || bytes.Contains(ui, []byte(tokenMarker)) || !bytes.Contains(ui, []byte(token)) {
		t.Fatal("published notice kept the token marker")
	}
	info, err := os.Stat(filepath.Join(updater.root, "os", "ui", "AboutExtras.qml"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatal(info)
	}
	api := httptest.NewServer(updater)
	t.Cleanup(api.Close)
	response, err := http.Get(api.URL + "/api/v1/health")
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatal(response.StatusCode, err)
	}
	_ = response.Body.Close()
	response, err = http.Get(api.URL + "/api/v1/status")
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatal(response.StatusCode, err)
	}
	body, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if !bytes.Contains(body, []byte(`"installed":"0.0.1"`)) {
		t.Fatalf("status: %s", body)
	}
	post := func(path, bearer string) *http.Response {
		t.Helper()
		request, err := http.NewRequest(http.MethodPost, api.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if bearer != "" {
			request.Header.Set("Authorization", "Bearer "+bearer)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}
	response = post("/api/v1/install", "")
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing token: %d", response.StatusCode)
	}
	_ = response.Body.Close()
	response = post("/api/v1/install", strings.Repeat("ab", 32))
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong token: %d", response.StatusCode)
	}
	_ = response.Body.Close()
	response = post("/api/v1/install", token)
	responseBody, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusConflict || !bytes.Contains(responseBody, []byte("check required")) {
		t.Fatalf("install before check: %d %s", response.StatusCode, responseBody)
	}
	response, err = http.Get(api.URL + "/api/v1/status")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK || !bytes.Contains(body, []byte(`"error":"check required"`)) {
		t.Fatalf("status after 409: %d %s", response.StatusCode, body)
	}
	response = post("/api/v1/restart-accept", token)
	if response.StatusCode != http.StatusConflict {
		t.Fatalf("restart: %d", response.StatusCode)
	}
	_ = response.Body.Close()
	updater.mu.Lock()
	updater.status.RestartPending = true
	updater.status.Installed = "0.1.0"
	updater.mu.Unlock()
	response = post("/api/v1/restart-accept", token)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("accepted restart: %d", response.StatusCode)
	}
	_ = response.Body.Close()
	pending, err := os.ReadFile(filepath.Join(updater.root, "os", "pending-restart.json"))
	if err != nil || !bytes.Contains(pending, []byte(`"accepted":true`)) {
		t.Fatal(err)
	}
	assertJail(t, updater.root)
}

func TestBootstrapLocalInstallsInsideTheJail(t *testing.T) {
	updater := testUpdater(t)
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	trust, err := json.Marshal(trustKey{Algorithm: "ed25519", KeyID: osKeyID, PublicKey: base64.StdEncoding.EncodeToString(pub)})
	if err != nil {
		t.Fatal(err)
	}
	if err := writeAtomic(filepath.Join(updater.root, "os", "trust", "os-key.json"), append(trust, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	payload := map[string][]byte{"ui/marker.txt": []byte("hello")}
	zipBytes := makeZip(t, payload)
	raw, err := json.Marshal(manifest{
		SchemaVersion: 1, Product: productName, Version: "0.1.0", Channel: "stable",
		Notes: "bootstrap", EngineVersions: []string{"5.3.0"}, Restart: "none", KeyID: osKeyID,
		Artifacts: []artifact{{
			Model: "JC11S", Architecture: "armv7l", ABI: "gnueabihf", URL: defaultStableURL,
			Size: int64(len(zipBytes)), SHA256: sha(zipBytes),
			Files: []file{{Path: "ui/marker.txt", SHA256: sha(payload["ui/marker.txt"]), Mode: "0644"}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	sig, err := json.Marshal(signature{Algorithm: "ed25519", KeyID: osKeyID, Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(priv, raw))})
	if err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(updater.root, "os", "incoming", "manifest.json")
	signaturePath := filepath.Join(updater.root, "os", "incoming", "manifest.sig.json")
	packagePath := filepath.Join(updater.root, "os", "incoming", "package.bin")
	for path, data := range map[string][]byte{manifestPath: raw, signaturePath: sig, packagePath: zipBytes} {
		if err := writeAtomic(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := updater.bootstrapLocal("/etc/passwd", signaturePath, packagePath); err == nil {
		t.Fatal("bootstrap accepted a path outside the data root")
	}
	if err := updater.bootstrapLocal(manifestPath, signaturePath, packagePath); err != nil {
		t.Fatal(err)
	}
	version, err := os.ReadFile(filepath.Join(updater.root, "os-version"))
	if err != nil || string(version) != "0.1.0\n" {
		t.Fatalf("version %q %v", version, err)
	}
	assertJail(t, updater.root)
	raw[len(raw)-2] ^= 1
	if err := writeAtomic(manifestPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := updater.bootstrapLocal(manifestPath, signaturePath, packagePath); err == nil || err.Error() != "signature invalid" {
		t.Fatal(err)
	}
}

func TestExtractRejectsASymlink(t *testing.T) {
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	header := &zip.FileHeader{Name: "ui/link"}
	header.SetMode(os.ModeSymlink | 0o777)
	entry, err := writer.CreateHeader(header)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("target")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	_, err = extractPackage(buf.Bytes(), t.TempDir(), []file{{Path: "ui/link", SHA256: sha([]byte("target")), Mode: "0644"}})
	if err == nil {
		t.Fatal("symlink extracted")
	}
}

func TestAboutExtrasStaysIndependentOfTheModloader(t *testing.T) {
	if bytes.Count(aboutQML, []byte(tokenMarker)) != 1 {
		t.Fatal("about extras token marker drifted")
	}
	body := string(aboutQML)
	for _, needle := range []string{"/api/v1/check", "/api/v1/install", "/api/v1/later", "/api/v1/restart-accept", "127.0.0.1:8100"} {
		if !strings.Contains(body, needle) {
			t.Fatalf("about extras missing %s", needle)
		}
	}
	for _, banned := range []string{"127.0.0.1:8098", "127.0.0.1:8099", "ModLoader.qml", "__PRIME_UNLIMITED_AUTH_TOKEN__"} {
		if strings.Contains(body, banned) {
			t.Fatalf("about extras depends on the modloader via %s", banned)
		}
	}
}

func TestUpdateNoticeOwnsTheCompleteInstallFlow(t *testing.T) {
	body := string(noticeQML)
	for _, needle := range []string{"PRIME UNLIMITED OS WIRD AKTUALISIERT", "/api/v1/install", "/api/v1/dismiss", "payload.progress", "interval: 500", "150000"} {
		if !strings.Contains(body, needle) {
			t.Fatalf("update notice missing %s", needle)
		}
	}
}

func TestPreparedStableChannel(t *testing.T) {
	dist := filepath.Join("..", "channel", "dist")
	manifestData, err := os.ReadFile(filepath.Join(dist, "manifest.json"))
	if err != nil {
		t.Skip("channel dist is not built")
	}
	signatureData, err := os.ReadFile(filepath.Join(dist, "manifest.sig.json"))
	if err != nil {
		t.Fatal(err)
	}
	trustData, err := os.ReadFile(filepath.Join("..", "channel", "trust", "prime-unlimited-os-1.json"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := verifyManifest(manifestData, signatureData, trustData)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Version != "0.1.1" || doc.Restart != "none" || doc.Channel != "stable" || doc.KeyID != osKeyID {
		t.Fatalf("%+v", doc)
	}
	if !allowedFetchURL(defaultStableURL) || allowedFetchURL("http://127.0.0.1/manifest.json") || allowedFetchURL("https://example.com/os/update/manifest.json") {
		t.Fatal("production fetch policy changed")
	}
	zips := map[string][]byte{}
	for _, name := range []string{"jc11s.zip", "jp24.zip"} {
		payload, err := os.ReadFile(filepath.Join(dist, name))
		if err != nil {
			t.Fatal(err)
		}
		zips[name] = payload
	}
	if len(doc.Artifacts) != 2 {
		t.Fatalf("%d artifacts", len(doc.Artifacts))
	}
	for _, item := range doc.Artifacts {
		if !allowedFetchURL(item.URL) {
			t.Fatal(item.URL)
		}
		if err := validateFiles(item.Files); err != nil {
			t.Fatal(err)
		}
		if len(item.Files) != 1 || item.Files[0].Path != "bin/prime-runtime-broker" {
			t.Fatalf("%+v", item.Files)
		}
		name := "jc11s.zip"
		if item.Model == "JP24" {
			name = "jp24.zip"
		}
		if int64(len(zips[name])) != item.Size || sha(zips[name]) != item.SHA256 {
			t.Fatalf("%s hash", name)
		}
		reader, err := zip.NewReader(bytes.NewReader(zips[name]), int64(len(zips[name])))
		if err != nil || len(reader.File) != 1 || reader.File[0].Name != "bin/prime-runtime-broker" {
			t.Fatalf("%s entries", name)
		}
	}
}
