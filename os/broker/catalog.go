package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
)

var catalogV2SHA = map[string]string{
	"modloader/catalog/jc11s.json": "ef85add0ec39c1b7846aac7d28797152ba46ee633e4f6a522852139248ed4b10",
	"modloader/catalog/jp24.json":  "3ebbfcbd77fa2070748db9cdcf9b36433c2aa5551608b0b85566c716f2f2b0ad",
}

type catalogV3 struct {
	SchemaVersion int            `json:"schemaVersion"`
	Model         string         `json:"model"`
	Runtime       *runtimeBlock  `json:"runtime"`
	Mods          []catalogModV3 `json:"mods"`
}

type catalogModV3 struct {
	ID      string        `json:"id"`
	Runtime *runtimeBlock `json:"runtime,omitempty"`
}

type runtimeBlock struct {
	ABI          string           `json:"abi"`
	Min          string           `json:"min"`
	Restart      string           `json:"restart"`
	Capabilities []capabilityNeed `json:"capabilities"`
}

type capabilityNeed struct {
	ID   string `json:"id"`
	Mode string `json:"mode"`
}

func validateCatalogV3(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var doc catalogV3
	if err := dec.Decode(&doc); err != nil {
		return err
	}
	var extra struct{}
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("trailing JSON")
	}
	if doc.SchemaVersion != 3 || (doc.Model != "JC11S" && doc.Model != "JP24") || doc.Mods == nil {
		return errors.New("catalog rejected")
	}
	if doc.Runtime != nil {
		if err := validateRuntimeBlock(doc.Runtime); err != nil {
			return err
		}
	}
	for _, mod := range doc.Mods {
		if mod.ID == "" {
			return errors.New("catalog rejected")
		}
		if mod.Runtime != nil {
			if err := validateRuntimeBlock(mod.Runtime); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateRuntimeBlock(block *runtimeBlock) error {
	if block.ABI != "1" || !semver3(block.Min) || (block.Restart != "none" && block.Restart != "engine") {
		return errors.New("runtime abi mismatch")
	}
	if len(block.Capabilities) == 0 || len(block.Capabilities) > 16 {
		return errors.New("capability unknown")
	}
	seen := map[string]bool{}
	for _, item := range block.Capabilities {
		info, ok := capabilityByID[item.ID]
		if !ok || seen[item.ID] {
			return errors.New("capability unknown")
		}
		if item.Mode != "shared" && item.Mode != "exclusive" {
			return errors.New("capability unknown")
		}
		if info.Sharing == "exclusive" && item.Mode == "shared" {
			return errors.New("capability conflict")
		}
		if !info.Implemented {
			return errors.New("capability not implemented")
		}
		seen[item.ID] = true
	}
	return nil
}

func semver3(value string) bool {
	parts := bytes.Split([]byte(value), []byte("."))
	if len(parts) != 3 {
		return false
	}
	for _, part := range parts {
		if len(part) == 0 || len(part) > 6 {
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

func catalogFileSHA(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}
