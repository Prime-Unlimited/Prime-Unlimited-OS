package audio

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"
)

// FrameSource supplies newly captured local PCM. A nil frame means that the
// capture ring has not advanced; callers never replay old samples.
type FrameSource interface {
	Next(maxFrames uint32) (*AudioFrame, uint64, error)
}

// RemoteFrameSink feeds a scoped device input only after a frame passed the
// authenticated media connection's AudioGate. Closing mutes the input.
type RemoteFrameSink interface {
	WriteRemote(AudioFrame) error
	Activate() error
	Close() error
}

// LatestMix holds one immutable common block for a future output or stream
// consumer. This does not route audio to the device's master output.
type LatestMix struct {
	mu          sync.Mutex
	frame       AudioFrame
	updated     time.Time
	ready       bool
	subscribers map[chan AudioFrame]struct{}
}

func (m *LatestMix) Store(frame AudioFrame) {
	m.mu.Lock()
	frame.PCM = append([]byte(nil), frame.PCM...)
	m.frame, m.updated, m.ready = frame, time.Now(), true
	for subscriber := range m.subscribers {
		select {
		case subscriber <- frame:
		default:
			select {
			case <-subscriber:
			default:
			}
			select {
			case subscriber <- frame:
			default:
			}
		}
	}
	m.mu.Unlock()
}

// Subscribe delivers the newest common block without retaining a backlog.
// Cancel must be called when the reader disconnects.
func (m *LatestMix) Subscribe() (<-chan AudioFrame, func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ch := make(chan AudioFrame, 1)
	if m.subscribers == nil {
		m.subscribers = make(map[chan AudioFrame]struct{})
	}
	m.subscribers[ch] = struct{}{}
	if m.ready {
		ch <- m.frame
	}
	return ch, func() {
		m.mu.Lock()
		delete(m.subscribers, ch)
		m.mu.Unlock()
	}
}

func (m *LatestMix) Load() (AudioFrame, time.Time, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	frame := m.frame
	frame.PCM = append([]byte(nil), frame.PCM...)
	return frame, m.updated, m.ready
}

func (m *LatestMix) Reset() {
	m.mu.Lock()
	m.frame, m.updated, m.ready = AudioFrame{}, time.Time{}, false
	m.mu.Unlock()
}

// RunHostAudio mixes each authenticated guest block with fresh local frames.
// Missing local samples are silence, preventing a stale block from repeating.
func RunHostAudio(ctx context.Context, conn io.ReadWriteCloser, local FrameSource, mix, remoteMonitor *LatestMix) error {
	return RunHostAudioWithSink(ctx, conn, local, mix, remoteMonitor, nil)
}

func RunHostAudioWithSink(ctx context.Context, conn io.ReadWriteCloser, local FrameSource,
	mix, remoteMonitor *LatestMix, sink RemoteFrameSink) error {
	if conn == nil || local == nil || mix == nil || remoteMonitor == nil {
		return errors.New("audio connection, source, mix and remote monitor required")
	}
	defer conn.Close()
	if sink != nil {
		defer sink.Close()
	}
	stopWatch := make(chan struct{})
	defer close(stopWatch)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-stopWatch:
		}
	}()
	var gate AudioGate
	var sequence uint64
	for {
		remote, err := ReadAudioFrame(conn, &gate)
		if err != nil {
			return err
		}
		if remote.Kind != AudioKindLocal {
			return errors.New("host expected local audio")
		}
		count := uint32(len(remote.PCM) / StereoFrameBytes)
		localFrame, _, err := local.Next(count)
		if err != nil && !errors.Is(err, ErrBusy) {
			return err
		}
		localPCM := make([]byte, len(remote.PCM))
		if localFrame != nil {
			copy(localPCM, localFrame.PCM)
		}
		remoteFrame := AudioFrame{Kind: AudioKindRemote, Sequence: remote.Sequence,
			SampleStart: remote.SampleStart, PCM: remote.PCM}
		if sink != nil {
			if err := sink.WriteRemote(remoteFrame); err != nil {
				return err
			}
			if err := sink.Activate(); err != nil {
				return err
			}
		}
		remoteMonitor.Store(remoteFrame)
		pcm, err := MixStereoS32(localPCM, remote.PCM, 16384, 16384)
		if err != nil {
			return err
		}
		sequence++
		if err := SendAudioFrame(conn, AudioFrame{Kind: AudioKindRemote, Sequence: sequence, SampleStart: remote.SampleStart, PCM: localPCM}); err != nil {
			return err
		}
		common := AudioFrame{Kind: AudioKindCommon, Sequence: sequence, SampleStart: remote.SampleStart, PCM: pcm}
		mix.Store(common)
		if err := SendAudioFrame(conn, common); err != nil {
			return err
		}
	}
}

// RunGuestAudio sends fresh captured blocks and receives the common mix. A
// bounded polling interval keeps idle capture from spinning or sending silence.
func RunGuestAudio(ctx context.Context, conn io.ReadWriteCloser, local FrameSource, mix, remoteMonitor *LatestMix) error {
	return RunGuestAudioWithSink(ctx, conn, local, mix, remoteMonitor, nil)
}

func RunGuestAudioWithSink(ctx context.Context, conn io.ReadWriteCloser, local FrameSource,
	mix, remoteMonitor *LatestMix, sink RemoteFrameSink) error {
	if conn == nil || local == nil || mix == nil || remoteMonitor == nil {
		return errors.New("audio connection, source, mix and remote monitor required")
	}
	defer conn.Close()
	if sink != nil {
		defer sink.Close()
	}
	stopWatch := make(chan struct{})
	defer close(stopWatch)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-stopWatch:
		}
	}()
	var gate AudioGate
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
		frame, _, err := local.Next(MaxAudioFrames)
		if errors.Is(err, ErrBusy) {
			continue
		}
		if err != nil {
			return err
		}
		if frame == nil {
			continue
		}
		if err := SendAudioFrame(conn, *frame); err != nil {
			return err
		}
		remote, err := ReadAudioFrame(conn, &gate)
		if err != nil {
			return err
		}
		if remote.Kind != AudioKindRemote || len(remote.PCM) != len(frame.PCM) {
			return errors.New("guest expected remote audio")
		}
		if sink != nil {
			if err := sink.WriteRemote(remote); err != nil {
				return err
			}
			if err := sink.Activate(); err != nil {
				return err
			}
		}
		remoteMonitor.Store(remote)
		common, err := ReadAudioFrame(conn, &gate)
		if err != nil {
			return err
		}
		if common.Kind != AudioKindCommon {
			return errors.New("guest expected common audio")
		}
		mix.Store(common)
	}
}
