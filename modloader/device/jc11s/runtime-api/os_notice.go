package main

import (
	"os"
	"path/filepath"
	"strings"
)

type osNotice struct {
	Installed string `json:"installed"`
	Available string `json:"available"`
	Channel   string `json:"channel"`
	Restart   string `json:"restart"`
	Snoozed   bool   `json:"snoozed"`
}

func systemNoticeOverlay(root string) (overlayRecord, bool) {
	var empty overlayRecord
	noticePath := filepath.Join(root, "os", "notice.json")
	info, err := os.Lstat(noticePath)
	if err != nil || validateOwnedRegularFile(info, 0o600) != nil {
		return empty, false
	}
	data, err := readOwnedFile(noticePath, 4096, "os notice")
	var notice osNotice
	if err != nil || decodeStrictJSON(data, &notice) != nil || !osNoticeSemver(notice.Installed) || !osNoticeSemver(notice.Available) {
		return empty, false
	}
	if (notice.Channel != "stable" && notice.Channel != "development") || (notice.Restart != "none" && notice.Restart != "engine") || notice.Snoozed {
		return empty, false
	}
	qmlPath := filepath.Join(root, "os", "ui", "UpdateNotice.qml")
	qmlInfo, err := os.Lstat(qmlPath)
	if err != nil || validateOwnedRegularFile(qmlInfo, 0o600) != nil {
		return empty, false
	}
	return overlayRecord{ID: "prime-os-notice", Version: notice.Available, Source: "file://" + qmlPath, System: true}, true
}

func osNoticeSemver(value string) bool {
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
