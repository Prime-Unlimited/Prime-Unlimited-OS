package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "embed"
)

//go:embed assets/UpdateNotice.qml
var noticeQML []byte

//go:embed assets/AboutExtras.qml
var aboutQML []byte

const (
	productName       = "prime-unlimited-os"
	osKeyID           = "prime-unlimited-os-1"
	tokenMarker       = "__PRIME_OS_AUTH_TOKEN__"
	maxArtifact       = 64 << 20
	maxNotes          = 16384
	checkFresh        = 15 * time.Minute
	productionRoot    = "/data/prime-unlimited"
	productionListen  = "127.0.0.1:8100"
	defaultStableURL  = "https://raw.githubusercontent.com/Prime-Unlimited/Prime-Unlimited-OS/os-stable/os/update/manifest.json"
	defaultDevelopURL = "https://raw.githubusercontent.com/Prime-Unlimited/Prime-Unlimited-OS/os-development/os/update/manifest.json"
)

// promoteSlotUpdater makes a signed updater delivered inside an OS slot survive
// the next boot. It only accepts the updater from the currently active slot.
func promoteSlotUpdater(root, executable string) error {
	current, err := os.ReadFile(filepath.Join(root, "os", "current"))
	if err != nil {
		return nil
	}
	slot := strings.TrimSpace(string(current))
	if slot != "a" && slot != "b" {
		return nil
	}
	expected := filepath.Clean(filepath.Join(root, "os", "slots", slot, "bin", "prime-os-updater"))
	if filepath.Clean(executable) != expected {
		return nil
	}
	payload, err := os.ReadFile(expected)
	if err != nil {
		return err
	}
	if len(payload) == 0 || len(payload) > maxArtifact {
		return errors.New("updater payload invalid")
	}
	target := filepath.Join(root, "bin", "prime-os-updater")
	installed, err := os.ReadFile(target)
	if err == nil && bytes.Equal(installed, payload) {
		return nil
	}
	return writeAtomic(target, payload, 0o755)
}

type manifest struct {
	SchemaVersion  int        `json:"schemaVersion"`
	Product        string     `json:"product"`
	Version        string     `json:"version"`
	Channel        string     `json:"channel"`
	Notes          string     `json:"notes"`
	EngineVersions []string   `json:"engineVersions"`
	Restart        string     `json:"restart"`
	KeyID          string     `json:"keyId"`
	Artifacts      []artifact `json:"artifacts"`
}

type artifact struct {
	Model        string `json:"model"`
	Architecture string `json:"architecture"`
	ABI          string `json:"abi"`
	URL          string `json:"url"`
	Size         int64  `json:"size"`
	SHA256       string `json:"sha256"`
	Files        []file `json:"files"`
}

type file struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Mode   string `json:"mode"`
}

type signature struct {
	Algorithm string `json:"algorithm"`
	KeyID     string `json:"keyId"`
	Signature string `json:"signature"`
}

type trustKey struct {
	Algorithm string `json:"algorithm"`
	KeyID     string `json:"keyId"`
	PublicKey string `json:"publicKey"`
}

type statusDoc struct {
	Installed       string `json:"installed"`
	Available       string `json:"available"`
	Channel         string `json:"channel"`
	UpdateAvailable bool   `json:"updateAvailable"`
	Offline         bool   `json:"offline"`
	Restart         string `json:"restart"`
	RestartPending  bool   `json:"restartPending"`
	Busy            bool   `json:"busy"`
	Phase           string `json:"phase,omitempty"`
	Progress        int    `json:"progress,omitempty"`
	Error           string `json:"error"`
}

type journal struct {
	State           string            `json:"state"`
	Slot            string            `json:"slot"`
	Version         string            `json:"version"`
	Previous        string            `json:"previous"`
	PreviousVersion string            `json:"previousVersion"`
	Files           map[string]string `json:"files"`
}

func (s *server) setProgress(phase string, progress int) {
	s.mu.Lock()
	s.status.Phase = phase
	s.status.Progress = progress
	s.mu.Unlock()
}

type server struct {
	root         string
	model        string
	architecture string
	abi          string
	firmware     string
	stableURL    string
	developURL   string
	client       *http.Client
	health       func() error
	reexec       func(string, []string) error
	allowURL     func(string) bool

	mu          sync.Mutex
	status      statusDoc
	checkedAt   time.Time
	manifest    manifest
	selected    artifact
	haveChecked bool
}

func productionOK(root, listen string) error {
	if root != productionRoot {
		return errors.New("root refused")
	}
	if listen != productionListen {
		return errors.New("listen refused")
	}
	return nil
}

func (s *server) prepare() error {
	for _, dir := range []string{"os", "os/ui", "os/trust", "os/incoming", "os/slots", "os/cache", "os/slots/a", "os/slots/b"} {
		if err := os.MkdirAll(filepath.Join(s.root, dir), 0o700); err != nil {
			return err
		}
	}
	if err := s.ensureToken(); err != nil {
		return err
	}
	if err := s.recover(); err != nil {
		return err
	}
	return s.publishUI()
}

func (s *server) ensureToken() error {
	path := filepath.Join(s.root, "os", "auth.token")
	if data, err := readPrivate(path, 128); err == nil && validToken(string(data)) {
		return nil
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return err
	}
	return writeAtomic(path, []byte(hex.EncodeToString(buf)+"\n"), 0o600)
}

func validToken(value string) bool {
	value = strings.TrimSpace(value)
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func (s *server) token() (string, error) {
	data, err := readPrivate(filepath.Join(s.root, "os", "auth.token"), 128)
	if err != nil || !validToken(string(data)) {
		return "", errors.New("os token unavailable")
	}
	return strings.TrimSpace(string(data)), nil
}

func (s *server) publishUI() error {
	token, err := s.token()
	if err != nil {
		return err
	}
	for _, item := range []struct {
		name string
		body []byte
	}{
		{"UpdateNotice.qml", noticeQML},
		{"AboutExtras.qml", aboutQML},
	} {
		if bytes.Count(item.body, []byte(tokenMarker)) != 1 {
			return errors.New("os ui template is invalid")
		}
		body := bytes.ReplaceAll(item.body, []byte(tokenMarker), []byte(token))
		if bytes.Contains(body, []byte(tokenMarker)) {
			return errors.New("os ui template is invalid")
		}
		if err := writeAtomic(filepath.Join(s.root, "os", "ui", item.name), body, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func (s *server) installedVersion() string {
	data, err := os.ReadFile(filepath.Join(s.root, "os-version"))
	version := strings.TrimSpace(string(data))
	if err != nil || !semver(version) {
		return "0.0.1"
	}
	return version
}

func (s *server) channel() string {
	data, err := os.ReadFile(filepath.Join(s.root, "os", "channel"))
	value := strings.TrimSpace(string(data))
	if err != nil || (value != "stable" && value != "development") {
		return "stable"
	}
	if value == "development" && !developerEnabled(s.root) {
		return "stable"
	}
	return value
}

func developerEnabled(root string) bool {
	data, err := os.ReadFile(filepath.Join(root, "auth", "developer.mode"))
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(data)) == "enabled"
}

func (s *server) manifestURL() string {
	if s.channel() == "development" {
		if s.developURL != "" {
			return s.developURL
		}
		return defaultDevelopURL
	}
	if s.stableURL != "" {
		return s.stableURL
	}
	return defaultStableURL
}

func allowedFetchURL(raw string) bool {
	return strings.HasPrefix(raw, "https://raw.githubusercontent.com/Prime-Unlimited/Prime-Unlimited-OS/") ||
		strings.HasPrefix(raw, "https://api.github.com/repos/Prime-Unlimited/Prime-Unlimited-OS/releases/assets/")
}

func (s *server) urlAllowed(raw string) bool {
	if s.allowURL != nil {
		return s.allowURL(raw)
	}
	return allowedFetchURL(raw)
}

func (s *server) fetch(ctx context.Context, raw string, limit int64) ([]byte, error) {
	if !s.urlAllowed(raw) || s.client == nil {
		return nil, errors.New("URL host or path refused")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(raw, "https://api.github.com/") {
		req.Header.Set("Accept", "application/octet-stream")
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, errors.New("response too large")
	}
	return data, nil
}

func decodeStrict(data []byte, value any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(value); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("trailing JSON")
	}
	return nil
}

func semver(value string) bool {
	parts := strings.Split(value, ".")
	if len(parts) != 3 {
		return false
	}
	for _, part := range parts {
		if part == "" || len(part) > 6 {
			return false
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}

func compareSemver(a, b string) int {
	as := strings.Split(a, ".")
	bs := strings.Split(b, ".")
	for i := 0; i < 3; i++ {
		av, _ := strconv.Atoi(as[i])
		bv, _ := strconv.Atoi(bs[i])
		if av < bv {
			return -1
		}
		if av > bv {
			return 1
		}
	}
	return 0
}

func verifyManifest(manifestData, signatureData, trustData []byte) (manifest, error) {
	var doc manifest
	var sig signature
	var trust trustKey
	if decodeStrict(manifestData, &doc) != nil || decodeStrict(signatureData, &sig) != nil || decodeStrict(trustData, &trust) != nil {
		return doc, errors.New("signature invalid")
	}
	pub, err := base64.StdEncoding.DecodeString(trust.PublicKey)
	sigBytes, sigErr := base64.StdEncoding.DecodeString(sig.Signature)
	if err != nil || sigErr != nil || trust.Algorithm != "ed25519" || sig.Algorithm != "ed25519" || trust.KeyID != osKeyID || sig.KeyID != osKeyID || doc.KeyID != osKeyID || len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, manifestData, sigBytes) {
		return doc, errors.New("signature invalid")
	}
	if doc.SchemaVersion != 1 || doc.Product != productName || !semver(doc.Version) || (doc.Channel != "stable" && doc.Channel != "development") || len(doc.Notes) > maxNotes || (doc.Restart != "none" && doc.Restart != "engine") || len(doc.EngineVersions) == 0 || len(doc.Artifacts) == 0 {
		return doc, errors.New("signature invalid")
	}
	return doc, nil
}

func (s *server) selectArtifact(doc manifest) (artifact, error) {
	return s.matchArtifact(doc, false)
}

func (s *server) matchArtifact(doc manifest, local bool) (artifact, error) {
	if !contains(doc.EngineVersions, s.firmware) {
		return artifact{}, errors.New("firmware mismatch")
	}
	for _, item := range doc.Artifacts {
		if item.Model != s.model || item.Architecture != s.architecture || item.ABI != s.abi {
			continue
		}
		if !semverSHA(item.SHA256) || item.Size < 1 || item.Size > maxArtifact || (!local && !s.urlAllowed(item.URL)) {
			return artifact{}, errors.New("device mismatch")
		}
		if err := validateFiles(item.Files); err != nil {
			return artifact{}, err
		}
		return item, nil
	}
	return artifact{}, errors.New("device mismatch")
}

func semverSHA(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func validateFiles(files []file) error {
	if len(files) == 0 || len(files) > 64 {
		return errors.New("package rejected")
	}
	seen := map[string]bool{}
	for _, item := range files {
		if strings.HasPrefix(item.Path, "lib/") || strings.Contains(item.Path, "libprime-runtime") {
			return errors.New("restart required")
		}
		if seen[item.Path] || !packagePath(item.Path) || !semverSHA(item.SHA256) || (item.Mode != "0644" && item.Mode != "0755") {
			return errors.New("package rejected")
		}
		seen[item.Path] = true
	}
	return nil
}

func packagePath(path string) bool {
	parts := strings.Split(path, "/")
	if len(parts) != 2 {
		return false
	}
	switch parts[0] {
	case "bin", "ui", "trust":
	default:
		return false
	}
	name := parts[1]
	if name == "" || name == "." || name == ".." || len(name) > 120 || strings.Contains(name, "..") {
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

func (s *server) check(ctx context.Context) error {
	s.mu.Lock()
	s.status.Channel = s.channel()
	s.status.Installed = s.installedVersion()
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	manifestURL := s.manifestURL()
	signatureURL := strings.TrimSuffix(manifestURL, ".json") + ".sig.json"
	body, err := s.fetch(ctx, manifestURL, 1<<20)
	if err != nil {
		s.markOffline()
		return nil
	}
	sig, err := s.fetch(ctx, signatureURL, 4096)
	if err != nil {
		s.markOffline()
		return nil
	}
	trust, err := readPrivate(filepath.Join(s.root, "os", "trust", "os-key.json"), 4096)
	if err != nil {
		s.mu.Lock()
		s.status.Offline = false
		s.status.Error = "signature invalid"
		s.mu.Unlock()
		return err
	}
	doc, err := verifyManifest(body, sig, trust)
	if err != nil {
		s.mu.Lock()
		s.status.Offline = false
		s.status.Error = "signature invalid"
		s.mu.Unlock()
		return err
	}
	if doc.Channel != s.channel() {
		s.mu.Lock()
		s.status.Error = "device mismatch"
		s.mu.Unlock()
		return errors.New("device mismatch")
	}
	selected, err := s.selectArtifact(doc)
	if err != nil {
		installed := s.installedVersion()
		// A firmware channel can briefly lag behind a device firmware update.
		// If that channel release is not newer than the Prime OS already
		// installed, report a healthy no-update state without selecting its
		// incompatible artifact. Newer incompatible releases remain blocked.
		if err.Error() == "firmware mismatch" && compareSemver(installed, doc.Version) >= 0 {
			s.mu.Lock()
			s.status.Installed = installed
			s.status.Available = doc.Version
			s.status.Channel = s.channel()
			s.status.UpdateAvailable = false
			s.status.Offline = false
			s.status.Restart = "none"
			s.status.Error = ""
			s.mu.Unlock()
			return removeFile(filepath.Join(s.root, "os", "notice.json"))
		}
		s.mu.Lock()
		s.status.Offline = false
		s.status.Error = err.Error()
		s.status.UpdateAvailable = false
		s.mu.Unlock()
		return err
	}
	_ = writeAtomic(filepath.Join(s.root, "os", "cache", "manifest.json"), body, 0o600)
	_ = writeAtomic(filepath.Join(s.root, "os", "cache", "manifest.sig.json"), sig, 0o600)
	installed := s.installedVersion()
	newer := compareSemver(installed, doc.Version) < 0
	s.mu.Lock()
	s.manifest = doc
	s.selected = selected
	s.checkedAt = time.Now()
	s.haveChecked = true
	s.status.Installed = installed
	s.status.Available = doc.Version
	s.status.Channel = s.channel()
	s.status.UpdateAvailable = newer
	s.status.Offline = false
	s.status.Restart = doc.Restart
	s.status.Error = ""
	s.mu.Unlock()
	if newer && s.snoozed() != doc.Version {
		return s.writeNotice(installed, doc)
	}
	return removeFile(filepath.Join(s.root, "os", "notice.json"))
}

func (s *server) markOffline() {
	s.mu.Lock()
	s.status.Offline = true
	s.status.Error = ""
	s.status.Installed = s.installedVersion()
	s.status.Channel = s.channel()
	s.mu.Unlock()
}

func (s *server) snoozed() string {
	data, err := os.ReadFile(filepath.Join(s.root, "os", "snooze"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func (s *server) writeNotice(installed string, doc manifest) error {
	notice := map[string]any{
		"installed": installed,
		"available": doc.Version,
		"channel":   doc.Channel,
		"restart":   doc.Restart,
		"snoozed":   false,
	}
	data, err := json.Marshal(notice)
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(s.root, "os", "notice.json"), append(data, '\n'), 0o600)
}

func (s *server) install(ctx context.Context) error {
	s.mu.Lock()
	if s.status.Busy {
		s.mu.Unlock()
		return errors.New("updater busy")
	}
	if !s.haveChecked || time.Since(s.checkedAt) > checkFresh {
		s.status.Error = "check required"
		s.mu.Unlock()
		return errors.New("check required")
	}
	doc := s.manifest
	selected := s.selected
	s.status.Busy = true
	s.status.Phase = "Update wird vorbereitet"
	s.status.Progress = 5
	s.status.Error = ""
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.status.Busy = false
		s.mu.Unlock()
	}()
	if doc.Restart != "none" {
		s.mu.Lock()
		s.status.Error = "restart required"
		s.mu.Unlock()
		return errors.New("restart required")
	}
	if err := validateFiles(selected.Files); err != nil {
		s.mu.Lock()
		s.status.Error = err.Error()
		s.mu.Unlock()
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	s.setProgress("Paket wird heruntergeladen", 15)
	partial := filepath.Join(s.root, "os", "incoming", selected.SHA256+".partial")
	final := filepath.Join(s.root, "os", "incoming", selected.SHA256+".bin")
	body, err := s.downloadVerified(ctx, selected.URL, partial, final, selected.Size, selected.SHA256)
	if err != nil {
		if err.Error() == "signature invalid" {
			s.mu.Lock()
			s.status.Error = "signature invalid"
			s.mu.Unlock()
			return err
		}
		s.mu.Lock()
		s.status.Error = "offline"
		s.mu.Unlock()
		return err
	}
	s.setProgress("Signatur und Paket werden geprüft", 40)
	return s.applyVerified(doc, selected, body)
}

func (s *server) bootstrapLocal(manifestPath, signaturePath, packagePath string) error {
	for _, path := range []string{manifestPath, signaturePath, packagePath} {
		if err := ownedInRoot(s.root, path); err != nil {
			return err
		}
	}
	manifestData, err := readPrivate(manifestPath, 1<<20)
	if err != nil {
		return err
	}
	signatureData, err := readPrivate(signaturePath, 4096)
	if err != nil {
		return err
	}
	trust, err := readPrivate(filepath.Join(s.root, "os", "trust", "os-key.json"), 4096)
	if err != nil {
		return errors.New("signature invalid")
	}
	doc, err := verifyManifest(manifestData, signatureData, trust)
	if err != nil {
		return err
	}
	if doc.Channel != s.channel() {
		return errors.New("device mismatch")
	}
	if doc.Restart != "none" {
		return errors.New("restart required")
	}
	selected, err := s.matchArtifact(doc, true)
	if err != nil {
		return err
	}
	body, err := readPrivate(packagePath, maxArtifact)
	if err != nil {
		return err
	}
	if int64(len(body)) != selected.Size || sha(body) != selected.SHA256 {
		return errors.New("signature invalid")
	}
	return s.applyVerified(doc, selected, body)
}

func ownedInRoot(root, path string) error {
	root = filepath.Clean(root)
	clean := filepath.Clean(path)
	rel, err := filepath.Rel(root, clean)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return errors.New("path refused")
	}
	info, err := os.Lstat(clean)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("unsafe file")
	}
	return nil
}

func (s *server) applyVerified(doc manifest, selected artifact, body []byte) error {
	s.setProgress("Inaktiver System-Slot wird vorbereitet", 55)
	slot, previous := s.inactiveSlot()
	slotDir := filepath.Join(s.root, "os", "slots", slot)
	if err := os.RemoveAll(slotDir); err != nil {
		return err
	}
	if err := os.MkdirAll(slotDir, 0o700); err != nil {
		return err
	}
	files, err := extractPackage(body, slotDir, selected.Files)
	if err != nil {
		_ = os.RemoveAll(slotDir)
		s.mu.Lock()
		s.status.Error = "package rejected"
		s.mu.Unlock()
		return err
	}
	s.setProgress("Rollback-Daten werden geschrieben", 70)
	previousVersion := s.installedVersion()
	rec := journal{State: "staged", Slot: slot, Version: doc.Version, Previous: previous, PreviousVersion: previousVersion, Files: files}
	if err := writeJSONFile(filepath.Join(s.root, "os", "journal"), rec); err != nil {
		return err
	}
	if err := writeAtomic(filepath.Join(s.root, "os", "current.next"), []byte(slot+"\n"), 0o600); err != nil {
		return err
	}
	if err := os.Rename(filepath.Join(s.root, "os", "current.next"), filepath.Join(s.root, "os", "current")); err != nil {
		return err
	}
	s.setProgress("Neuer System-Slot wird aktiviert", 85)
	if err := writeVersionFiles(s.root, doc.Version); err != nil {
		return err
	}
	rec.State = "committed"
	if err := writeJSONFile(filepath.Join(s.root, "os", "journal"), rec); err != nil {
		return err
	}
	if s.health != nil {
		s.setProgress("Systemdienste werden geprüft", 92)
		if err := s.health(); err != nil {
			_ = s.rollback(rec)
			s.mu.Lock()
			s.status.Error = "package rejected"
			s.mu.Unlock()
			return err
		}
	}
	s.mu.Lock()
	s.status.Installed = doc.Version
	s.status.UpdateAvailable = false
	s.status.RestartPending = false
	s.status.Error = ""
	s.status.Phase = "Prime Unlimited OS wurde aktualisiert"
	s.status.Progress = 100
	s.mu.Unlock()
	if s.reexec != nil && files["bin/prime-os-updater"] != "" {
		return s.reexec(filepath.Join(slotDir, "bin", "prime-os-updater"), os.Args)
	}
	return nil
}

func (s *server) dismissNotice() error {
	return removeFile(filepath.Join(s.root, "os", "notice.json"))
}

func (s *server) rollback(rec journal) error {
	if rec.Previous == "" {
		_ = os.Remove(filepath.Join(s.root, "os", "current"))
	} else if err := writeAtomic(filepath.Join(s.root, "os", "current"), []byte(rec.Previous+"\n"), 0o600); err != nil {
		return err
	}
	if err := writeVersionFiles(s.root, rec.PreviousVersion); err != nil {
		return err
	}
	rec.State = "idle"
	return writeJSONFile(filepath.Join(s.root, "os", "journal"), rec)
}

func (s *server) inactiveSlot() (string, string) {
	data, err := os.ReadFile(filepath.Join(s.root, "os", "current"))
	current := strings.TrimSpace(string(data))
	if err != nil || (current != "a" && current != "b") {
		return "a", ""
	}
	if current == "a" {
		return "b", "a"
	}
	return "a", "b"
}

func (s *server) recover() error {
	incoming := filepath.Join(s.root, "os", "incoming")
	entries, err := os.ReadDir(incoming)
	if err == nil {
		for _, entry := range entries {
			if strings.HasSuffix(entry.Name(), ".partial") {
				_ = os.Remove(filepath.Join(incoming, entry.Name()))
			}
		}
	}
	data, err := readPrivate(filepath.Join(s.root, "os", "journal"), 1<<20)
	if err != nil {
		return nil
	}
	var rec journal
	if decodeStrict(data, &rec) != nil {
		return writeJSONFile(filepath.Join(s.root, "os", "journal"), journal{State: "idle"})
	}
	current := s.currentSlot()
	switch rec.State {
	case "staged":
		if current == rec.Slot {
			return s.rollback(rec)
		}
		_ = os.RemoveAll(filepath.Join(s.root, "os", "slots", rec.Slot))
		_ = os.MkdirAll(filepath.Join(s.root, "os", "slots", rec.Slot), 0o700)
		rec.State = "idle"
		return writeJSONFile(filepath.Join(s.root, "os", "journal"), rec)
	case "committed":
		if current != rec.Slot {
			rec.State = "idle"
			return writeJSONFile(filepath.Join(s.root, "os", "journal"), rec)
		}
		if err := verifySlot(s.root, rec); err != nil {
			return s.rollback(rec)
		}
		return writeVersionFiles(s.root, rec.Version)
	default:
		return nil
	}
}

func (s *server) currentSlot() string {
	data, err := os.ReadFile(filepath.Join(s.root, "os", "current"))
	value := strings.TrimSpace(string(data))
	if err != nil || (value != "a" && value != "b") {
		return ""
	}
	return value
}

func verifySlot(root string, rec journal) error {
	for path, sum := range rec.Files {
		if !packagePath(path) {
			return errors.New("package rejected")
		}
		data, err := os.ReadFile(filepath.Join(root, "os", "slots", rec.Slot, path))
		if err != nil || sha(data) != sum {
			return errors.New("package rejected")
		}
	}
	return nil
}

func extractPackage(body []byte, slot string, files []file) (map[string]string, error) {
	reader, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return nil, err
	}
	want := map[string]file{}
	for _, item := range files {
		want[item.Path] = item
	}
	if len(reader.File) != len(want) {
		return nil, errors.New("package rejected")
	}
	got := map[string]string{}
	for _, entry := range reader.File {
		item, ok := want[entry.Name]
		if !ok || entry.FileInfo().Mode()&os.ModeSymlink != 0 || entry.FileInfo().IsDir() {
			return nil, errors.New("package rejected")
		}
		src, err := entry.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(src, maxArtifact+1))
		src.Close()
		if err != nil || int64(len(data)) > maxArtifact || sha(data) != item.SHA256 {
			return nil, errors.New("package rejected")
		}
		mode := os.FileMode(0o644)
		if item.Mode == "0755" {
			mode = 0o755
		}
		dest := filepath.Join(slot, item.Path)
		if err := writeAtomic(dest, data, mode); err != nil {
			return nil, err
		}
		got[item.Path] = item.SHA256
	}
	return got, nil
}

func writeVersionFiles(root, version string) error {
	if !semver(version) {
		return errors.New("package rejected")
	}
	qml := "import QtQuick 2.12\n\nItem {\n    property string version: \"" + version + "\"\n    visible: false\n}\n"
	if err := writeAtomic(filepath.Join(root, "os-version"), []byte(version+"\n"), 0o644); err != nil {
		return err
	}
	return writeAtomic(filepath.Join(root, "os-version.qml"), []byte(qml), 0o644)
}

func (s *server) later() error {
	s.mu.Lock()
	version := s.status.Available
	ok := s.haveChecked && version != ""
	s.mu.Unlock()
	if !ok {
		return errors.New("check required")
	}
	if err := writeAtomic(filepath.Join(s.root, "os", "snooze"), []byte(version+"\n"), 0o600); err != nil {
		return err
	}
	return removeFile(filepath.Join(s.root, "os", "notice.json"))
}

func (s *server) acceptRestart() error {
	s.mu.Lock()
	pending := s.status.RestartPending
	version := s.status.Installed
	s.mu.Unlock()
	if !pending {
		return errors.New("restart not pending")
	}
	body := []byte("{\"accepted\":true,\"version\":\"" + version + "\"}\n")
	return writeAtomic(filepath.Join(s.root, "os", "pending-restart.json"), body, 0o600)
}

func (s *server) snapshot() statusDoc {
	s.mu.Lock()
	defer s.mu.Unlock()
	doc := s.status
	if doc.Installed == "" {
		doc.Installed = s.installedVersion()
	}
	if doc.Channel == "" {
		doc.Channel = s.channel()
	}
	if doc.Restart == "" {
		doc.Restart = "none"
	}
	return doc
}

func (s *server) authorized(r *http.Request) bool {
	token, err := s.token()
	if err != nil {
		return false
	}
	got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if len(got) != len(token) {
		return false
	}
	diff := 0
	for i := range token {
		diff |= int(token[i] ^ got[i])
	}
	return diff == 0 && strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ")
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/api/v1/health":
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	case "/api/v1/status":
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		writeJSON(w, http.StatusOK, s.snapshot())
	case "/api/v1/notes":
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		s.mu.Lock()
		doc := notesView{Version: s.manifest.Version, Notes: s.manifest.Notes}
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, doc)
	case "/api/v1/check", "/api/v1/install", "/api/v1/later", "/api/v1/restart-accept", "/api/v1/dismiss":
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		if !s.authorized(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		var err error
		switch r.URL.Path {
		case "/api/v1/check":
			err = s.check(r.Context())
		case "/api/v1/install":
			err = s.install(r.Context())
		case "/api/v1/later":
			err = s.later()
		case "/api/v1/dismiss":
			err = s.dismissNotice()
		default:
			err = s.acceptRestart()
		}
		if err != nil {
			code := http.StatusConflict
			if err.Error() == "signature invalid" || err.Error() == "unauthorized" {
				code = http.StatusConflict
			}
			s.mu.Lock()
			if s.status.Error == "" {
				s.status.Error = err.Error()
			}
			message := s.status.Error
			s.mu.Unlock()
			writeJSON(w, code, map[string]string{"error": message})
			return
		}
		writeJSON(w, http.StatusOK, s.snapshot())
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	}
}

type notesView struct {
	Version string `json:"version"`
	Notes   string `json:"notes"`
}

func removeFile(path string) error {
	err := os.Remove(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (s *server) downloadVerified(ctx context.Context, raw, partial, final string, size int64, sum string) ([]byte, error) {
	if !s.urlAllowed(raw) || s.client == nil {
		_ = os.Remove(partial)
		return nil, errors.New("URL host or path refused")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(raw, "https://api.github.com/") {
		req.Header.Set("Accept", "application/octet-stream")
	}
	resp, err := s.client.Do(req)
	if err != nil {
		_ = os.Remove(partial)
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_ = os.Remove(partial)
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	file, err := os.OpenFile(partial, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	if err := file.Chmod(0o600); err != nil {
		_ = file.Close()
		_ = os.Remove(partial)
		return nil, err
	}
	hasher := sha256.New()
	var buf bytes.Buffer
	written, copyErr := io.Copy(io.MultiWriter(file, hasher, &buf), io.LimitReader(resp.Body, size+1))
	syncErr := file.Sync()
	closeErr := file.Close()
	if copyErr != nil || syncErr != nil || closeErr != nil || written != size || hex.EncodeToString(hasher.Sum(nil)) != sum {
		_ = os.Remove(partial)
		if copyErr != nil {
			return nil, copyErr
		}
		if syncErr != nil {
			return nil, syncErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
		return nil, errors.New("signature invalid")
	}
	if err := os.Rename(partial, final); err != nil {
		_ = os.Remove(partial)
		return nil, err
	}
	if dir, dirErr := os.Open(filepath.Dir(final)); dirErr == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}
	return buf.Bytes(), nil
}

func writeJSON(w http.ResponseWriter, code int, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		http.Error(w, "json", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write(append(data, '\n'))
}

func writeAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("unsafe directory")
	}
	tmp, err := os.CreateTemp(dir, ".part-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(mode); err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	ok = true
	directory, err := os.Open(dir)
	if err != nil {
		return err
	}
	err = directory.Sync()
	closeErr := directory.Close()
	if err != nil {
		return err
	}
	return closeErr
}

func writeJSONFile(path string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return writeAtomic(path, append(data, '\n'), 0o600)
}

func readPrivate(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0o077 != 0 {
		return nil, errors.New("unsafe file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, errors.New("unsafe file")
	}
	return data, nil
}

func sha(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func listenLocal(address string) (net.Listener, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.Equal(net.ParseIP("127.0.0.1")) || port == "" {
		return nil, errors.New("listen refused")
	}
	return net.Listen("tcp", address)
}
