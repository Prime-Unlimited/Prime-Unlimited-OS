package audio

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"sync"
	"testing"
	"time"
)

type testSource struct {
	mu    sync.Mutex
	frame *AudioFrame
}

type recordingRemoteSink struct {
	mu        sync.Mutex
	frames    int
	activated bool
	closed    bool
}

func (s *recordingRemoteSink) WriteRemote(frame AudioFrame) error {
	if frame.Kind != AudioKindRemote {
		return errors.New("non-remote frame")
	}
	s.mu.Lock()
	s.frames++
	s.mu.Unlock()
	return nil
}
func (s *recordingRemoteSink) Activate() error {
	s.mu.Lock()
	s.activated = true
	s.mu.Unlock()
	return nil
}
func (s *recordingRemoteSink) Close() error {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	return nil
}

func (s *testSource) Next(maxFrames uint32) (*AudioFrame, uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.frame
	s.frame = nil
	return f, 0, nil
}

func constantFrame(kind uint8, value int32) *AudioFrame {
	pcm := make([]byte, 256*StereoFrameBytes)
	for i := 0; i < len(pcm); i += 4 {
		binary.LittleEndian.PutUint32(pcm[i:], uint32(value))
	}
	return &AudioFrame{Kind: kind, Sequence: 1, PCM: pcm}
}

func TestContinuousCommonMix(t *testing.T) {
	host, guest := net.Pipe()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	hostMix, guestMix := new(LatestMix), new(LatestMix)
	hostRemote, guestRemote := new(LatestMix), new(LatestMix)
	hostSink, guestSink := new(recordingRemoteSink), new(recordingRemoteSink)
	hostDone := make(chan error, 1)
	guestDone := make(chan error, 1)
	go func() {
		hostDone <- RunHostAudioWithSink(ctx, host, &testSource{frame: constantFrame(AudioKindLocal, 1000)}, hostMix, hostRemote, hostSink)
	}()
	go func() {
		guestDone <- RunGuestAudioWithSink(ctx, guest, &testSource{frame: constantFrame(AudioKindLocal, 3000)}, guestMix, guestRemote, guestSink)
	}()
	for {
		frame, _, ready := guestMix.Load()
		if ready {
			if frame.Kind != AudioKindCommon || binary.LittleEndian.Uint32(frame.PCM[:4]) != 2000 {
				t.Fatalf("unexpected common mix: %+v", frame)
			}
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("common mix did not arrive")
		case <-time.After(time.Millisecond):
		}
	}
	if _, _, ready := hostMix.Load(); !ready {
		t.Fatal("host did not retain common mix")
	}
	for _, observed := range []struct {
		name    string
		monitor *LatestMix
		want    uint32
	}{
		{"host hears guest", hostRemote, 3000}, {"guest hears host", guestRemote, 1000},
	} {
		frame, _, ready := observed.monitor.Load()
		if !ready || frame.Kind != AudioKindRemote || binary.LittleEndian.Uint32(frame.PCM[:4]) != observed.want {
			t.Fatalf("%s: %+v ready=%t", observed.name, frame, ready)
		}
	}
	cancel()
	<-hostDone
	<-guestDone
	for _, sink := range []*recordingRemoteSink{hostSink, guestSink} {
		sink.mu.Lock()
		if sink.frames != 1 || !sink.activated || !sink.closed {
			t.Fatalf("remote sink lifecycle: frames=%d active=%t closed=%t",
				sink.frames, sink.activated, sink.closed)
		}
		sink.mu.Unlock()
	}
}

func TestLatestMixDropsOldBlocksForSlowSubscriber(t *testing.T) {
	mix := new(LatestMix)
	frames, unsubscribe := mix.Subscribe()
	defer unsubscribe()
	for sequence := uint64(1); sequence <= 3; sequence++ {
		mix.Store(AudioFrame{Kind: AudioKindCommon, Sequence: sequence, PCM: make([]byte, StereoFrameBytes)})
	}
	select {
	case frame := <-frames:
		if frame.Sequence != 3 {
			t.Fatalf("got sequence %d, want newest", frame.Sequence)
		}
	default:
		t.Fatal("subscriber did not receive a frame")
	}
	if _, _, ready := mix.Load(); !ready {
		t.Fatal("latest mix unavailable")
	}
	mix.Reset()
	if _, _, ready := mix.Load(); ready {
		t.Fatal("stale mix survived reset")
	}
}
