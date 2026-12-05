package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
)

func TestChannelPackageIsRestartNone(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	trust, err := json.Marshal(trustKey{Algorithm: "ed25519", KeyID: osKeyID, PublicKey: base64.StdEncoding.EncodeToString(pub)})
	if err != nil {
		t.Fatal(err)
	}
	raw, jcZip, jpZip, err := buildManifest("0.1.1", "Broker", []byte("jc11s-broker"), []byte("jp24-broker"), []byte("jc11s-updater"), []byte("jp24-updater"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("libprime-runtime")) || bytes.Contains(raw, []byte(`"lib/`)) {
		t.Fatal("runtime library must stay out of this package")
	}
	var doc manifest
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Restart != "none" || doc.Version != "0.1.1" || doc.Channel != "stable" || len(doc.Artifacts) != 2 {
		t.Fatalf("%+v", doc)
	}
	if len(doc.EngineVersions) != 2 || doc.EngineVersions[0] != "5.3.0" || doc.EngineVersions[1] != "5.4.0" {
		t.Fatalf("unexpected Engine compatibility: %v", doc.EngineVersions)
	}
	for _, item := range doc.Artifacts {
		if len(item.Files) != 2 || item.Files[0].Path != "bin/prime-runtime-broker" || item.Files[1].Path != "bin/prime-os-updater" || item.Files[1].Mode != "0755" {
			t.Fatalf("%+v", item)
		}
		if !strings.HasPrefix(item.URL, "https://raw.githubusercontent.com/Prime-Unlimited/Prime-Unlimited-OS/os-stable/") {
			t.Fatal(item.URL)
		}
	}
	signature, err := signManifest(raw, priv, trust)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifySigned(raw, signature, trust); err != nil {
		t.Fatal(err)
	}
	broken := append([]byte{}, raw...)
	broken[0] = 'X'
	if err := verifySigned(broken, signature, trust); err == nil {
		t.Fatal("tampered manifest verified")
	}
	other, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	wrong, err := json.Marshal(trustKey{Algorithm: "ed25519", KeyID: osKeyID, PublicKey: base64.StdEncoding.EncodeToString(other)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := signManifest(raw, priv, wrong); err == nil || err.Error() != "public key file does not match" {
		t.Fatal(err)
	}
	if _, err := parsePrivate(hex.EncodeToString(priv)); err != nil {
		t.Fatal(err)
	}
	_ = jcZip
	_ = jpZip
}

func TestSignerOutputDoesNotEchoTheKey(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	text := hex.EncodeToString(priv)
	trust, err := json.Marshal(trustKey{Algorithm: "ed25519", KeyID: osKeyID, PublicKey: base64.StdEncoding.EncodeToString(pub)})
	if err != nil {
		t.Fatal(err)
	}
	signature, err := signManifest([]byte(`{"schemaVersion":1}`), priv, trust)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(signature, []byte(text)) || bytes.Contains(bytes.ToLower(signature), []byte(text)) {
		t.Fatal("signature file contains the private key")
	}
}

func TestManifestRejectsUnversionedOrEmptyRelease(t *testing.T) {
	for _, test := range []struct{ version, notes string }{
		{"", "notes"}, {"0.1", "notes"}, {"0.1.x", "notes"}, {"0.1.2", ""},
	} {
		if _, _, _, err := buildManifest(test.version, test.notes, []byte("jc11s"), []byte("jp24"), []byte("ju"), []byte("pu")); err == nil {
			t.Fatalf("accepted version %q notes %q", test.version, test.notes)
		}
	}
}
