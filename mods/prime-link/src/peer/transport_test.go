package peer

import (
	"context"
	"crypto/tls"
	"net"
	"testing"
	"time"
)

func TestMutualTLSAndDeckFrame(t *testing.T) {
	testMutualTLSAndDeckFrame(t, "127.0.0.1:0")
}

func testMutualTLSAndDeckFrame(t *testing.T, address string) {
	hostIdentity, hostPin, err := NewSessionIdentity()
	if err != nil {
		t.Fatal(err)
	}
	guestIdentity, guestPin, err := NewSessionIdentity()
	if err != nil {
		t.Fatal(err)
	}
	listener, err := ListenDirect(address, hostIdentity, guestPin)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	finished := make(chan error, 1)
	go func() {
		connection, acceptErr := listener.Accept()
		if acceptErr != nil {
			finished <- acceptErr
			return
		}
		defer connection.Close()
		connection.SetDeadline(time.Now().Add(3 * time.Second))
		var gate SequenceGate
		gate.Reset("Abcdefgh12345678")
		status, receiveErr := ReceiveStatus(connection, &gate)
		if receiveErr == nil && (len(status.Decks) != 1 || status.Decks[0].Deck != 1) {
			finished <- errUnexpectedDeck{}
			return
		}
		finished <- receiveErr
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	connection, err := DialDirect(ctx, listener.Addr().String(), guestIdentity, hostPin)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	connection.SetDeadline(time.Now().Add(3 * time.Second))
	status, err := DecodeDeckStatus([]byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	if err := SendStatus(connection, status); err != nil {
		t.Fatal(err)
	}
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
}

type errUnexpectedDeck struct{}

func (errUnexpectedDeck) Error() string { return "unexpected received deck" }

func TestWrongServerPinRejected(t *testing.T) {
	host, _, err := NewSessionIdentity()
	if err != nil {
		t.Fatal(err)
	}
	guest, guestPin, err := NewSessionIdentity()
	if err != nil {
		t.Fatal(err)
	}
	_, wrongPin, err := NewSessionIdentity()
	if err != nil {
		t.Fatal(err)
	}
	listener, err := ListenDirect("127.0.0.1:0", host, guestPin)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	finished := make(chan struct{})
	go func() {
		connection, acceptErr := listener.Accept()
		if acceptErr == nil {
			defer connection.Close()
			connection.(*tls.Conn).SetDeadline(time.Now().Add(3 * time.Second))
			_ = connection.(*tls.Conn).Handshake()
		}
		close(finished)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if connection, err := DialDirect(ctx, listener.Addr().String(), guest, wrongPin); err == nil {
		connection.Close()
		t.Fatal("accepted wrong server certificate pin")
	}
	<-finished
}

func TestIPv6DirectWhenAvailable(t *testing.T) {
	listener, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Skipf("IPv6 loopback unavailable: %v", err)
	}
	listener.Close()
	testMutualTLSAndDeckFrame(t, "[::1]:0")
	if _, err := pinVerifier("invalid"); err == nil {
		t.Fatal("accepted invalid pin")
	}
}
