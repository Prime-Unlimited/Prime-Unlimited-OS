# Prime Link audio path: verified constraints and next implementation gate

## Remote output mix prototype (2026-11-30)

`src/audio/output_mix.c` now provides a bounded, allocation-free S32 mixer
for a copied eight-channel playback block. It adds stereo remote samples only
to an explicit output pair, clamps overflow, and leaves the Engine-owned input
buffer intact. Local AddressSanitizer/UndefinedBehaviorSanitizer checks and an
isolated JP24 ARM64 run with synthetic samples passed. The test binary was
removed from `/tmp` after the run. This function is not yet called from the
ALSA hook and no remote samples have been fed to a physical output.

The next step needs a bounded service-to-hook sample queue and a fail-closed
enable switch. Capture must continue to copy only the original local block
after playback, so the remote contribution cannot loop back to the peer.

The later JP24 Line-In probe assigned six-channel capture pair 3/4 to Deck 3
and pair 5/6 to Deck 4; the owner heard pair 5/6 through Deck 4 Cue/PFL.
See `REMOTE_DECK_ROUTE.md`. This confirms the input/Cue route, but the
outgoing playback tap observes a post-mix signal. Injected remote audio may
appear in that outgoing tap even if the tap itself copies an unchanged Engine
buffer. Source isolation is required before enabling bidirectional playback.

Read-only inspection of the running Prime 4 G2 (JP24, 2026-11-30) found one
JP24 ALSA card with an active playback PCM configured as interleaved S32_LE,
8 channels, 44,100 frames/s, period 256, buffer 512. Its active capture PCM
is S32_LE, 6 channels, 44,100 frames/s. The Engine process currently preloads
`libprime-ui-hook.so` only. Neither the Prime Unlimited PCM runtime nor a
Prime Link audio hook is active on JP24.

The source of `os/runtime/runtime.c` copies frames after `snd_pcm_readi` into
a capture ring and forwards `snd_pcm_writei` unchanged. That ring observes the
physical capture path on the documented profile. It does not provide the
playback signal needed for a shared DJ stream. The runtime's format guard is
currently tied to the JC11S profile, so its capture implementation cannot be
assumed to work on JP24.

`src/audio/output_tap.c` is now an isolated passive playback prototype. It
checks the JP24 PCM format when ALSA parameters are configured. After the
real `snd_pcm_writei`, it copies only successfully written frames into a
bounded shared-memory ring and returns the original write result. The copy
path uses no network, encoder, lock, or disk call; a concurrent write is
dropped rather than waiting. It requires an explicit shared-memory name and
loads only in Engine, apart from its opt-in fake-ALSA test mode. The ring is
root-only. A managed service with `DynamicUser=yes` therefore cannot yet
attach to it; the runtime needs a controlled descriptor handoff or equivalent
capability before a stream reader can be deployed.

`scripts/test_output_tap_device.py` cross-compiles the library and fake ALSA,
runs the test on JP24 from `/tmp`, then removes all test files and shared
memory. The test covers pass-through, a partial write, a failed write, a
rejected six-channel format, and an unchanged source buffer. It passed on
2026-11-30. The hook has **not** been inserted into the running Engine or
shipped in the Prime Link package. `src/peer/audio` now contains a read-only
Go ring reader that accepts a broker-supplied descriptor, copies bounded
frame blocks, reports overwritten frames, and rejects an unstable write.
The C writer exposes a generation guard so a reader cannot accept a frame
block copied during a concurrent wrap. The device test cross-compiles the Go
reader and verifies its ABI against the C tap's fake-ALSA output on JP24.
The draft Modloader now has a trusted descriptor handoff; after deployment it
must identify which of the eight output channels carry the master signal and send
stereo PCM on the dedicated encrypted media transport. Encoding for TikTok or
YouTube belongs to the external streaming application, if one is used.

`src/peer/audio/pcm.go` can select any two of the eight raw S32_LE playback
channels without assuming the master pair. It also mixes equal-sized stereo
blocks using bounded Q15 gains and saturates on overflow. The lab-only
`cmd/ringmeter` reports RMS and peak for all eight channels, plus ring
overruns. The fake-ALSA JP24 run verified its output and the channel/mixer
tests. The Go source is connected to the direct TLS media session, but this
combination has not yet been deployed for live Engine audio or playback.

Before claiming a common stream, a reversible device test must establish the
eight-channel map and verify that the tapped pair follows the actual master
output and crossfader. The receiver also needs a proven route into an Engine
input or a separate hardware output. No such injection route is verified yet.
Network audio must remain independent from the deck-status channel; buffering
and loss handling need a separate test with two devices.

The direct TLS deck-data link has now been exercised between JP24 and a local
test process over IPv4 using temporary binaries, test credentials, and fake
deck snapshots. Both ends received the expected title and BPM. The test did
not access Engine audio, and the temporary JP24 files and process were removed.

A supervised JP24 playback trial then found a strong signal on output channels
1/2 when a track was audible through an open channel fader. The other stereo
pairs were much quieter or silent. Channels 1/2 are the current local
program-signal candidate; see `JP24_HARDWARE_TRIAL.md` for levels and the
remaining listening check. The original Engine launcher was restored after
each trial.

The draft Modloader now has a local Unix descriptor broker for the output
ring. It opens the root-owned 0600 ring only for an enabled, catalog-approved,
non-quarantined `deck-audio` service whose scoped token matches. It sends
one read-only descriptor with `SCM_RIGHTS`; a dynamic service does not get
filesystem permission to the ring. The Prime Link Go client maps that
descriptor and `Source` turns newly written eight-channel frames into
bounded stereo `AudioFrame` values with explicit channel selection. Broker
authorization, symlink and world-readable-ring rejection, the descriptor
client, and frame conversion passed isolated tests on JP24. The new Modloader
runtime and the playback tap have **not** been installed together. The daemon
feeds the source into a continuous network media session when the approved
audio capability and distinct media address are supplied. Both devices retain
the peer's separate program signal as well as the common mix. The separate
signal is the candidate for a Deck 3/4 mixer input; see
`REMOTE_DECK_ROUTE.md`. Synthetic PCM tests passed on JP24, but no live
physical output route is confirmed.
The existing `deck-telemetry` capability cannot obtain audio; a future
Prime Link audio package must explicitly declare `deck-audio` in its signed
catalog record.
