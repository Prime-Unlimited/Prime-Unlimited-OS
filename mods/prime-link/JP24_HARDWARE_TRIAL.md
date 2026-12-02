# JP24 hardware trial gate

## ARM64 media integration check (2026-11-30)

A temporary cross-compiled `prime-link-peer-arm64.test` was transferred to
`/tmp` on the JP24 and verified by SHA-256
`e8477e17a94e5f68f5f4efbba83761d987eb6463ad5f7ed0310164b24a2abc28`.
The following tests passed on the device using loopback TCP and synthetic PCM:

- `TestPinnedTLSSyntheticCommonAudioMix`
- `TestControllerDeckAndAudioSession`
- `TestAudioStreamRequiresTokenAndEmitsFramedPCM`

The temporary binary was removed. Engine remained `active`, and
`/dev/shm/prime-link-output` was absent. This validates the ARM64 control and
media code path, not live Engine capture, audible output, a remote network,
or the WAV endpoint on device.

A read-only encoder inventory found `libavcodec.so.58`, `libavformat.so.58`,
`libavutil.so.56`, and `libswresample.so.3`, but no `ffmpeg`, `opusenc`,
`gst-launch-1.0`, development headers, or unversioned linker libraries in the
checked system paths. The current live WAV endpoint needs no device codec.

Observed read-only on the owner's Prime 4 G2 (2026-11-23): `/data/O` exists,
the UI hook logged the `EmbeddedMain.qml` overlay injection, and the Modloader
runtime API is active. This verifies the generic host path, not this overlay.
The device has a global IPv6 address; IPv6 is enabled. Public reachability
from another network has not been tested. `ffmpeg`, GStreamer, and an Opus
shared library were not found in the checked executable/library paths.

The JP24 catalog identity is `JP24`, `aarch64`, `gnu`, firmware `5.3.0`.
The package profile now matches that runtime ABI. The separate JC11S package
remains unverified on this hardware.

Before a live overlay trial, prepare an immutable package URL and a signed
test catalog record with the exact package SHA-256 and size. The signed record
must declare `prime-link/start.sh` and `prime-link/ui/DeckTelemetry.qml` and
must use a separate `prime-link-jp24` ID. Preserve all currently installed
catalog entries, including USB Copy; do not replace the active beta runtime or
trust root. Install disabled, inspect, enable briefly, observe the deck values
and Engine/physical controls, disable, and remove the test package. Record
screen evidence and the raw translator types/units before interpreting
position, length or play-state values.

On 2026-11-23, a local trial catalog was prepared by appending Prime Link to
the device's four active mod records. Its detached signature was independently
verified against the device's public trust key. The package was also built and
validated (JP24: 1763 bytes, SHA-256
`a125178120f237bb5eda0b005e84576470eb3d76300b2349602bc24ebf869536`).
These are temporary local artifacts, not published catalog or release assets.
The active Modloader startup script configures online catalog sync, which can
replace a locally staged test catalog during runtime restart. A live trial
therefore needs a controlled catalog-source change or an immutable published
test catalog, with the current catalog/start script restored afterward. The
running device was not changed during this preparation.
`scripts/prepare_trial_catalog.py` makes this append reproducible from a
read-only copy of the active catalog and the exact built ZIP. It refuses to
overwrite an output file and does not sign or install anything.

Until those steps pass, the overlay remains build-verified only. It must not
be described as a working device-to-device link or an audio path.

## Reversible API admission trial — 2026-11-23

With the device free of running USB Copy jobs, the exact JP24 ZIP was copied
into a root-only trial directory and its SHA-256 verified on-device. A separate
transient runtime API on the normal loopback port used the locally signed
catalog and the existing device trust root; the original transient API was
stopped temporarily. The signed metadata preserved all four active catalog
records. The normal authenticated `cache`, `stage`, `inspect`, `install` and
`enable` calls all succeeded. Inspection reported `eligible:true`, `aarch64`,
`gnu`, and the declared QML overlay. Engine remained active. No matching
DeckTelemetry or QML error appeared in the checked Engine journal window.

The trial disabled and uninstalled Prime Link. The original catalog SHA-256
was unchanged, the trial package cache file was removed, and the normal API
and Engine were active after restoration. The first automated restore used
`systemctl start` on the stopped transient API, whose unit definition had
disappeared; this left the API briefly inactive. It was immediately recreated
with `systemd-run` using its original start script and verified healthy.
Future trial cleanup must recreate the transient unit rather than call
`systemctl start` on a vanished unit.

These results verify catalog admission and enable/disable lifecycle on JP24.
They do not confirm that the overlay visibly rendered, that any Planck
translator value was correct, or that deck audio can be accessed.

## Visibility diagnosis — 2026-11-23

A second one-minute enable trial produced no visible Prime Link panel, as
reported by the owner. A third trial checked `GET /api/v1/overlays` immediately
after a successful enable response and found `{"overlays":[]}`. The device's
`GET /api/v1/safety` then showed `"safeMode":true`; the persisted safety state
predated the Prime Link trial. `enabledOverlays` deliberately returns an empty
list in Safe Mode. Thus the no-panel result does not test QML rendering at all.

An interim hypothesis that the generic JP24 overlay Loader was behind Engine's
overlay layer led to one temporary hook build and an Engine restart. Once Safe
Mode was identified, that unneeded hook change was rolled back from a SHA-256
verified backup and Engine was restarted again. The original hook SHA-256,
Engine, independent SSH and normal API were verified; Safe Mode remains on.
The corresponding source edit was also reverted. A real visibility check
requires temporarily disabling Safe Mode with owner authorization, then
restoring it after the test.

## Overlay endpoint and visibility trial — 2026-11-24

The next safety check found Safe Mode already off. A temporary API attempt
under a different systemd unit name caused existing managed services, which
bind to `prime-unlimited-modloader-api.service`, to fail reconciliation with
HTTP 409. Prime Link was disabled and uninstalled through the normal API. The
test-induced service failure counts were cleared through the authenticated
recovery API after the original services were running again; no mod remained
quarantined.

The corrected trial reused the normal transient systemd unit name with the
locally signed test catalog. Cache, stage, inspect, install and enable all
succeeded. `GET /api/v1/overlays` returned the installed Prime Link QML URL
alongside the existing USB Copy overlays. Engine remained active and no Prime
Link QML load error appeared in the checked journal. The owner confirmed that
the Prime Link overlay and its BPM label were visible on the device. Whether
the BPM field showed a numeric value or `?`, and the other deck field values,
are still being clarified.

Cleanup disabled and uninstalled Prime Link, restarted the original API start
script, and verified the unchanged original catalog hash, active Engine/API,
installed USB Copy, absent Prime Link, and `{"safeMode":false,"mods":{}}`
safety state. The original JP24 UI hook remained installed during this trial.

## Photo evidence — 2026-11-24

The owner supplied a display photo during a three-minute repeat trial. The
Prime Link panel showed two active deck rows. Deck 1 displayed BPM `121.8`,
position `0.0`, play state `false`; Deck 2 displayed BPM `117.4`, position
`0.0`, play state `false`. Title and artist were `?` on both decks. This
confirms numeric BPM translation and visible deck enumeration on JP24. The
photo does not establish whether tracks were loaded, nor whether title/artist
paths or translator fields are correct. The repeat trial used the same signed
catalog and normal transient API unit name, then disabled and uninstalled
Prime Link. Original API and Engine were active and safety state was unchanged
after cleanup.

## Local daemon smoke test — 2026-11-30

The Dev.3 JP24 package contains a static ARM64 Linux `prime-linkd` binary.
Its ZIP was built twice byte-identically (2,485,794 bytes, SHA-256
`e6efd242c92f45f909de72d7f8e0fe8237fd5b76398e0940f264034483e50582`).
The packaged binary ran briefly from `/tmp` on the owner's JP24 using a
nonproduction test token and a loopback listener. An unauthenticated deck POST
returned 401; an authenticated bounded deck POST returned 204, and protected
readback returned the expected sequence and BPM. The process and temporary
files were removed. Engine and the installed Modloader were not restarted.

The new managed `deck-telemetry` capability, scoped token delivery, and
OverlayHost changes passed isolated ARM64 Linux tests on the device and local
QML contract tests. The combined runtime/host/Dev.3 package has not been
deployed as an enabled managed mod. No peer-to-peer or audio hardware path was
exercised.

## Dev.4 package — 2026-11-30

The JP24 Dev.4 ZIP contains the direct TLS session API and an overlay section
for remote deck snapshots. It passed the package validator (2,628,989 bytes,
SHA-256 `d98d201b0c43b680489d2bf307baccd5a011b968bf0d4179aa25d9ad374c287d`).
The JC11S Dev.4 ZIP is overlay-only and also passed validation (2,547 bytes,
SHA-256 `d0a08cf7064349f298b13200fd800530114d6ac36e9879549051ce5b32d976cf`).
Two local instances exchanged deck snapshots through a mutually pinned TLS
connection; Go tests with the race detector and `go vet` passed. The remote
overlay section and peer session have not been observed on JP24. A second
device, pairing UI, NAT traversal, and audio are still absent.

## Direct IPv4 deck exchange and audio inspection — 2026-11-30

Temporary Dev.4-derived daemons ran on JP24 and the development machine with
nonproduction credentials. Each side pinned the other's fresh TLS certificate
fingerprint. Both session endpoints reported `connected`; fake deck snapshots
were received in both directions with their expected title and BPM. Engine,
Modloader, and the installed mods were not changed. The temporary daemon,
credentials, logs, and binary were removed from JP24 after the test. This
checks direct same-network IPv4 transport, not Internet NAT traversal or a
second DJ device. The repeatable test is `scripts/smoke_direct_device.py`.

Read-only inspection of the active ALSA device found an eight-channel
S32_LE/44.1 kHz playback PCM and a six-channel capture PCM. Engine currently
preloads only the UI hook. The existing runtime source copies capture reads,
while playback writes pass through, so no master-output audio stream is
available to Prime Link yet. See `AUDIO_PATH.md`.

## Passive output tap test — 2026-11-30

An ARM64 passive `snd_pcm_writei` tap was cross-compiled and tested on JP24
against a fake ALSA library from `/tmp`. The test confirmed that only
successful playback frames enter its bounded ring; partial writes and failed
writes preserved their return values, a six-channel profile was rejected, and
the source buffer was unchanged. The test left Engine and Modloader untouched
and removed its temporary files and shared-memory object. It does not prove
which JP24 output channels carry the master signal or that Engine can safely
load the hook. The output tap is not part of the installable ZIP.

## C-to-Go output ring check — 2026-11-30

The fake-ALSA test now leaves two successful frames in the private output
ring. A separately compiled ARM64 Go test mapped that same shared-memory
object through the read-only ring API and verified both frame samples and
sequence values. The test passed on JP24 and removed the files and ring. This
checks the producer/reader memory layout, not live Engine playback, a master
channel map, or network audio.

## Channel and mixer preparation — 2026-11-30

A configurable eight-channel-to-stereo selector, saturating stereo mixer, and
eight-channel RMS/peak meter were cross-compiled and tested on JP24 against
the fake-ALSA ring. The device test reported two expected frames, no overrun,
and nonzero levels on all eight synthetic channels. It still cannot identify
the master pair; that requires a short controlled test with Engine playback
and fader changes. No Engine restart or launcher modification occurred here.

## Supervised live output trial — 2026-11-30

With the owner's confirmation that JP24 was free, the reviewed one-use
launcher branch loaded the passive output tap for one Engine start. The tap
was visible in the Engine process, its private ring appeared, the active
playback PCM remained S32_LE/8 channels/44.1 kHz, and the restore timer was
active. Three short measurements read about 44.1k frames per second but
every sample in all eight channels was `-1` (effectively digital silence).
The owner later clarified that a track was playing but its channel fader was
down. The silent capture therefore matches that setup; it does **not** imply
that the output path stays silent during audible playback.

The trial was stopped manually before the timer fired. The original launcher
SHA-256 `f76856afc9b380d75c0fbafffb3e44a94badc52ff6c9ce33be35363ccc11137d`
and shared inode `391596` were verified. Engine was active, the tap was absent
from its mappings, and the timer, trial files, and shared-memory ring were
absent. The lab meter was then corrected to begin at the current write
sequence, so a late attachment no longer counts old samples as new losses.

## Audible-track repeat — 2026-11-30

The owner kept JP24 free for a second supervised trial. With a playing track
and the channel fader down, channels 1/2 had RMS levels around
`0.000086/0.000060`. Once the owner confirmed audible output with the channel
fader up, channels 1/2 rose to about `0.103/0.103`; channels 3/4 were about
`0.019/0.019`, channels 5/6 about `0.00065/0.00066`, and channels 7/8 remained
digital silence. The meter reported zero lost frames in these windows. The
first stereo pair is therefore the strongest candidate for the local program
signal. The owner lowered the master for about one second during a four-second
measurement. That aggregate measurement cannot determine whether this digital
signal is before or after the master level control.

The original launcher SHA-256 and shared inode were verified again after the
manual stop. Engine was active; the tap, trial directory, ring, and restore
timer were absent. No Prime Link audio hook remains installed.

## Synthetic common audio over TLS — 2026-11-30

An isolated ARM64 loopback test on JP24 sent a 256-frame synthetic stereo
block through the mutually pinned TLS transport. The host mixed it with a
local synthetic block and the guest received the expected common samples.
The test binary was removed. Engine and the audio hardware were not changed.
This verifies frame parsing and the mix path on the device architecture; it
is not a live audio stream. See `AUDIO_TRANSPORT.md`.

## Scoped output-ring broker tests — 2026-11-30

The draft Modloader's Unix descriptor broker passed isolated ARM64 tests on
JP24. An enabled approved `deck-audio` service token received one
read-only ring descriptor; a wrong token, disabled service, world-readable
ring, symlinked ring, and deck-only service were rejected. The Prime Link
client attached to a test descriptor and converted fresh ring frames into
stereo transport frames.
The tests used temporary files and sockets; no running Modloader service,
Engine launcher, or installed mod was changed. Continuous network audio and
receiver playback are not verified.
