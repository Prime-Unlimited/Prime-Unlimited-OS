package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	rtclient "prime-unlimited/runtime-client"
)

const productionDataRoot = "/data/prime-unlimited"

var errRuntimeDown = errors.New("runtime broker unavailable")

// runtimeCaps is the broker interface every mod uses.
// Discover lists the table. Subscribe grants and subscribes. Release drops the grant.
type runtimeCaps interface {
	Discover() (string, []rtclient.Capability, error)
	Subscribe(mod string, abi string, needs []rtclient.Need) error
	Release(mod string) error
}

var (
	runtimeMu     sync.Mutex
	runtimeSess   runtimeCaps
	runtimeHeldBy runtimeCaps
	runtimeHeld   = map[string]bool{}
	openRuntime   = openProductionRuntime
)

type runtimeDecl struct {
	ABI          string        `json:"abi"`
	Min          string        `json:"min"`
	Restart      string        `json:"restart"`
	Optional     bool          `json:"optional,omitempty"`
	Capabilities []runtimeNeed `json:"capabilities"`
}

type runtimeNeed struct {
	ID   string `json:"id"`
	Mode string `json:"mode"`
}

func openProductionRuntime(root string) (runtimeCaps, error) {
	if root != productionDataRoot {
		return nil, errRuntimeDown
	}
	data, err := readOwnedFile(filepath.Join(root, "os", "broker.token"), 128, "broker token")
	if err != nil {
		return nil, errRuntimeDown
	}
	token := strings.TrimSpace(string(data))
	if len(token) != 64 {
		return nil, errRuntimeDown
	}
	conn, err := rtclient.Dial("/run/prime-unlimited/broker.sock", token)
	if err != nil {
		return nil, errRuntimeDown
	}
	conn.KeepAlive(400 * time.Millisecond)
	return conn, nil
}

func runtimeSession(root string) (runtimeCaps, error) {
	runtimeMu.Lock()
	defer runtimeMu.Unlock()
	if runtimeSess != nil {
		return runtimeSess, nil
	}
	sess, err := openRuntime(root)
	if err != nil {
		return nil, err
	}
	runtimeSess = sess
	runtimeHeldBy = sess
	runtimeHeld = map[string]bool{}
	return sess, nil
}

func runtimeIsHeld(sess runtimeCaps, id string) bool {
	runtimeMu.Lock()
	defer runtimeMu.Unlock()
	return runtimeHeldBy == sess && runtimeHeld[id]
}

func markRuntimeHeld(sess runtimeCaps, id string, held bool) {
	runtimeMu.Lock()
	defer runtimeMu.Unlock()
	if runtimeHeldBy != sess {
		runtimeHeldBy = sess
		runtimeHeld = map[string]bool{}
	}
	if held {
		runtimeHeld[id] = true
	} else {
		delete(runtimeHeld, id)
	}
}

func forgetRuntimeSession(sess runtimeCaps) {
	runtimeMu.Lock()
	defer runtimeMu.Unlock()
	if runtimeSess == sess {
		runtimeSess = nil
		runtimeHeldBy = nil
		runtimeHeld = map[string]bool{}
	}
}

func loadRuntimeDeclaration(root string, item installedMod) (*runtimeDecl, error) {
	path, err := runtimeDeclarationPath(root, item)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 {
		return nil, errors.New("runtime declaration is invalid")
	}
	data, err := readOwnedFile(path, 4096, "runtime declaration")
	if err != nil {
		return nil, errors.New("runtime declaration is invalid")
	}
	var decl runtimeDecl
	if decodeStrictJSON(data, &decl) != nil {
		return nil, errors.New("runtime declaration is invalid")
	}
	if err := validateRuntimeDecl(decl); err != nil {
		return nil, err
	}
	return &decl, nil
}

func runtimeDeclarationPath(root string, item installedMod) (string, error) {
	entrypoint, err := safeArchivePath(item.Entrypoint, defaultStageLimits)
	if item.Root == "" || strings.Contains(item.Root, "..") || err != nil || entrypoint != item.Entrypoint {
		return "", errors.New("runtime declaration is invalid")
	}
	// Archives contain one signed mod directory (the directory that owns the
	// entrypoint). runtime.json lives there, not in the transaction/version
	// directory that contains the extracted archive tree.
	path := filepath.Join(root, filepath.FromSlash(item.Root), filepath.FromSlash(filepath.Dir(entrypoint)), "runtime.json")
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("runtime declaration is invalid")
	}
	return path, nil
}

func validateRuntimeDecl(decl runtimeDecl) error {
	if decl.ABI != "1" || !semver3(decl.Min) || (decl.Restart != "none" && decl.Restart != "engine") {
		return errors.New("runtime abi mismatch")
	}
	if len(decl.Capabilities) == 0 || len(decl.Capabilities) > 16 {
		return errors.New("runtime declaration is invalid")
	}
	seen := map[string]bool{}
	for _, item := range decl.Capabilities {
		if item.ID == "" || seen[item.ID] || (item.Mode != "shared" && item.Mode != "exclusive") {
			return errors.New("runtime declaration is invalid")
		}
		seen[item.ID] = true
	}
	return nil
}

func semver3(value string) bool {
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

func matchCaps(needs []rtclient.Need, found []rtclient.Capability) error {
	index := make(map[string]rtclient.Capability, len(found))
	for _, item := range found {
		index[item.ID] = item
	}
	seen := map[string]bool{}
	for _, need := range needs {
		item, ok := index[need.ID]
		if !ok || seen[need.ID] {
			return errors.New("capability unknown")
		}
		seen[need.ID] = true
		if !item.Implemented {
			return errors.New("capability not implemented")
		}
		mode := need.Mode
		if mode == "" {
			mode = item.Sharing
		}
		if mode != "shared" && mode != "exclusive" {
			return errors.New("runtime declaration is invalid")
		}
		if item.Sharing == "exclusive" && mode == "shared" {
			return errors.New("capability conflict")
		}
	}
	return nil
}

func subscribeDeclared(root, id string, decl *runtimeDecl) error {
	sess, err := runtimeSession(root)
	if err != nil {
		return err
	}
	if runtimeIsHeld(sess, id) {
		return nil
	}
	version, found, err := sess.Discover()
	if err != nil {
		forgetRuntimeSession(sess)
		return err
	}
	if compareSemver3(version, decl.Min) < 0 {
		return errors.New("runtime version too old")
	}
	needs := make([]rtclient.Need, 0, len(decl.Capabilities))
	for _, item := range decl.Capabilities {
		needs = append(needs, rtclient.Need{ID: item.ID, Mode: item.Mode})
	}
	if err := matchCaps(needs, found); err != nil {
		return err
	}
	if err := sess.Subscribe(id, decl.ABI, needs); err != nil {
		forgetRuntimeSession(sess)
		return err
	}
	markRuntimeHeld(sess, id, true)
	return nil
}

func compareSemver3(left, right string) int {
	if !semver3(left) || !semver3(right) {
		return -1
	}
	lp, rp := strings.Split(left, "."), strings.Split(right, ".")
	for i := 0; i < 3; i++ {
		var l, r int
		for _, digit := range lp[i] {
			l = l*10 + int(digit-'0')
		}
		for _, digit := range rp[i] {
			r = r*10 + int(digit-'0')
		}
		if l < r {
			return -1
		}
		if l > r {
			return 1
		}
	}
	return 0
}

func releaseDeclared(root, id string) error {
	sess, err := runtimeSession(root)
	if err != nil {
		return err
	}
	if err := sess.Release(id); err != nil {
		forgetRuntimeSession(sess)
		return err
	}
	markRuntimeHeld(sess, id, false)
	return nil
}

func applyRuntimeChange(root string, state registryState, affected []string, enabled bool) error {
	for _, id := range affected {
		item, ok := state.Mods[id]
		if !ok {
			continue
		}
		decl, err := loadRuntimeDeclaration(root, item)
		if err != nil {
			return err
		}
		if decl == nil {
			continue
		}
		if enabled {
			if err := subscribeDeclared(root, id, decl); err != nil {
				if decl.Optional && errors.Is(err, errRuntimeDown) {
					continue
				}
				return err
			}
			continue
		}
		if err := releaseDeclared(root, id); err != nil && !errors.Is(err, errRuntimeDown) {
			return err
		}
	}
	return nil
}

func reconcileRuntimeCaps(root string) error {
	state, err := loadRegistry(filepath.Join(root, "registry", "state.json"))
	if err != nil {
		return err
	}
	var first error
	for id, item := range state.Mods {
		if !item.Enabled {
			continue
		}
		decl, err := loadRuntimeDeclaration(root, item)
		if err != nil {
			return err
		}
		if decl == nil {
			continue
		}
		if err := subscribeDeclared(root, id, decl); err != nil && !(decl.Optional && errors.Is(err, errRuntimeDown)) && first == nil {
			first = err
		}
	}
	return first
}
