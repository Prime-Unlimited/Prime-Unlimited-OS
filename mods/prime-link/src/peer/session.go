package peer

import (
	"context"
	"crypto/tls"
	"errors"
	"sync"
	"time"
)

// DirectSession exchanges deck snapshots over one already paired TLS peer
// connection. Pairing and address discovery are deliberately outside it.
type DirectSession struct {
	mu            sync.Mutex
	running       bool
	remote        DeckStatus
	remoteReady   bool
	remoteUpdated time.Time
}

func (s *DirectSession) LatestRemote() (DeckStatus, time.Time, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneStatus(s.remote), s.remoteUpdated, s.remoteReady
}

func (s *DirectSession) Run(ctx context.Context, conn *tls.Conn, localUpdates <-chan DeckStatus) error {
	if conn == nil || localUpdates == nil {
		return errors.New("peer connection and local updates required")
	}
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return errors.New("peer session already running")
	}
	s.running, s.remoteReady = true, false
	s.mu.Unlock()
	defer func() {
		conn.Close()
		s.mu.Lock()
		s.running, s.remoteReady = false, false
		s.mu.Unlock()
	}()
	if err := conn.HandshakeContext(ctx); err != nil {
		return err
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	writerDone := make(chan error, 1)
	go func() {
		for {
			select {
			case <-runCtx.Done():
				writerDone <- runCtx.Err()
				return
			case status, ok := <-localUpdates:
				if !ok {
					writerDone <- errors.New("local deck updates closed")
					return
				}
				_ = conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
				if err := SendStatus(conn, status); err != nil {
					writerDone <- err
					return
				}
			}
		}
	}()
	go func() {
		select {
		case <-runCtx.Done():
			conn.Close()
		case <-writerDone:
			conn.Close()
		}
	}()
	var gate SequenceGate
	first := true
	for {
		_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
		status, err := readStatusFrame(conn)
		if err != nil {
			return err
		}
		if first {
			gate.Reset(status.SessionEpoch)
			first = false
		}
		if !gate.Accept(status) {
			return errors.New("stale deck status from authenticated peer")
		}
		s.mu.Lock()
		s.remote = cloneStatus(status)
		s.remoteUpdated = time.Now()
		s.remoteReady = true
		s.mu.Unlock()
	}
}
