package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	rtclient "prime-unlimited/runtime-client"
)

type fakeCaps struct {
	version    string
	found      []rtclient.Capability
	subscribed []string
	released   []string
	needs      []rtclient.Need
}

func (f *fakeCaps) Discover() (string, []rtclient.Capability, error) {
	version := f.version
	if version == "" {
		version = "1.1.0"
	}
	return version, f.found, nil
}

func TestRuntimeMinimumVersion(t *testing.T) {
	fake := &fakeCaps{version: "1.0.9", found: []rtclient.Capability{{ID: "midi.observe", Sharing: "shared", Implemented: true}}}
	old := openRuntime
	runtimeMu.Lock()
	runtimeSess = nil
	openRuntime = func(string) (runtimeCaps, error) { return fake, nil }
	runtimeMu.Unlock()
	t.Cleanup(func() { runtimeMu.Lock(); runtimeSess = nil; openRuntime = old; runtimeMu.Unlock() })
	decl := &runtimeDecl{ABI: "1", Min: "1.1.0", Restart: "none", Capabilities: []runtimeNeed{{ID: "midi.observe", Mode: "shared"}}}
	if err := subscribeDeclared(t.TempDir(), "version-test", decl); err == nil || err.Error() != "runtime version too old" {
		t.Fatalf("minimum version not enforced: %v", err)
	}
}

func TestPublicRuntimeActivationErrors(t *testing.T) {
	for input, want := range map[string]string{
		"restart required":       "Engine restart required to activate this capability",
		"capability conflict":    "Required runtime capability is already in use",
		"secret internal detail": "activation state change failed",
	} {
		if got := publicActivationError(errors.New(input)); got != want {
			t.Fatalf("%s: %q", input, got)
		}
	}
}

func (f *fakeCaps) Subscribe(mod string, abi string, needs []rtclient.Need) error {
	if abi != "1" {
		return errors.New("runtime abi mismatch")
	}
	f.subscribed = append(f.subscribed, mod)
	f.needs = append(f.needs, needs...)
	return nil
}

func (f *fakeCaps) Release(mod string) error {
	f.released = append(f.released, mod)
	return nil
}

func TestRuntimeDeclarationIsGeneric(t *testing.T) {
	item, cacheRoot, stagingRoot, root := stagedInstallFixture(t)
	if _, err := installDisabledMod(item, "trusted-test", cacheRoot, stagingRoot, root); err != nil {
		t.Fatal(err)
	}
	fake := &fakeCaps{found: []rtclient.Capability{
		{ID: "midi.observe", Class: "observe", Sharing: "shared", Restart: "none", Since: "1.1.0", Implemented: true},
		{ID: "hw.controls", Class: "observe", Sharing: "shared", Restart: "none", Since: "1.1.0", Implemented: true},
		{ID: "audio.capture.primary", Class: "observe", Sharing: "exclusive", Restart: "engine", Since: "1.0.0", Implemented: true},
		{ID: "midi.inject", Class: "mutate", Sharing: "exclusive", Restart: "none", Since: "1.0.0", Implemented: false},
	}}
	calls := 0
	runtimeMu.Lock()
	runtimeSess = nil
	openRuntime = func(string) (runtimeCaps, error) {
		calls++
		return fake, nil
	}
	runtimeMu.Unlock()
	t.Cleanup(func() {
		runtimeMu.Lock()
		runtimeSess = nil
		openRuntime = openProductionRuntime
		runtimeMu.Unlock()
	})

	if _, err := setModEnabled(item.ID, true, root); err != nil {
		t.Fatal(err)
	}
	if calls != 0 || len(fake.subscribed) != 0 {
		t.Fatalf("mod without runtime.json touched the broker: calls=%d subs=%v", calls, fake.subscribed)
	}
	if _, err := setModEnabled(item.ID, false, root); err != nil {
		t.Fatal(err)
	}

	declPath := runtimePath(t, root, item.ID)
	writeDecl(t, declPath, `{"abi":"2","min":"1.1.0","restart":"none","capabilities":[{"id":"midi.observe","mode":"shared"}]}`)
	if _, err := setModEnabled(item.ID, true, root); err == nil || err.Error() != "runtime abi mismatch" {
		t.Fatalf("abi: %v", err)
	}
	if enabled(t, root, item.ID) || calls != 0 {
		t.Fatal("invalid declaration enabled the mod or called the broker")
	}

	writeDecl(t, declPath, `{"abi":"1","min":"1.1.0","restart":"none","capabilities":[{"id":"midi.observe","mode":"shared"},{"id":"hw.controls","mode":"shared"}]}`)
	if _, err := setModEnabled(item.ID, true, root); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || len(fake.subscribed) != 1 || fake.subscribed[0] != item.ID || len(fake.needs) != 2 {
		t.Fatalf("subscribe: calls=%d subs=%v needs=%v", calls, fake.subscribed, fake.needs)
	}
	raw, err := os.ReadFile(filepath.Join(root, "registry", "state.json"))
	if err != nil || strings.Contains(string(raw), "runtime") {
		t.Fatal("registry gained a runtime field")
	}
	if !knownServiceCapability("splash-image") || !knownServiceCapability("media-import") || !knownServiceCapability("capture-meter") || !knownServiceCapability("remote-control") || knownServiceCapability("midi.observe") {
		t.Fatal("service capability allowlist changed")
	}

	if _, err := setModEnabled(item.ID, false, root); err != nil {
		t.Fatal(err)
	}
	if len(fake.released) != 1 || fake.released[0] != item.ID {
		t.Fatalf("release: %#v", fake.released)
	}

	writeDecl(t, declPath, `{"abi":"1","min":"1.1.0","restart":"none","capabilities":[{"id":"midi.inject","mode":"exclusive"}]}`)
	before := len(fake.subscribed)
	if _, err := setModEnabled(item.ID, true, root); err == nil || err.Error() != "capability not implemented" {
		t.Fatalf("unimplemented: %v", err)
	}
	if enabled(t, root, item.ID) || len(fake.subscribed) != before {
		t.Fatal("unimplemented capability was subscribed")
	}

	writeDecl(t, declPath, `{"abi":"1","min":"1.1.0","restart":"none","capabilities":[{"id":"audio.capture.primary","mode":"shared"}]}`)
	if _, err := setModEnabled(item.ID, true, root); err == nil || err.Error() != "capability conflict" {
		t.Fatalf("conflict: %v", err)
	}

	writeDecl(t, declPath, `{"abi":"1","min":"1.1.0","restart":"none","capabilities":[{"id":"midi.observe","mode":"shared"}]}`)
	if _, err := setModEnabled(item.ID, true, root); err != nil {
		t.Fatal(err)
	}
	runtimeMu.Lock()
	runtimeSess = nil
	openRuntime = func(string) (runtimeCaps, error) { return nil, errRuntimeDown }
	runtimeMu.Unlock()
	if _, err := setModEnabled(item.ID, false, root); err != nil || enabled(t, root, item.ID) {
		t.Fatalf("disable while broker is down: %v", err)
	}
}

func runtimePath(t *testing.T, root, id string) string {
	t.Helper()
	state, err := loadRegistry(filepath.Join(root, "registry", "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	item := state.Mods[id]
	return filepath.Join(root, filepath.FromSlash(item.Root), filepath.FromSlash(filepath.Dir(item.Entrypoint)), "runtime.json")
}

func writeDecl(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func enabled(t *testing.T, root, id string) bool {
	t.Helper()
	state, err := loadRegistry(filepath.Join(root, "registry", "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	return state.Mods[id].Enabled
}
