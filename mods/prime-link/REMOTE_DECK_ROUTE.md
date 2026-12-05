# Remote DJ as a mixer channel

Both DJs must hear the other side **before** sending it to their own master.
Each Prime therefore needs two distinct audio paths:

1. A separate remote program signal routed to a selectable local mixer
   channel, preferably Deck 4 (Deck 3 is an alternative). That channel must
   support headphone cue/PFL, its own fader, EQ, and crossfader assignment.
2. A shared program mix for streaming or recording. This is downstream of
   each DJ's local control and must not be sent back into the remote input.

The current protocol now transfers the separate remote program signal in
both directions and retains it independently of the common mix. A single
remote program signal can occupy one local channel; the remote DJ may have
several tracks playing, so metadata for those tracks remains a QML overlay
within that channel. It would be misleading to label two remote tracks as
two locally mixable decks unless two independent audio stems are transmitted.

Engine's shipped JP24 binary contains `LineInControl`,
`hasSoftwareLineIn`, `/Engine/Mixer/Channel%1/PFL`, and mixer-channel-mode
strings. [Denon documents](https://support.denondj.com/en/support/solutions/articles/69000882239-prime-4-g2-frequently-asked-questions)
that the Prime 4 G2 can route an external source to a channel with fader, EQ,
and crossfader controls. These are **candidates**
for the Deck 4 input path, not proof that arbitrary network PCM can be loaded
as an Engine deck. Read-only ALSA inspection shows one eight-channel playback
PCM and one six-channel capture PCM. A safe test must identify the capture
pair and verify that Deck 4 Line-In uses it, including headphone cue, before
any Engine hook injects remote samples.

`output_mix.c` can add remote samples to a copied playback block, but that
would place them directly on an output pair. It does not provide Deck 4
fader, EQ, or cue control and is not the intended final route for interactive
DJ mixing.

## Prepared JP24 capture-channel test

`src/audio/input_tap.c` is a passive six-channel S32_LE, 44.1 kHz ALSA
capture observer. It copies only successfully read frames after `snd_pcm_readi`
and leaves Engine's input buffer and return value unchanged. The separate
`input_meter` reports six per-channel RMS/peak levels without saving audio.
The fake-ALSA ARM64 test passed on JP24 without touching Engine.

`scripts/live_input_trial.py` has a read-only `check`, then a supervised
one-shot `start`, `measure`, and `stop` sequence. Its launcher hash and hard
link preflight passed. `start` restarts Engine and arms an automatic
180-second restore timer; it must run only while the unit is free. The test
can compare capture channel levels while a known Line-In source or Deck 4
source selection changes.

## First live capture observation (2026-11-30)

The supervised trial ran on JP24 with the owner's approval. Engine wrote about
89,600 capture frames per two-second measurement with zero tap drops. All six
channels stayed near the noise floor (roughly RMS 0.000013–0.000029) before
and after Decks 3/4 were set to Line In. The playing track on channel 1 was
an internal Prime track, not a cable connected to Line In. These measurements
therefore do **not** identify which capture pair feeds Deck 3 or 4.

The test was stopped before the timer fired. The original launcher SHA-256
`f76856afc9b380d75c0fbafffb3e44a94badc52ff6c9ce33be35363ccc11137d`
and hard-link inode `391596` were restored; Engine was `active`, and the
temporary ring and trial directory were removed. The next controlled test
can inject a quiet synthetic tone into one capture pair at a time while the
owner checks Deck 4 headphone cue with its channel fader down. This avoids
requiring an external audio source, but needs a separate reviewed test hook.

## Prepared synthetic Line-In probe (2026-12-01)

`src/audio/input_probe.c` is a test-only, opt-in ALSA read hook. It adds a
bounded approximately 440 Hz triangle tone at about -42 dBFS to one selected
stereo capture pair (1/2, 3/4, or 5/6); pair 0 disables the tone. The hook
checks the exact six-channel 44.1 kHz S32_LE capture profile, skips blocks
larger than 1024 frames, and performs no allocation, file access, or network
operation in the audio callback. `probe_select` changes the selected pair
through a root-only shared control object.

The probe and selector passed isolated Fake-ALSA tests on JP24. The test
confirmed that only the selected pair changes, the amplitude stays bounded,
pair 0 leaves input unchanged, and mismatched PCM formats bypass injection.
`scripts/live_probe_trial.py check` passed the launcher-hash, hard-link, and
service preflight. Its `start` and `stop` use the same one-shot launcher and
automatic 180-second restoration pattern as the passive trial. During a live test Deck 4 must
be on Line In with its fader down and headphone cue monitored at low level.

## First live tone probe (2026-12-01)

With the owner's approval, Engine was restarted once with the temporary
probe hook. Pair 1/2, then 3/4, then 5/6 was selected for a short interval;
pair 0 disabled the tone before restoration. The owner was asked to listen
on Deck 4 Cue/PFL. A listening result had not arrived when the trial ended,
so this test **does not yet establish** a Deck 4 input pair or audible cue.

The original launcher SHA-256
`f76856afc9b380d75c0fbafffb3e44a94badc52ff6c9ce33be35363ccc11137d`
and hard-link inode `391596` were verified after restoration. Engine was
`active`; the test control and trial directory were removed. The restore
timer was stopped by the trial script.

The owner later clarified that they had to walk between the Prime and the
chat while pairs were switched, so the unheard tone is not a reliable
negative result. The test did not capture a synchronized listening report.

## Automated output observation prepared

`cmd/tonemeter` measures 440 Hz energy separately in all eight playback
channels from the passive output ring. A synthetic-channel test verifies its
detector. `scripts/live_route_trial.py` combines the input probe with the
passive output tap, allows remote pair selection and two-second measurements,
and uses the same one-shot launcher and 180-second automatic restore timer.
Its read-only launcher/hard-link/service preflight passed. The trial can record
baseline, then each input pair, without asking the owner to walk between the
device and chat. If none of the output channels changes, this alone would
still not rule out a hardware-only Line-In/Cue path outside Engine's playback
PCM.

## Automated output observation (2026-12-01)

The owner released the JP24 for one automated trial. The hook started with
pair 0 (tone off), then selected capture pairs 1/2, 3/4, and 5/6. The
two-second output measurements had about 87,800–88,100 frames each and zero
lost frames. The 440 Hz amplitude on output channel 1 was:

| Capture pair | Output channel 1, 440 Hz amplitude |
| --- | ---: |
| Off, before | 0.00000060 |
| 1/2 | 0.00000078 |
| 3/4 | 0.01451 |
| 5/6 | 0.01724 |
| Off, after | 0.00000073 |

The same large on/off response appeared on output channel 2, with smaller
copies on 3/4 and 5/6. Thus capture pairs 3/4 and 5/6 reached Engine's
playback path under the then-current mixer settings. Pair 1/2 did not show
a comparable response. This is stronger evidence than the earlier missed
listening interval, but does **not** yet assign the two pairs to Deck 3 versus
Deck 4 or prove headphone cue routing. The local fader/source settings need
to be varied one at a time for that assignment.

After selecting pair 0, the spectral level returned to baseline. The
original launcher SHA-256
`f76856afc9b380d75c0fbafffb3e44a94badc52ff6c9ce33be35363ccc11137d`
and hard-link inode `391596` were verified; Engine was `active`, and both
shared-memory objects and the trial directory were removed.

## Deck 3 down / Deck 4 up comparison (2026-12-01)

The owner set Decks 3/4 to Line In, Deck 3's fader down, and Deck 4's fader
up before another approved automated trial. Baseline 440 Hz amplitude on
output channel 1 was `0.00000061`. Injecting capture pair 3/4 yielded
`0.01451`; injecting 5/6 yielded `0.01724`. These nearly match the earlier
measurements, so changing those faders did not distinguish the two paths at
the passive ALSA playback tap. The tap may be upstream of a hardware fader,
or the hardware controls may affect a different output stage. This is an
inference, not a verified routing map. Neither pair can yet be assigned to
Deck 4 from these data, and Cue/PFL remains unverified.

The tone was disabled and the original launcher SHA-256
`f76856afc9b380d75c0fbafffb3e44a94badc52ff6c9ce33be35363ccc11137d`
and inode `391596` verified. Engine was `active`; both shared-memory objects
and the trial directory were removed. The next check should observe the
physical headphone or master path, or correlate Engine's mixer-channel state
with capture routing, rather than repeating the same pre-output measurement.

A read-only `snd_ctl_elem_list` inventory on JP24 found **zero** ALSA control
elements on both `hw:0` (JP24 codec) and `hw:1` (Denon USB controller). The
fader/Cue state therefore cannot be inferred from standard ALSA mixer
controls on this device. A supervised, sustained Deck 4 headphone-Cue check
or focused inspection of Engine's own mixer state is needed.

## Sustained Deck 4 Cue trial (2026-12-01)

With the owner's approval, Deck 4 was set to Line In with Cue/PFL enabled
and low headphone volume. A 30-second tone was injected into capture pair
3/4 (phase 1), followed by a five-second silent pause, then a 30-second tone
on pair 5/6 (phase 2). The tone was disabled before restoring Engine. The
owner was asked which phase was audible; that listening result had not yet
arrived when this note was written. No Deck 4 pair assignment is claimed.

The original launcher SHA-256
`f76856afc9b380d75c0fbafffb3e44a94badc52ff6c9ce33be35363ccc11137d`
and inode `391596` were verified after restoration. Engine was `active`, and
the probe control and trial directory were removed.

## Owner's synchronized Cue observation (2026-12-01)

The owner reported after the sustained test that **phase 1 (capture channels
3/4) appeared on Deck 3**. Deck 3's fader was down and Cue was off, so it was
not audible in headphones. **Phase 2 (capture channels 5/6) appeared on Deck
4**. Its fader was up and Cue was on, and the tone was audible. This assigns
the JP24 capture pairs to Decks 3 and 4 under Line In mode and confirms a
physical headphone-Cue path for Deck 4. It does not yet test arbitrary
network PCM, actual music quality, buffering, or latency.

The proposed remote DJ input on JP24 is therefore capture channels 5/6 into
Deck 4. The service-to-Engine PCM handoff must be bounded and removable. The
current local outgoing source reads Engine's post-mix playback channels 1/2;
once remote PCM is inserted into Deck 4, those channels may include the
remote contribution. Sending that post-mix signal back as a local stem would
create an echo/feedback loop. The outgoing source must be isolated from the
injected remote signal before enabling bidirectional live audio.

## Bounded remote PCM handoff prototype

`src/audio/remote_input_ring.{h,c}` now provides a separate S32 stereo
44.1 kHz shared-memory format for received peer audio. It has a fixed
16,384-frame capacity, a provisional 1,024-frame prebuffer, a single
nonblocking writer, and a nonblocking reader that returns silence on
underflow, overrun, or an incomplete write. Its inactive state leaves the
future Engine input hook disabled. A synthetic test passed locally and on
JP24 ARM64 without restarting Engine. The ring is not connected to the
peer daemon, a broker, or Engine's six-channel capture input yet; there is
no live remote PCM playback. The prebuffer is a prototype value, not a
validated Internet jitter setting.

`src/audio/remote_input_hook.c` is a separate opt-in preload prototype. It
loads only for the exact JP24 Engine build and an existing root-owned remote
ring. It matches the six-channel 44.1 kHz S32 capture stream, then replaces
only channels 5/6 while the ring's session flag is active. On an active
underflow it writes silence to that pair; when inactive it leaves the
original capture samples untouched. A fake-ALSA integration test passed on
JP24 ARM64 without restarting Engine. The hook has not been loaded into a
live Engine process, and no device broker is connected.

The Go peer now has a `RemoteRingWriter` for an already-scoped writable FD.
It accepts only stereo S32 `AudioKindRemote` frames with continuous sequence
and sample positions, writes the C ring layout, and deactivates permanently
on a gap or close. Optional `RunHostAudioWithSink` and
`RunGuestAudioWithSink` paths deliver frames to this sink only after the
authenticated media connection has accepted them. The writer and session
sink lifecycle passed targeted Go tests, including an ARM64 writer test on
JP24. The controller does not yet request a writable FD or attach the sink;
the existing live sender remains gated and remote injection is still off.
