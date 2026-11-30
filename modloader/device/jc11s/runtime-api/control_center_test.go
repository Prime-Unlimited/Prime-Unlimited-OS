package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tileFixture(t *testing.T, root, id string, slot int, enabled bool) installedMod {
	t.Helper()
	base := filepath.Join(root, "mods", "installed", id, "1.0.0", "ui")
	if err := os.MkdirAll(base, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "tile.svg"), []byte("<svg/>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "Panel.qml"), []byte("import QtQuick 2.12\nItem { signal closeRequested() }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return installedMod{
		ID: id, Version: "1.0.0", PackageSHA256: strings.Repeat("a", 64), CatalogID: "test",
		Architecture: "armv7l", ABI: "gnueabihf", Entrypoint: "start.sh",
		Root: filepath.ToSlash(filepath.Join("mods", "installed", id, "1.0.0")), Enabled: enabled,
		ControlCenter: &controlCenterSpec{Tile: "ui/tile.svg", Panel: "ui/Panel.qml"}, ControlCenterSlot: slot,
	}
}

func TestControlCenterSpecValidation(t *testing.T) {
	valid := &controlCenterSpec{Tile: "mod/ui/tile.svg", Panel: "mod/ui/Panel.qml"}
	if err := validateControlCenterSpec(valid); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []*controlCenterSpec{
		{Tile: "../tile.svg", Panel: "ui/Panel.qml"},
		{Tile: "ui/tile.qml", Panel: "ui/Panel.qml"},
		{Tile: "ui/tile.svg", Panel: "ui/panel.js"},
		{Tile: "ui/same.qml", Panel: "ui/same.qml"},
	} {
		if validateControlCenterSpec(invalid) == nil {
			t.Fatalf("accepted invalid spec %#v", invalid)
		}
	}
}

func TestNextControlCenterSlotIncludesDisabledReservations(t *testing.T) {
	state := emptyRegistry()
	state.Mods["one"] = installedMod{ControlCenter: &controlCenterSpec{}, ControlCenterSlot: 1, Enabled: false}
	state.Mods["three"] = installedMod{ControlCenter: &controlCenterSpec{}, ControlCenterSlot: 3, Enabled: true}
	if got := nextControlCenterSlot(state); got != 2 {
		t.Fatalf("slot = %d", got)
	}
}

func TestEnabledControlCenterTilesAreSafeSortedAndEnabledOnly(t *testing.T) {
	root := t.TempDir()
	first := tileFixture(t, root, "first", 2, true)
	second := tileFixture(t, root, "second", 1, true)
	disabled := tileFixture(t, root, "disabled", 3, false)
	state := registryState{SchemaVersion: 1, Mods: map[string]installedMod{"first": first, "second": second, "disabled": disabled}}
	if err := writeAtomicJSON(filepath.Join(root, "registry", "state.json"), state); err != nil {
		t.Fatal(err)
	}
	tiles, err := enabledControlCenterTiles(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(tiles) != 2 || tiles[0].ID != "second" || tiles[0].Slot != 1 || tiles[1].ID != "first" || tiles[1].Slot != 2 {
		t.Fatalf("tiles %#v", tiles)
	}
	if !strings.HasPrefix(tiles[0].Tile, "file://") || !strings.HasSuffix(tiles[0].Panel, "/ui/Panel.qml") {
		t.Fatalf("unsafe response %#v", tiles[0])
	}
	if err := os.Chmod(filepath.Join(root, filepath.FromSlash(first.Root), "ui", "tile.svg"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := enabledControlCenterTiles(root); err == nil {
		t.Fatal("unsafe tile was exposed")
	}
}

func TestControlCenterTilesEndpoint(t *testing.T) {
	root := t.TempDir()
	item := tileFixture(t, root, "panel", 1, true)
	if err := writeAtomicJSON(filepath.Join(root, "registry", "state.json"), registryState{SchemaVersion: 1, Mods: map[string]installedMod{item.ID: item}}); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	(&server{root: root}).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/control-center-tiles", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"slot":1`) || !strings.Contains(response.Body.String(), `"id":"panel"`) {
		t.Fatalf("status %d body %s", response.Code, response.Body.String())
	}
}

func TestRegistryRejectsDuplicateControlCenterSlots(t *testing.T) {
	state := emptyRegistry()
	first := tileFixture(t, t.TempDir(), "first", 1, false)
	second := tileFixture(t, t.TempDir(), "second", 1, false)
	state.Mods[first.ID], state.Mods[second.ID] = first, second
	if validateRegistryState(state) == nil {
		t.Fatal("duplicate slots accepted")
	}
}

func TestControlCenterTileInstallEnableDisableUninstallLifecycle(t *testing.T) {
	payload := makeZIP(t, []zipEntry{
		{name: "mod/start.sh", data: "#!/bin/sh\n", mode: 0o777},
		{name: "mod/ui/tile.svg", data: "<svg/>", mode: 0o644},
		{name: "mod/ui/Panel.qml", data: "import QtQuick 2.12\nItem { signal closeRequested() }\n", mode: 0o644},
	})
	item, cacheRoot := cachedZIP(t, payload)
	item.Version, item.Architecture, item.ABI, item.Entrypoint = "1.0.0", "armv7l", "gnueabihf", "mod/start.sh"
	item.Approval = &approval{Maintainer: "Prime Unlimited", Devices: []string{"JC11S"}}
	item.ControlCenter = &controlCenterSpec{Tile: "mod/ui/tile.svg", Panel: "mod/ui/Panel.qml"}
	stagingRoot, root := filepath.Join(t.TempDir(), "stage"), t.TempDir()
	if _, err := stagePackage(item, cacheRoot, stagingRoot, defaultStageLimits); err != nil {
		t.Fatal(err)
	}
	if _, err := installDisabledMod(item, "trusted-test", cacheRoot, stagingRoot, root); err != nil {
		t.Fatal(err)
	}
	state, err := loadRegistry(filepath.Join(root, "registry", "state.json"))
	if err != nil || state.Mods[item.ID].ControlCenterSlot != 1 {
		t.Fatalf("installed tile slot %#v %v", state.Mods[item.ID], err)
	}
	if tiles, err := enabledControlCenterTiles(root); err != nil || len(tiles) != 0 {
		t.Fatalf("disabled tiles %#v %v", tiles, err)
	}
	if _, err := setModEnabled(item.ID, true, root); err != nil {
		t.Fatal(err)
	}
	if tiles, err := enabledControlCenterTiles(root); err != nil || len(tiles) != 1 || tiles[0].Slot != 1 {
		t.Fatalf("enabled tiles %#v %v", tiles, err)
	}
	if _, err := setModEnabled(item.ID, false, root); err != nil {
		t.Fatal(err)
	}
	state, err = loadRegistry(filepath.Join(root, "registry", "state.json"))
	if err != nil || state.Mods[item.ID].ControlCenterSlot != 1 {
		t.Fatalf("disabled reservation %#v %v", state.Mods[item.ID], err)
	}
	if _, err := uninstallDisabledMod(item.ID, root); err != nil {
		t.Fatal(err)
	}
	state, err = loadRegistry(filepath.Join(root, "registry", "state.json"))
	if err != nil || len(state.Mods) != 0 || nextControlCenterSlot(state) != 1 {
		t.Fatalf("released slot %#v %v", state, err)
	}
}
