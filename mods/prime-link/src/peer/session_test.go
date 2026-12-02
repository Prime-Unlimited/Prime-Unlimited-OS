package peer

import (
	"context"
	"crypto/tls"
	"net/http"
	"testing"
	"time"
)

func TestDirectSessionExchangesLocalBridgeUpdates(t *testing.T) {
	hostBridge, err := NewLocalBridge(testToken)
	if err != nil {
		t.Fatal(err)
	}
	guestBridge, err := NewLocalBridge(testToken)
	if err != nil {
		t.Fatal(err)
	}
	hostIdentity, hostPin, err := NewSessionIdentity()
	if err != nil {
		t.Fatal(err)
	}
	guestIdentity, guestPin, err := NewSessionIdentity()
	if err != nil {
		t.Fatal(err)
	}
	listener, err := ListenDirect("127.0.0.1:0", hostIdentity, guestPin)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	hostSession, guestSession := new(DirectSession), new(DirectSession)
	hostDone := make(chan error, 1)
	go func() {
		connection, acceptErr := listener.Accept()
		if acceptErr != nil {
			hostDone <- acceptErr
			return
		}
		hostDone <- hostSession.Run(ctx, connection.(*tls.Conn), hostBridge.Updates())
	}()
	guestConnection, err := DialDirect(ctx, listener.Addr().String(), guestIdentity, hostPin)
	if err != nil {
		t.Fatal(err)
	}
	guestDone := make(chan error, 1)
	go func() { guestDone <- guestSession.Run(ctx, guestConnection, guestBridge.Updates()) }()
	if got := postDecks(hostBridge, testToken, "127.0.0.1:1234", `{"decks":[{"deck":1,"title":"Host Track","bpm":128}]}`); got.Code != http.StatusNoContent {
		t.Fatalf("host POST: %d", got.Code)
	}
	if got := postDecks(guestBridge, testToken, "127.0.0.1:1235", `{"decks":[{"deck":2,"title":"Guest Track","bpm":121.8}]}`); got.Code != http.StatusNoContent {
		t.Fatalf("guest POST: %d", got.Code)
	}
	deadline := time.After(3 * time.Second)
	for {
		hostRemote, _, hostReady := hostSession.LatestRemote()
		guestRemote, _, guestReady := guestSession.LatestRemote()
		if hostReady && guestReady {
			if hostRemote.Decks[0].Title != "Guest Track" || hostRemote.Decks[0].BPM == nil || *hostRemote.Decks[0].BPM != 121.8 || guestRemote.Decks[0].Title != "Host Track" || guestRemote.Decks[0].BPM == nil || *guestRemote.Decks[0].BPM != 128 {
				t.Fatalf("wrong exchange: host=%+v guest=%+v", hostRemote, guestRemote)
			}
			break
		}
		select {
		case err := <-hostDone:
			t.Fatalf("host ended early: %v", err)
		case err := <-guestDone:
			t.Fatalf("guest ended early: %v", err)
		case <-deadline:
			t.Fatal("deck exchange timed out")
		case <-time.After(10 * time.Millisecond):
		}
	}
	cancel()
	select {
	case <-hostDone:
	case <-time.After(time.Second):
		t.Fatal("host did not stop")
	}
	select {
	case <-guestDone:
	case <-time.After(time.Second):
		t.Fatal("guest did not stop")
	}
}
