package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func uiDestinationForbidden(root, path string) bool {
	if filepath.Base(path) == "O" && filepath.Dir(path) == filepath.Dir(root) {
		return false
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return true
	}
	rel = filepath.ToSlash(rel)
	if rel == ".." || strings.HasPrefix(rel, "../") {
		return true
	}
	switch rel {
	case "os", "os-version", "os-version.qml", "ui/patches/Version.qml", "bin/prime-os-updater", "bin/prime-os-updater-start.sh":
		return true
	}
	return strings.HasPrefix(rel, "os/") || strings.HasPrefix(rel, "bin/prime-os-updater")
}

var uiAuthorizationMarker = []byte("__PRIME_UNLIMITED_AUTH_TOKEN__")

func writeAtomicPrivateFile(path string, data []byte) error {
	directory := filepath.Dir(path)
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0o022 != 0 {
		return errors.New("unsafe UI directory")
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uint32(os.Geteuid()) {
		return errors.New("UI directory has wrong owner")
	}
	temporary, err := os.CreateTemp(directory, ".authorized-ui-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err = temporary.Chmod(0o600); err == nil {
		_, err = temporary.Write(data)
	}
	if err == nil {
		err = temporary.Sync()
	}
	if closeErr := temporary.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(temporaryPath, path); err != nil {
		return err
	}
	return syncDirectory(directory)
}

func provisionAuthorizedUI(root, token string) error {
	for _, name := range []string{"ModLoader", "OverlayHost"} {
		templatePath := filepath.Join(root, "ui", name+".template.qml")
		template, err := readOwnedFile(templatePath, 1024*1024, name+" UI template")
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if bytes.Count(template, uiAuthorizationMarker) != 1 {
			return errors.New(name + " UI template has invalid authorization marker")
		}
		authorized := bytes.Replace(template, uiAuthorizationMarker, []byte(token), 1)
		runtimeName := name + ".qml"
		runtimePath := filepath.Join(root, "ui", runtimeName)
		if name == "OverlayHost" {
			runtimePath = filepath.Join(filepath.Dir(root), "O")
		}
		if uiDestinationForbidden(root, runtimePath) {
			return errors.New(name + " UI destination is os-owned")
		}
		if err := writeAtomicPrivateFile(runtimePath, authorized); err != nil {
			return err
		}
	}
	return nil
}
