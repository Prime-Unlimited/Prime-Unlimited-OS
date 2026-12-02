# Prime Link audio transport prototype

`src/peer/audio/frame.go` defines a bounded frame for interleaved stereo
S32_LE at 44.1 kHz. A local feed (`kind=1`) travels toward the host; the
host's common mix (`kind=2`) travels back. Each frame has a magic/version,
kind, sequence, sample position, frame count, and up to 1024 stereo samples.
The receiver checks exact length, reserved bytes, sequence order, and
nondecreasing sample position. The transport caller supplies a mutually
pinned TLS 1.3 connection; a fresh authenticated session uses a fresh gate.

The integration test sends 256 synthetic stereo samples through that TLS
connection, mixes a local and remote block at half gain each on the host,
and verifies the common block received by the guest. The test passed locally
with the race detector and on JP24 as an isolated ARM64 loopback test. It
did not capture or play hardware audio.

`src/peer/audio/source.go` can now convert newly written frames from the
read-only output ring into these local transport frames. The Modloader source
provides a scoped Unix descriptor broker for that ring. This source is not
yet running inside `prime-linkd`, and the broker/tap combination has not been
deployed on JP24.

Raw stereo S32_LE needs about 2.82 Mbit/s per direction before framing and
TLS overhead. This is a validation format, not the intended Internet codec.
Opus encoding, jitter buffering, clock-drift handling, network fallback,
deployment of the ring descriptor handoff, and an audio output route still need to be
integrated before a usable remote DJ session or shared broadcast exists.
