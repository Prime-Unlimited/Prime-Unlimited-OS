# Prime Link deck telemetry spike

`src/ui/DeckTelemetry.qml` is a read-only overlay prototype for the JP24
Engine QML context. It displays active deck title, artist, BPM, raw position
and play state, and sends bounded local snapshots to the managed bridge when
the scoped token is available. It polls the bridge for the other peer's deck
data and displays it separately. It does not control decks or touch audio.

Property names were observed in the JP24 Engine binary and
`/GUI/Decks/ActiveDecks` in the saved `EmbeddedMain.qml`. A reversible JP24
trial confirmed that the overlay renders on-screen. The translator values still
need a live deck check before catalog approval. Missing fields remain empty or null.
Position and play-state values are shown raw until their units and enum values
are verified on the device.

The package scripts follow the Prime Clock overlay layout. JP24 packages now
include a statically linked ARM64 `prime-linkd` local bridge service and require
Go for cross compilation. JC11S packages remain overlay-only and unverified.
Build with
`python3 scripts/package.py --target jp24 --output dist`, then run
`python3 scripts/validate_package.py dist/prime-link-v0.1.0-dev.4-jp24.zip --target jp24`.
No signed catalog record or device installation is included.
The observed JP24 prerequisites and the remaining reversible device-test gate
are recorded in `JP24_HARDWARE_TRIAL.md`.

`src/peer` contains the first transport-independent deck-status decoder and
sequence gate, plus a direct mutual-TLS TCP transport for reachable IPv4/IPv6
addresses. Run `go test ./...` from that directory. Both peers pin each
other's ephemeral certificate fingerprints; a separately authenticated pairing
channel must exchange those pins. `LocalBridge` accepts bounded deck snapshots
only from loopback with a scoped random bearer token, assigns the session epoch
and sequence numbers, and exposes the latest snapshot to the peer transport.
The QML adapter can POST snapshots to the loopback bridge when its optional
`bridgeToken` property contains that scoped token. It is empty by default.
The draft Modloader source now has a `deck-telemetry` service capability and a
trusted host endpoint that supplies only the matching service's scoped token.
These runtime/host changes have not been deployed together on the device.
The daemon now has a direct session API on its token-protected loopback port
8788. `GET /v1/identity` returns its ephemeral certificate fingerprint.
After exchanging and checking both fingerprints out of band, the host can
`POST /v1/host` with `{"address":"0.0.0.0:8789","peerFingerprint":"<guest-pin>"}`;
the other device can `POST /v1/join` with a reachable numeric IPv4 or IPv6
address and the host pin. `GET /v1/remote` returns the latest received deck
snapshot; `GET /v1/session` reports the connection phase and last error;
`POST /v1/stop` ends the session. Each request needs the scoped
`Authorization: Bearer <broker-token>` header. This is a development API,
not a pairing UI; do not expose the broker token on the network. Two local
instances exchange bounded deck snapshots in the integration test. The
updated daemon was exercised temporarily on JP24 with fake deck data, but
has not been deployed as a managed mod. NAT traversal, relay fallback, audio
capture, common audio stream and mixer input remain separate integration work.
`AUDIO_PATH.md` records the observed JP24 playback profile and audio gate.
The passive output-tap prototype and its fake-ALSA hardware test live under
`src/audio` and `scripts/test_output_tap_device.py`. The read-only ring reader
is in `src/peer/audio`; the hardware test verifies C-to-Go frame transfer.
The output tap is not installed by the current package.
`src/peer/audio` also contains an explicit channel selector and saturating
stereo mixer. `cmd/ringmeter` is a lab-only channel meter for a later live
master-output mapping test.
`LIVE_OUTPUT_TRIAL.md` records the reversible JP24 live-test path and the
completed, restored channel measurements. Output channels 1/2 are the leading
local program-signal candidate.

`src/peer/audio/frame.go` now carries bounded stereo PCM over a separately
pinned TLS connection. The synthetic host/guest common-mix test passed on
JP24. `AUDIO_TRANSPORT.md` lists the wire format and the remaining media
integration work.

The draft Modloader adds a scoped Unix descriptor broker for the root-owned
playback ring. A separate capability-scoped broker provides a writable Deck 4
remote-input ring only to the approved `prime-link` service with
`prime-link-audio`; each descriptor request clears the active flag. The daemon
has not used this broker in a live session, and no Engine input hook
is loaded by the managed package. The daemon attaches the remote ring
after a pinned media TLS handshake when its managed credentials provide the
socket; it closes and deactivates the ring when media ends. The sender safety
gate still requires an isolated local source before a live session can start.
The calibrated local-stem `PLS1` ring now has a separate read-only descriptor
broker and Go reader. The broker grants its socket only to the approved
`prime-link-audio` service; credentials still omit the `pre-mix-local` source
label. The reader fails on a faulted ring, Engine-generation change, overrun,
or 250 ms without new samples. A live Engine producer and leakage validation
are still required before enabling the sender.
`src/peer/audio/fd.go` and `source.go` attach to the playback ring and
convert new eight-channel blocks into bounded stereo transport frames. This
runtime change passed isolated JP24 tests but is not deployed with the tap;
When a managed `deck-audio` service receives `audioSocket`, `prime-linkd`
can attach the scoped read-only output ring and run a continuous common-mix
loop. Both `/v1/host` and `/v1/join` must then include a distinct literal-IP
`audioAddress` with its own reachable TCP port alongside `address`. Both TLS
connections use the same ephemeral identities and exact peer certificate pins.
`GET /v1/audio/status` reports whether a recent common block exists, its
sequence and frame count. `GET /v1/audio/stream` exposes PCM to a local process with the same scoped
Bearer token. The response is a continuous series of bounded `PLA1` common
frames (`application/vnd.prime-link.audio-frames`, stereo S32_LE, 44.1 kHz).
Each subscriber retains only the newest frame; slow readers lose old blocks
without holding up the peer connection. This is a local PCM source for a future
audio output or streaming application, not an Internet-facing listener.
`GET /v1/audio/wav` exposes the same live common mix as stereo 16-bit PCM WAV
at 44.1 kHz to an authenticated local consumer. Its RIFF length is a
streaming placeholder; clients stop reading when the connection closes. Both
HTTP streams require the scoped Bearer token and are available only on the
daemon's loopback listener.
The paired media connection now also carries each DJ's **separate remote
program signal**. On both devices it is available through
`/v1/audio/remote/status`, `/v1/audio/remote/stream`, and
`/v1/audio/remote/wav` under the same loopback token. These endpoints are
distinct from the common mix; the separate signal is what a future Deck 3/4
input must consume for independent fader and headphone cue control.
On JP24, a supervised tone test confirmed that capture channels 5/6 feed
Deck 4 Line In and its headphone Cue/PFL. Live network PCM insertion remains
disabled until a clean local send source can be tapped before the mixer:
post-mix playback channels 1/2 would otherwise resend the remote signal.
An approved JP24 tone test now showed Deck 4 Line In at playback channel 1
while all ten observed TrackDeck render buffers stayed silent. This validates
the proposed isolation boundary for that setup, but no per-deck PCM sender is
connected yet, and the sender safety gate remains active.
The later MixerChannel comparison found the Deck 4 Line In tone in one of four
channel outputs. A local send mix built from all four would resend remote
audio. Stable channel identity and a verified Deck 4 exclusion are still
needed before live network audio can be enabled.
See `SOURCE_ISOLATION.md`.
The source currently selects JP24 channels 1/2, which hardware measurement identified as
the strongest program-signal candidate. It does not yet feed the mix to the
device's output or a streaming application, and has no jitter buffer or NAT
traversal. The existing `deck-telemetry` package has no audio capability.
