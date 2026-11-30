# Prime Link audio path: verified constraints and next implementation gate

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

The next safe audio prototype is a passive playback tap after the real
`snd_pcm_writei` call. It must check the JP24 PCM format and frame count,
copy only successful output frames into a bounded nonblocking ring, and leave
the original write result untouched. Nothing in the audio callback may wait
for a network peer, encoder, lock, or disk. A separate service can read the
ring, identify which of the eight output channels carry the master signal,
encode a stereo stream, and send it on a dedicated encrypted media transport.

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
