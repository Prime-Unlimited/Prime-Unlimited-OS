package peer

import (
	"context"
	"encoding/binary"
	"testing"
	"time"

	"prime-unlimited/prime-link/peer/audio"
)

func TestPinnedTLSSyntheticCommonAudioMix(t *testing.T) {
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
	hostDone := make(chan error, 1)
	go func() {
		connection, acceptErr := listener.Accept()
		if acceptErr != nil {
			hostDone <- acceptErr
			return
		}
		defer connection.Close()
		_ = connection.SetDeadline(time.Now().Add(3 * time.Second))
		var gate audio.AudioGate
		remote, readErr := audio.ReadAudioFrame(connection, &gate)
		if readErr != nil {
			hostDone <- readErr
			return
		}
		local := make([]byte, len(remote.PCM))
		for i := 0; i < len(local); i += 4 {
			binary.LittleEndian.PutUint32(local[i:], 1000)
		}
		mixed, mixErr := audio.MixStereoS32(local, remote.PCM, 16384, 16384)
		if mixErr != nil {
			hostDone <- mixErr
			return
		}
		hostDone <- audio.SendAudioFrame(connection, audio.AudioFrame{Kind: audio.AudioKindCommon, Sequence: 1, SampleStart: remote.SampleStart, PCM: mixed})
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	guest, err := DialDirect(ctx, listener.Addr().String(), guestIdentity, hostPin)
	if err != nil {
		t.Fatal(err)
	}
	defer guest.Close()
	_ = guest.SetDeadline(time.Now().Add(3 * time.Second))
	pcm := make([]byte, 256*audio.StereoFrameBytes)
	for i := 0; i < len(pcm); i += 4 {
		binary.LittleEndian.PutUint32(pcm[i:], 3000)
	}
	if err := audio.SendAudioFrame(guest, audio.AudioFrame{Kind: audio.AudioKindLocal, Sequence: 1, SampleStart: 0, PCM: pcm}); err != nil {
		t.Fatal(err)
	}
	var gate audio.AudioGate
	common, err := audio.ReadAudioFrame(guest, &gate)
	if err != nil {
		t.Fatal(err)
	}
	if common.Kind != audio.AudioKindCommon || len(common.PCM) != len(pcm) || binary.LittleEndian.Uint32(common.PCM[:4]) != 2000 {
		t.Fatalf("wrong common mix: %+v", common)
	}
	if err := <-hostDone; err != nil {
		t.Fatal(err)
	}
}
