package peer

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net"
	"time"
)

// NewSessionIdentity creates an ephemeral mutual-TLS identity. The fingerprint
// must be exchanged through a separately authenticated pairing channel.
func NewSessionIdentity() (tls.Certificate, string, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return tls.Certificate{}, "", err
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: "Prime Link session"},
		NotBefore: now.Add(-time.Minute), NotAfter: now.Add(24 * time.Hour),
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	certificate := tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: parsed}
	digest := sha256.Sum256(der)
	return certificate, hex.EncodeToString(digest[:]), nil
}

func pinVerifier(fingerprint string) (func([][]byte, [][]*x509.Certificate) error, error) {
	expected, err := hex.DecodeString(fingerprint)
	if err != nil || len(expected) != sha256.Size || hex.EncodeToString(expected) != fingerprint {
		return nil, errors.New("invalid peer fingerprint")
	}
	return func(raw [][]byte, _ [][]*x509.Certificate) error {
		if len(raw) != 1 {
			return errors.New("unexpected peer certificate chain")
		}
		actual := sha256.Sum256(raw[0])
		if subtle.ConstantTimeCompare(actual[:], expected) != 1 {
			return errors.New("peer certificate mismatch")
		}
		return nil
	}, nil
}

// ListenDirect accepts reachable IPv4 or IPv6 TCP connections, authenticated
// by an exact pin of the other device's ephemeral certificate.
func ListenDirect(address string, own tls.Certificate, clientFingerprint string) (net.Listener, error) {
	verify, err := pinVerifier(clientFingerprint)
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return nil, err
	}
	return tls.NewListener(listener, &tls.Config{
		MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{own},
		ClientAuth: tls.RequireAnyClientCert, VerifyPeerCertificate: verify,
	}), nil
}

// DialDirect connects to a reachable IPv4 or IPv6 address. Exact certificate
// pinning replaces name/CA validation for these ephemeral session certificates.
func DialDirect(ctx context.Context, address string, own tls.Certificate, serverFingerprint string) (*tls.Conn, error) {
	verify, err := pinVerifier(serverFingerprint)
	if err != nil {
		return nil, err
	}
	dialer := &tls.Dialer{Config: &tls.Config{
		MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{own},
		InsecureSkipVerify:    true, // Exact SHA-256 certificate pin checked below.
		VerifyPeerCertificate: verify,
	}}
	connection, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	return connection.(*tls.Conn), nil
}

// SendStatus writes exactly one length-prefixed deck snapshot.
func SendStatus(w io.Writer, status DeckStatus) error {
	if err := status.Validate(); err != nil {
		return err
	}
	data, err := json.Marshal(status)
	if err != nil {
		return err
	}
	if len(data) > MaxMessageBytes {
		return errors.New("deck status exceeds frame limit")
	}
	var frame [2]byte
	binary.BigEndian.PutUint16(frame[:], uint16(len(data)))
	if err := writeAll(w, frame[:]); err != nil {
		return err
	}
	return writeAll(w, data)
}

// ReceiveStatus decodes one bounded frame and rejects stale session sequence.
func ReceiveStatus(r io.Reader, gate *SequenceGate) (DeckStatus, error) {
	if gate == nil {
		return DeckStatus{}, errors.New("sequence gate required")
	}
	status, err := readStatusFrame(r)
	if err != nil {
		return DeckStatus{}, err
	}
	if !gate.Accept(status) {
		return DeckStatus{}, errors.New("stale deck status sequence or epoch")
	}
	return status, nil
}

func readStatusFrame(r io.Reader) (DeckStatus, error) {
	var prefix [2]byte
	if _, err := io.ReadFull(r, prefix[:]); err != nil {
		return DeckStatus{}, err
	}
	size := int(binary.BigEndian.Uint16(prefix[:]))
	if size == 0 || size > MaxMessageBytes {
		return DeckStatus{}, errors.New("invalid deck status frame size")
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(r, data); err != nil {
		return DeckStatus{}, err
	}
	status, err := DecodeDeckStatus(data)
	if err != nil {
		return DeckStatus{}, err
	}
	return status, nil
}

func writeAll(w io.Writer, data []byte) error {
	for len(data) != 0 {
		n, err := w.Write(data)
		if err != nil {
			return err
		}
		if n <= 0 {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}
