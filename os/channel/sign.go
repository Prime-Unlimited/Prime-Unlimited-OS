package main

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

const (
	osKeyID     = "prime-unlimited-os-1"
	productName = "prime-unlimited-os"
	channelURL  = "https://raw.githubusercontent.com/Prime-Unlimited/Prime-Unlimited-OS/os-stable/os/update/"
)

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

type signatureFile struct {
	Algorithm string `json:"algorithm"`
	KeyID     string `json:"keyId"`
	Signature string `json:"signature"`
}

type trustKey struct {
	Algorithm string `json:"algorithm"`
	KeyID     string `json:"keyId"`
	PublicKey string `json:"publicKey"`
}

func buildManifest(version, notes string, jc11s, jp24, jc11sUpdater, jp24Updater []byte) ([]byte, []byte, []byte, error) {
	if !semver3(version) || notes == "" || len(notes) > 16<<10 {
		return nil, nil, nil, errors.New("manifest invalid")
	}
	jcZip, err := zipPayload(jc11s, jc11sUpdater)
	if err != nil {
		return nil, nil, nil, err
	}
	jpZip, err := zipPayload(jp24, jp24Updater)
	if err != nil {
		return nil, nil, nil, err
	}
	doc := manifest{
		SchemaVersion:  1,
		Product:        productName,
		Version:        version,
		Channel:        "stable",
		Notes:          notes,
		EngineVersions: []string{"5.3.0", "5.4.0"},
		Restart:        "none",
		KeyID:          osKeyID,
		Artifacts: []artifact{
			payloadArtifact("JC11S", "armv7l", "gnueabihf", "jc11s.zip", jc11s, jc11sUpdater, jcZip),
			payloadArtifact("JP24", "aarch64", "gnu", "jp24.zip", jp24, jp24Updater, jpZip),
		},
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return nil, nil, nil, err
	}
	return raw, jcZip, jpZip, nil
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

func payloadArtifact(model, arch, abi, name string, broker, updater, payload []byte) artifact {
	brokerSum := sha256.Sum256(broker)
	updaterSum := sha256.Sum256(updater)
	zipSum := sha256.Sum256(payload)
	return artifact{
		Model: model, Architecture: arch, ABI: abi,
		URL: channelURL + name, Size: int64(len(payload)), SHA256: hex.EncodeToString(zipSum[:]),
		Files: []file{
			{Path: "bin/prime-runtime-broker", SHA256: hex.EncodeToString(brokerSum[:]), Mode: "0755"},
			{Path: "bin/prime-os-updater", SHA256: hex.EncodeToString(updaterSum[:]), Mode: "0755"},
		},
	}
}

func zipPayload(broker, updater []byte) ([]byte, error) {
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	for _, item := range []struct {
		name string
		data []byte
	}{
		{"bin/prime-runtime-broker", broker},
		{"bin/prime-os-updater", updater},
	} {
		header := &zip.FileHeader{Name: item.name, Method: zip.Deflate}
		header.SetMode(0o755)
		entry, err := writer.CreateHeader(header)
		if err != nil {
			return nil, err
		}
		if _, err := entry.Write(item.data); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func signManifest(manifest []byte, private ed25519.PrivateKey, trust []byte) ([]byte, error) {
	if err := matchTrust(private, trust); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(signatureFile{
		Algorithm: "ed25519",
		KeyID:     osKeyID,
		Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(private, manifest)),
	})
	if err != nil {
		return nil, err
	}
	return raw, nil
}

func matchTrust(private ed25519.PrivateKey, trustData []byte) error {
	if len(private) != ed25519.PrivateKeySize {
		return errors.New("sign failed")
	}
	var trust trustKey
	dec := json.NewDecoder(bytes.NewReader(trustData))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&trust); err != nil {
		return errors.New("sign failed")
	}
	var extra struct{}
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("sign failed")
	}
	pub, err := base64.StdEncoding.DecodeString(trust.PublicKey)
	if err != nil || trust.Algorithm != "ed25519" || trust.KeyID != osKeyID || len(pub) != ed25519.PublicKeySize {
		return errors.New("sign failed")
	}
	derived, ok := private.Public().(ed25519.PublicKey)
	if !ok || !bytes.Equal(derived, pub) {
		return errors.New("public key file does not match")
	}
	return nil
}

func parsePrivate(text string) (ed25519.PrivateKey, error) {
	raw, err := hex.DecodeString(strings.TrimSpace(text))
	if err != nil || len(raw) != ed25519.PrivateKeySize {
		return nil, errors.New("sign failed")
	}
	return ed25519.PrivateKey(raw), nil
}

func verifySigned(manifest, signature, trust []byte) error {
	var sig signatureFile
	var key trustKey
	if json.Unmarshal(signature, &sig) != nil || json.Unmarshal(trust, &key) != nil {
		return errors.New("signature invalid")
	}
	pub, err := base64.StdEncoding.DecodeString(key.PublicKey)
	sigBytes, sigErr := base64.StdEncoding.DecodeString(sig.Signature)
	if err != nil || sigErr != nil || !ed25519.Verify(pub, manifest, sigBytes) {
		return errors.New("signature invalid")
	}
	return nil
}
