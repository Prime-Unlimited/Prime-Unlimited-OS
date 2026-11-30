package main

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type controlCenterTileRecord struct {
	ID    string `json:"id"`
	Slot  int    `json:"slot"`
	Tile  string `json:"tile"`
	Panel string `json:"panel"`
}

func validateControlCenterSpec(spec *controlCenterSpec) error {
	if spec == nil {
		return nil
	}
	tile, tileErr := safeArchivePath(spec.Tile, defaultStageLimits)
	panel, panelErr := safeArchivePath(spec.Panel, defaultStageLimits)
	if tileErr != nil || tile != spec.Tile || panelErr != nil || panel != spec.Panel {
		return errors.New("invalid control center asset path")
	}
	lowerTile := strings.ToLower(spec.Tile)
	if !(strings.HasSuffix(lowerTile, ".svg") || strings.HasSuffix(lowerTile, ".png") || strings.HasSuffix(lowerTile, ".jpg") || strings.HasSuffix(lowerTile, ".jpeg")) {
		return errors.New("invalid control center tile image")
	}
	if !strings.HasSuffix(strings.ToLower(spec.Panel), ".qml") {
		return errors.New("invalid control center panel")
	}
	if spec.Tile == spec.Panel {
		return errors.New("control center assets must be distinct")
	}
	return nil
}

func nextControlCenterSlot(state registryState) int {
	used := map[int]bool{}
	for _, item := range state.Mods {
		if item.ControlCenter != nil && item.ControlCenterSlot > 0 {
			used[item.ControlCenterSlot] = true
		}
	}
	for slot := 1; ; slot++ {
		if !used[slot] {
			return slot
		}
	}
}

func enabledControlCenterTiles(root string) ([]controlCenterTileRecord, error) {
	state, err := loadRegistry(filepath.Join(root, "registry", "state.json"))
	if err != nil {
		return nil, err
	}
	result := []controlCenterTileRecord{}
	seenSlots := map[int]bool{}
	for _, item := range state.Mods {
		if !item.Enabled || item.ControlCenter == nil {
			continue
		}
		if item.ControlCenterSlot < 1 || seenSlots[item.ControlCenterSlot] {
			return nil, errors.New("invalid control center slot registry")
		}
		seenSlots[item.ControlCenterSlot] = true
		base := filepath.Join(root, filepath.FromSlash(item.Root))
		tile := filepath.Join(base, filepath.FromSlash(item.ControlCenter.Tile))
		panel := filepath.Join(base, filepath.FromSlash(item.ControlCenter.Panel))
		for _, check := range []struct {
			path string
			max  int64
		}{{tile, 2 * 1024 * 1024}, {panel, 2 * 1024 * 1024}} {
			info, statErr := os.Lstat(check.path)
			if statErr != nil || validateOwnedRegularFile(info, 0o600) != nil || info.Size() < 1 || info.Size() > check.max {
				return nil, errors.New("enabled control center asset is missing or unsafe")
			}
		}
		result = append(result, controlCenterTileRecord{ID: item.ID, Slot: item.ControlCenterSlot, Tile: "file://" + tile, Panel: "file://" + panel})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Slot < result[j].Slot })
	return result, nil
}
