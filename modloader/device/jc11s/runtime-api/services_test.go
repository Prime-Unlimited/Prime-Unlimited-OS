package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func serviceFixture(t *testing.T) (string, installedMod) {
	t.Helper()
	root, item := launcherFixture(t, "#!/bin/sh\nexit 0\n", true)
	binary := make([]byte, 64)
	copy(binary, []byte{0x7f, 'E', 'L', 'F', 1, 1})
	binary[18] = 40
	digest := sha256.Sum256(binary)
	item.Service = &serviceSpec{Binary: "mod/server", SHA256: hex.EncodeToString(digest[:]), Capability: "splash-image"}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(item.Root), "mod/server"), binary, 0600); err != nil {
		t.Fatal(err)
	}
	saveServiceFixture(t, root, item)
	return root, item
}

func saveServiceFixture(t *testing.T, root string, item installedMod) {
	t.Helper()
	if err := writeAtomicJSON(filepath.Join(root, "registry/state.json"), registryState{SchemaVersion: 1, Mods: map[string]installedMod{item.ID: item}}); err != nil {
		t.Fatal(err)
	}
}

func mockServices(t *testing.T) *[]string {
	t.Helper()
	oldCommand, oldBase, oldRoot, oldStopped := serviceCommand, serviceRunBase, serviceProvisioningAllowed, serviceStopped
	t.Cleanup(func() {
		serviceCommand, serviceRunBase, serviceProvisioningAllowed, serviceStopped = oldCommand, oldBase, oldRoot, oldStopped
	})
	serviceRunBase = filepath.Join(t.TempDir(), "run")
	serviceProvisioningAllowed = func() bool { return true }
	serviceStopped = func(string) bool { return true }
	calls := []string{}
	serviceCommand = func(name string, args ...string) error {
		calls = append(calls, name+" "+strings.Join(args, " "))
		return nil
	}
	return &calls
}

func TestServiceSandboxLifecycle(t *testing.T) {
	calls := mockServices(t)
	root, item := serviceFixture(t)
	if err := reconcileServices(root); err != nil {
		t.Fatal(err)
	}
	command := strings.Join(*calls, "\n")
	for _, required := range []string{"DynamicUser=yes", "ProtectSystem=strict", "NoNewPrivileges=yes", "CapabilityBoundingSet=", "KillMode=control-group", "StandardInput=file:", "--managed"} {
		if !strings.Contains(command, required) {
			t.Fatalf("missing sandbox property %s", required)
		}
	}
	record, err := loadServiceRecord(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(record.Credentials.WebToken) != 64 || len(record.Credentials.BrokerToken) != 64 || record.Credentials.WebToken == record.Credentials.BrokerToken {
		t.Fatal("tokens are not distinct 256-bit secrets")
	}
	if strings.Contains(command, record.Credentials.BrokerToken) || strings.Contains(command, record.Credentials.WebToken) {
		t.Fatal("secrets leaked into process arguments")
	}
	if _, err := setModEnabled(item.ID, false, root); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(*calls, "\n"), "systemctl stop "+serviceName(item.ID)+".service") {
		t.Fatal("disable did not stop service")
	}
	if _, err := loadServiceRecord(root, item.ID); !os.IsNotExist(err) {
		t.Fatal("disable retained broker credentials")
	}
	if _, err := uninstallDisabledMod(item.ID, root); err != nil {
		t.Fatal(err)
	}
}

func TestServiceStopsInSafeModeAndQuarantine(t *testing.T) {
	for _, mode := range []string{"safe", "quarantine"} {
		t.Run(mode, func(t *testing.T) {
			mockServices(t)
			root, item := serviceFixture(t)
			if err := reconcileServices(root); err != nil {
				t.Fatal(err)
			}
			if mode == "safe" {
				if _, err := setSafeMode(root, true); err != nil {
					t.Fatal(err)
				}
			} else {
				for i := 0; i < failureQuarantineThreshold; i++ {
					if _, err := recordRunOutcome(root, item.ID, false); err != nil {
						t.Fatal(err)
					}
				}
			}
			if _, err := loadServiceRecord(root, item.ID); !os.IsNotExist(err) {
				t.Fatal("blocked service kept credentials")
			}
		})
	}
}

func TestServiceRejectsTamperedBinaryAndSymlink(t *testing.T) {
	for _, attack := range []string{"contents", "symlink", "architecture"} {
		t.Run(attack, func(t *testing.T) {
			root, item := serviceFixture(t)
			path := filepath.Join(root, item.Root, "mod/server")
			data, _ := os.ReadFile(path)
			switch attack {
			case "contents":
				data[63] = 1
				_ = os.WriteFile(path, data, 0600)
			case "symlink":
				_ = os.Rename(path, path+".real")
				_ = os.Symlink(path+".real", path)
			case "architecture":
				item.Architecture = "aarch64"
			}
			if _, err := verifiedServiceBinary(root, item); err == nil {
				t.Fatal("unsafe binary accepted")
			}
		})
	}
}

func TestServiceLaunchFailureQuarantines(t *testing.T) {
	mockServices(t)
	root, item := serviceFixture(t)
	serviceCommand = func(name string, args ...string) error {
		if name == "systemd-run" {
			return errors.New("unsupported sandbox property")
		}
		return nil
	}
	for i := 0; i < failureQuarantineThreshold; i++ {
		if err := reconcileServices(root); err == nil {
			t.Fatal("failed provisioning reported success")
		}
	}
	safety, err := loadSafetyState(root)
	if err != nil || !safety.Mods[item.ID].Quarantined {
		t.Fatal("failed service not quarantined")
	}
}

func TestHealthyServiceClearsEarlierTransientFailure(t *testing.T) {
	mockServices(t)
	root, item := serviceFixture(t)
	if err := writeSafetyState(root, safetyState{SchemaVersion: 1, Mods: map[string]modSafetyState{
		item.ID: {FailureCount: 1, LastFailure: 1},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := reconcileServices(root); err != nil {
		t.Fatal(err)
	}
	safety, err := loadSafetyState(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := safety.Mods[item.ID]; exists {
		t.Fatal("healthy service retained a transient failure")
	}
}

func serviceAPIFixture(t *testing.T) (*server, string, installedMod, serviceRecord) {
	t.Helper()
	mockServices(t)
	root, item := serviceFixture(t)
	if err := reconcileServices(root); err != nil {
		t.Fatal(err)
	}
	record, err := loadServiceRecord(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	s := &server{root: root, authToken: strings.Repeat("x", 64), model: "JC11S", firmware: "5.3.0", architecture: "armv7l", abi: "gnueabihf",
		catalog: catalogState{Status: "valid", Trusted: true, Catalog: catalog{SchemaVersion: 2, Mods: []mod{{ID: item.ID, Version: item.Version, SHA256: item.PackageSHA256, Service: item.Service, Models: []string{"JC11S"}, Firmware: []string{"5.3.0"}, Architecture: "armv7l", ABI: "gnueabihf", Approval: &approval{Maintainer: "test", Devices: []string{"JC11S"}}}}}}}
	return s, root, item, record
}

func TestServiceBrokerWritesOnlyValidatedPNG(t *testing.T) {
	s, root, item, record := serviceAPIFixture(t)
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 4, 3))); err != nil {
		t.Fatal(err)
	}
	request := func(data []byte, token string) int {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/service-splash", bytes.NewReader(data))
		r.Header.Set("Content-Type", "image/png")
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w.Code
	}
	if code := request(pngData.Bytes(), s.authToken); code != 401 {
		t.Fatalf("mutation token accepted as broker token: %d", code)
	}
	if code := request(pngData.Bytes(), record.Credentials.WebToken); code != 401 {
		t.Fatalf("web token accepted as broker token: %d", code)
	}
	if code := request([]byte("not PNG"), record.Credentials.BrokerToken); code != 400 {
		t.Fatalf("invalid PNG accepted: %d", code)
	}
	if code := request(pngData.Bytes(), record.Credentials.BrokerToken); code != 200 {
		t.Fatalf("upload failed: %d", code)
	}
	actual, err := os.ReadFile(filepath.Join(root, "ui/splash/SplashScreen.png"))
	if err != nil || !bytes.Equal(actual, pngData.Bytes()) {
		t.Fatal("managed splash not saved")
	}
	item.Enabled = false
	saveServiceFixture(t, root, item)
	if code := request(pngData.Bytes(), record.Credentials.BrokerToken); code != 401 {
		t.Fatalf("disabled credential accepted: %d", code)
	}
}

func TestServiceAccessRequiresManagementAuthorization(t *testing.T) {
	s, _, item, record := serviceAPIFixture(t)
	for _, token := range []string{"", record.Credentials.BrokerToken, s.authToken} {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/service-access", strings.NewReader(`{"id":"`+item.ID+`"}`))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if token == s.authToken {
			if w.Code != 200 || !strings.Contains(w.Body.String(), "pairingCode") || strings.Contains(w.Body.String(), record.Credentials.WebToken) || strings.Contains(w.Body.String(), record.Credentials.BrokerToken) {
				t.Fatalf("invalid management response: %d", w.Code)
			}
		} else if w.Code != 401 {
			t.Fatalf("access token disclosed: %d", w.Code)
		}
	}
}

func TestServiceCatalogRevocationStopsService(t *testing.T) {
	s, root, item, _ := serviceAPIFixture(t)
	s.catalog.Catalog.Mods[0].Revoked = true
	if err := reconcileServicesPolicy(root, s.serviceApproved); err != nil {
		t.Fatal(err)
	}
	if _, err := loadServiceRecord(root, item.ID); !os.IsNotExist(err) {
		t.Fatal("revoked service retained credentials")
	}
}

func TestServiceStopFailurePreventsDisableAndCredentialRemoval(t *testing.T) {
	mockServices(t)
	root, item := serviceFixture(t)
	if err := reconcileServices(root); err != nil {
		t.Fatal(err)
	}
	serviceCommand = func(name string, args ...string) error { return errors.New("supervisor unavailable") }
	serviceStopped = func(string) bool { return false }
	if _, err := setModEnabled(item.ID, false, root); err == nil {
		t.Fatal("failed stop reported disabled")
	}
	state, err := loadRegistry(filepath.Join(root, "registry/state.json"))
	if err != nil || !state.Mods[item.ID].Enabled {
		t.Fatal("failed stop changed activation state")
	}
	if _, err := loadServiceRecord(root, item.ID); err != nil {
		t.Fatal("failed stop lost recovery record")
	}
}

func TestServiceRejectsUnsafeCapabilityDeclarations(t *testing.T) {
	for _, spec := range []*serviceSpec{
		{Binary: "../server", SHA256: strings.Repeat("a", 64), Capability: "splash-image"},
		{Binary: "mod/server", SHA256: strings.Repeat("a", 64), Capability: "root"},
		{Binary: "mod/server", SHA256: "bad", Capability: "splash-image"},
	} {
		if validateServiceSpec(spec) == nil {
			t.Fatal("unsafe service metadata accepted")
		}
	}
}

func installServiceMod(t *testing.T, root, id, packageDigest string) installedMod {
	t.Helper()
	binary := make([]byte, 64)
	copy(binary, []byte{0x7f, 'E', 'L', 'F', 1, 1})
	binary[18] = 40
	digest := sha256.Sum256(binary)
	item := installedMod{
		ID: id, Version: "1.0.0", PackageSHA256: packageDigest, CatalogID: "test",
		Architecture: "armv7l", ABI: "gnueabihf", Entrypoint: "mod/start.sh",
		Root: "mods/installed/" + id + "/1.0.0", Enabled: true,
		Service: &serviceSpec{Binary: "mod/server", SHA256: hex.EncodeToString(digest[:]), Capability: "splash-image"},
	}
	entrypoint := filepath.Join(root, filepath.FromSlash(item.Root), "mod", "start.sh")
	if err := os.MkdirAll(filepath.Dir(entrypoint), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(entrypoint, []byte("#!/bin/sh\nexit 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(entrypoint), "server"), binary, 0o600); err != nil {
		t.Fatal(err)
	}
	return item
}

func TestTwoServicesStartWithDistinctTokens(t *testing.T) {
	calls := mockServices(t)
	root := t.TempDir()
	first := installServiceMod(t, root, "service-one", strings.Repeat("a", 64))
	second := installServiceMod(t, root, "service-two", strings.Repeat("b", 64))
	if err := writeAtomicJSON(filepath.Join(root, "registry/state.json"), registryState{SchemaVersion: 1, Mods: map[string]installedMod{first.ID: first, second.ID: second}}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := planActivation(registryState{SchemaVersion: 1, Mods: map[string]installedMod{first.ID: first, second.ID: second}}, second.ID, true, root); err != nil {
		t.Fatal(err)
	}
	if err := reconcileServices(root); err != nil {
		t.Fatal(err)
	}
	command := strings.Join(*calls, "\n")
	for _, id := range []string{first.ID, second.ID} {
		if !strings.Contains(command, "--unit="+serviceName(id)) {
			t.Fatalf("unit for %s was not started", id)
		}
	}
	left, err := loadServiceRecord(root, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	right, err := loadServiceRecord(root, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if left.Credentials.BrokerToken == right.Credentials.BrokerToken || left.Credentials.WebToken == right.Credentials.WebToken {
		t.Fatal("service tokens were shared")
	}
}

func TestServiceStartFailureDoesNotBlockTheOther(t *testing.T) {
	calls := mockServices(t)
	root := t.TempDir()
	first := installServiceMod(t, root, "aaa-fail", strings.Repeat("a", 64))
	second := installServiceMod(t, root, "zzz-ok", strings.Repeat("b", 64))
	if err := writeAtomicJSON(filepath.Join(root, "registry/state.json"), registryState{SchemaVersion: 1, Mods: map[string]installedMod{first.ID: first, second.ID: second}}); err != nil {
		t.Fatal(err)
	}
	failedUnit := serviceName(first.ID)
	serviceCommand = func(name string, args ...string) error {
		line := name + " " + strings.Join(args, " ")
		*calls = append(*calls, line)
		if name == "systemd-run" && strings.Contains(line, failedUnit) {
			return errors.New("start failed")
		}
		return nil
	}
	if err := reconcileServices(root); err == nil || !strings.Contains(err.Error(), "start failed") {
		t.Fatalf("expected the failed start, got %v", err)
	}
	if !strings.Contains(strings.Join(*calls, "\n"), "--unit="+serviceName(second.ID)) {
		t.Fatal("the other service was not started")
	}
}

func TestDisabledLegacyCaptureCannotBlockIndependentServiceOnCentralRuntime(t *testing.T) {
	calls := mockServices(t)
	root, splash := serviceFixture(t)
	central := []byte("#!/bin/sh\nLD_PRELOAD=/data/prime-unlimited/lib/libprime-runtime.so.1:/data/prime-unlimited/lib/libprime-ui-hook.so /usr/Engine/Engine -d0\n")
	launcher, _ := linkLauncher(t, root, string(central))
	audio := splash
	audio.ID = "aaa-disabled-audio"
	audio.Root = "mods/installed/aaa-disabled-audio/1.0.0"
	audio.Enabled = false
	audio.Service = &serviceSpec{Binary: "mod/server", SHA256: splash.Service.SHA256, Capability: captureMeterCapability}
	if err := writeAtomicJSON(filepath.Join(root, "registry/state.json"), registryState{SchemaVersion: 1, Mods: map[string]installedMod{audio.ID: audio, splash.ID: splash}}); err != nil {
		t.Fatal(err)
	}
	if err := reconcileServices(root); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(*calls, "\n"), "--unit="+serviceName(splash.ID)) {
		t.Fatal("independent splash service was blocked")
	}
	got, _ := os.ReadFile(launcher)
	if !bytes.Equal(got, central) {
		t.Fatal("central launcher was changed")
	}
}

func TestRuntimeCaptureServiceUsesBrokerWithoutPreload(t *testing.T) {
	calls := mockServices(t)
	root, item := serviceFixture(t)
	item.Service.Capability = captureMeterCapability
	saveServiceFixture(t, root, item)
	decl, err := runtimeDeclarationPath(root, item)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(decl, []byte(`{"abi":"1","min":"0.1.1","restart":"engine","capabilities":[{"id":"audio.capture.observe","mode":"shared"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "os"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "os", "broker.token"), []byte(strings.Repeat("a", 64)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	oldOpen := openRuntime
	runtimeMu.Lock()
	runtimeSess = &fakeCaps{}
	runtimeMu.Unlock()
	t.Cleanup(func() { runtimeMu.Lock(); runtimeSess = nil; openRuntime = oldOpen; runtimeMu.Unlock() })
	if err := reconcileServices(root); err != nil {
		t.Fatal(err)
	}
	command := strings.Join(*calls, "\n")
	if !strings.Contains(command, "--runtime-managed") || strings.Contains(command, captureTapFile) {
		t.Fatalf("runtime service command: %s", command)
	}
	record, err := loadServiceRecord(root, item.ID)
	if err != nil || record.Credentials.RuntimeMod != item.ID || record.Credentials.RuntimeSocket == "" || len(record.Credentials.RuntimeToken) != 64 {
		t.Fatalf("runtime credentials missing: %v", err)
	}
}

func TestServicePairingCodeExpiryAttemptsAndSingleUse(t *testing.T) {
	s, root, item, record := serviceAPIFixture(t)
	issue := func() string {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/service-access", strings.NewReader(`{"id":"`+item.ID+`"}`))
		r.Header.Set("Authorization", "Bearer "+s.authToken)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("code issuance: %d", w.Code)
		}
		value, err := loadServiceRecord(root, item.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(value.PairingCode) != 6 {
			t.Fatal("not a six-digit code")
		}
		return value.PairingCode
	}
	pair := func(code, token string) int {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/service-pair", strings.NewReader(`{"code":"`+code+`"}`))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code == 200 && (!strings.Contains(w.Body.String(), record.Credentials.WebToken) || strings.Contains(w.Body.String(), record.Credentials.BrokerToken)) {
			t.Fatal("wrong pairing credential returned")
		}
		return w.Code
	}
	code := issue()
	if pair(code, s.authToken) != 401 || pair(code, record.Credentials.WebToken) != 401 {
		t.Fatal("unscoped pairing allowed")
	}
	if pair(code, record.Credentials.BrokerToken) != 200 {
		t.Fatal("valid code rejected")
	}
	if pair(code, record.Credentials.BrokerToken) != 429 {
		t.Fatal("code reused")
	}
	code = issue()
	wrong := "000000"
	if code == wrong {
		wrong = "999999"
	}
	for i := 0; i < 5; i++ {
		if pair(wrong, record.Credentials.BrokerToken) != 401 {
			t.Fatal("wrong code status")
		}
	}
	if pair(code, record.Credentials.BrokerToken) != 429 {
		t.Fatal("attempt limit bypassed")
	}
	code = issue()
	value, err := loadServiceRecord(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	value.PairingExpires = 1
	if err := writeAtomicJSON(serviceRecordPath(root, item.ID), value); err != nil {
		t.Fatal(err)
	}
	if pair(code, record.Credentials.BrokerToken) != 429 {
		t.Fatal("expired code accepted")
	}
}
