# Preventing audio feedback between Prime devices

## Confirmed path

On JP24, six-channel ALSA capture pair 3/4 enters Deck 3 Line In and pair
5/6 enters Deck 4 Line In. The owner heard a synthetic signal on pair 5/6
through Deck 4 Cue/PFL. A passive eight-channel ALSA playback tap also saw
that signal on its program channels. These are separate observations from
the same supervised trial; see `REMOTE_DECK_ROUTE.md`.

The current Prime Link sender uses playback channels 1/2. If a received
remote stream is inserted into Deck 4, those channels can contain that same
remote stream. Sending them back as the local stream would cause echo and
potentially a growing feedback loop. This is a hard gate for enabling live
bidirectional playback; a gain limit alone is insufficient for DJ use.

The managed `deck-audio` service now labels its brokered ring
`post-mix-playback`. `prime-linkd` refuses to enable the audio sender for
that source. The sender can only be enabled when the service supplies an
explicit `pre-mix-local` source and a broker socket. This guards against
accidentally turning on the known feedback path while the clean tap is being
developed; the label is not a substitute for the validation below.

## Candidate clean source

The shipped JP24 Engine binary (SHA-256
`63dc843feb6738d463eb68a62c9f1bd2cd86dcb562fcaa77a4fef607fefdf0ed`)
is stripped and includes its audio implementation in the main executable.
Read-only strings expose per-deck `Audio Renderer1` through `Audio Renderer4`,
`TrackDeck::audio`, and mixer messages about rendering individual decks.
These are clues that deck PCM exists before mixing, not proof of a stable
public hook. The next investigation should identify a version-guarded,
read-only tap at that per-deck boundary. It must preserve Engine's timing,
return values, and buffers.

Further read-only inspection found active `AudioRenderer2`,
`AudioRenderer3`, and `AudioRenderer4` threads in Engine. The main ELF is
stripped, and no separate Engine audio library or debug source was present
on the device. Its `TrackDeck::audio: numOutChannels:` diagnostic string has
a code reference near virtual address `0xf09610` in this exact binary. That
reference narrows future analysis; it is **not** a verified function entry,
ABI, or safe patch point. No runtime tracing or internal hook was installed.

Static control-flow inspection now narrows this further for the same SHA-256:
the routine starts at `0xf09070`, and a relative relocation at `0x2cc7c78`
places that address in a virtual function table. Its entry saves `x0` as the
object and `x4` as a pointer used later for separate output-channel buffers;
`w3` is checked as an output-channel count and `w5` is retained across the
render path. At `0xf0939c` and `0xf093b4`, the code writes float samples to
the first two channel buffers. This is stronger evidence of a per-deck PCM
boundary, but it does not yet establish the complete calling convention,
buffer lifetime, or whether the samples precede every mixer operation.
The nearby `Mixer skipped a deck...` string instead belongs to a
configuration/logging path and must not be used as a render-hook locator.
These are static observations; no function was called or patched.
`scripts/inspect_engine_render.py` reproduces the fingerprint and relocation
checks against a read-only ELF copy. It rejects any other Engine build.

The associated RTTI name at `0x2422720` is `9TrackDeck`, which confirms the
class of the virtual table rather than relying solely on a log string. A
separate audio-processing loop at `0xd67b3c` calls a virtual method at table
offset `0x20` with two output channels, a frame count in `w5`, and a buffer
object in `x4`; it advances through buffer pairs. Later instructions around
`0xd67948` add planar float samples into another buffer. This is consistent
with deck rendering followed by a mix, but the dispatch target on each loop
iteration and exact point relative to Deck 4 Line In still need runtime
verification. The static inspector checks these instruction signatures too.

A read-only JP24 check found `CONFIG_PERF_EVENTS=y`, but
`CONFIG_FTRACE` and `CONFIG_KPROBES` are disabled, and the device has no
`perf`, `bpftrace`, or tracefs interface. A normal uprobe-based observation of
the call is therefore unavailable on this firmware. This check did not stop,
restart, or modify Engine. A future supervised runtime test needs its own
version-guarded passive observation mechanism and an automatic rollback.

An observer prototype exists at `src/audio/deck_render_observer.c`. It checks
the Engine build ID, file size, and render instructions before replacing one
`TrackDeck` virtual-table entry during process startup. Its wrapper calls the
original function with the same arguments. A synthetic ARM64/Linux host on
JP24 confirmed that the original return value and output buffers were
preserved and that the table was restored when the library unloaded.

`scripts/live_render_observer_trial.py` uses a one-shot launcher and a
180-second automatic restore timer. Its read-only `check` preflight verified
the Engine and launcher hashes, launcher hard link, active service, and empty
trial paths. The first approved live call-count trial completed and was
stopped early. Engine stayed active. The observer saw 2 channels and 256
frames per call, with at least ten distinct `TrackDeck` objects; the initial
eight-slot record filled completely, so the exact object count was not
captured. The original launcher SHA-256, its hard-link inode, running Engine
service, and removal of the trial directory and shared-memory record were
verified afterward.

Object identity therefore cannot be assumed to map 1:1 to the four visible
decks. The observer now has sixteen slots and a bounded read of the peak
float sample per object, for a later separately supervised mapping test. It
does not copy PCM into the network sender or change any Engine audio buffer.

A second approved trial used that bounded peak read. With only Deck 1's
internal track playing, the observer found exactly ten stable instances, each
called with 2 channels and 256 frames per audio cycle. Nine reported zero
peak; one reported nonzero peaks (for example 390702 and 59530 parts per
million of full scale in successive snapshots). This supports that the
observer sees actual per-track float audio before the downstream mix.
Instance addresses are process-specific and cannot be reused after a restart.
The trial was stopped early; Engine was active, original launcher SHA-256 and
hard-link inode matched, and trial files were absent afterward. This does
**not** yet prove that Deck 4 Line In is absent from every observed instance.

The controlled trial uses `live_render_observer_trial.py` with
`--line-in-probe`. It combines the already tested Deck 4 capture-pair tone
probe, passive ALSA playback tap, and per-instance TrackDeck observer under
one 180-second rollback. The probe starts off. With Deck 1 silent and Deck 4
set to Line In, measure the 440 Hz floor on playback channels, select capture
pair 5/6, and verify that playback channels 1/2 contain the tone while all
TrackDeck instance peaks remain at baseline. Selecting pair 0 switches the
tone off before restoration.

That approved combined trial passed on JP24. With all internal decks silent,
the 440 Hz component on playback channel 1 was about `5.88e-7` at baseline,
`0.017246` while the probe fed Deck 4 capture channels 5/6, and `6.89e-7`
after probe-off. All ten TrackDeck instances reported `peak_ppm=0` throughout
the tone-on observation; each was called with two channels and 256 frames.
Thus the measured Deck 4 Line In signal reached playback while remaining
absent from the observed per-track render buffers in this setup. The trial
was stopped early, and Engine service, original launcher SHA-256/hard link,
and removal of all three shared-memory objects and trial files were verified.
This establishes a promising clean source boundary for the tested routing,
not yet a complete outgoing local mix: multiple local decks, fader/EQ changes,
instance-to-deck mapping, and a sustained two-peer session remain untested.

A later supervised Deck 1 fader trial showed why this boundary alone is not
the outgoing DJ mix. The owner confirmed that an internal track kept playing
while its channel fader was fully down for roughly ten seconds. The one
nonzero TrackDeck instance continued reporting peaks throughout the sampled
window (for example 1000000, 257268, 667112, and 247695 ppm in successive
readings); the other nine stayed silent. This is consistent with the
TrackDeck buffer being **before the channel fader**. The test did not capture
the master output simultaneously, so exact fader transfer gain was not
measured. The trial was stopped early and the original launcher, hard link,
active Engine service, and removal of test files were verified. The clean
source now needs to be found after local fader/EQ processing but before Deck
4 Line In is added, or local channel controls must be applied explicitly to
the isolated deck stems.

## Candidate mixer-channel boundary

The exact JP24 Engine ELF also carries separate RTTI names for
`MixerChannel` (`0x2421eb0`) and `LineInChannel` (`0x2421f00`). Their distinct
virtual tables both point at the same audio routine (`0x17e1ce0`), but at
different entries: `0x2cb3798` for `MixerChannel` and `0x2cb3288` for
`LineInChannel`. Static inspection shows that this routine receives an
output-buffer argument in `x4`. The guarded observer can now select only the
`MixerChannel` table with `PRIME_LINK_OBSERVER_TARGET=mixer-channel`; it
leaves the `LineInChannel` table untouched. This creates a testable candidate
for a post-channel local stem, **not proof** that the observed samples already
include fader/EQ processing or exclude Line In. Those properties require a
supervised fader and Deck 4 tone comparison. The exact ELF and table entries
are checked by `inspect_engine_render.py` before a live test.

Further read-only analysis of the exact ELF strengthens the fader hypothesis:
`MixerChannel::audio` preserves its output-buffer argument and calls a
channel routine at `0x17e0f2c`. That routine compares the current and target
float gains, multiplies source samples by the gain, adds them to the channel
output (`fmadd` at `0x17e1030`), and writes processed samples at `0x17e1038`.
The observer reads the channel output only after the original virtual call
returns. This is static evidence of a post-gain output buffer; it does not
yet identify which physical control drives that gain or prove that EQ and
crossfader processing are complete at this point. The separate
`LineInChannel` table is also guarded in the fingerprint inspector so the
class distinction cannot silently change with an Engine update.

A first approved `mixer-channel` live observation saw exactly four instances,
each called with two channels and 256 frames. One instance produced substantial
nonzero peaks during the Deck 1 track; all four periodically returned
to zero. The owner confirmed that the track was playing while the Deck 1
channel fader was fully down for roughly ten seconds during the measurement.
That supports a fader-controlled channel output. The exact sample-to-fader
time alignment was not logged, and EQ/crossfader behavior remains untested.
The first trial did not establish whether Deck 4 Line In appears in a
`MixerChannel` instance. The trial was stopped early; Engine was active, the
original launcher SHA-256 and hard-link inode matched, and the trial files
were removed.

A subsequent approved combined `--observer-target mixer-channel
--line-in-probe` run answered that question: with all internal decks silent,
the 440 Hz tone on capture pair 5/6 (Deck 4 Line In) raised one of the four
MixerChannel peaks to 23,637 ppm and playback channel 1 to 0.0199926.
After the tone was disabled, the same instance fell to 154 ppm and playback
channel 1 to approximately 0.000000583. Thus the four MixerChannel outputs
cannot be combined unfiltered as the local send stem; at least one contains
the remote input. Distinct `MixerChannel` and `LineInChannel` vtables do not
imply that a MixerChannel output excludes Line In. The sender safety gate
remains active. The trial was stopped early and the original launcher hash,
hard-link inode, running Engine, and removal of trial files were verified.

Read-only inspection at `0xdfe9f8`–`0xdfea8c` shows the four
MixerChannel objects being allocated in a loop and assigned their vtable.
The constructor stores the pointer vector at mixer offset `0x50`. A separate
render traversal at `0xd67b3c` reads channel objects from a pointer vector
and advances by eight bytes at `0xd67b70`, but this alone does not prove that
the two vectors are the same or map any vector index to a physical deck.
The loop counter is not yet a validated deck identity in each object.
Identifying an instance by observed order or pointer value would therefore
be unsafe for excluding Deck 4. A stable per-instance channel identity must
be demonstrated before implementing a filtered local stem.

For the next supervised identification trial, the observer records only the
count and first source object's vtable pointer for each MixerChannel. The
exact JP24 instructions at `0x17e1d5c`–`0x17e1d80` select a source vector
at object offset `0xa0` or `0xb8`; each source record is 16 bytes, with its
object pointer at the first word (`0x17e1dd0`). The shared-memory observation
record was version 2 for that trial. This metadata may distinguish source classes, but it
does not yet prove physical deck identity; no audio sender uses it.

In the first supervised source-metadata trial, all four MixerChannel
instances reported 23 sources and the same first-source vtable address
`0xaaaabf14afd8`. With the Deck 4 tone off, only observer instance 3 had a
small residual peak (172 ppm); with capture pair 5/6 tone on, that same
instance rose to 23,710 ppm and the others remained at zero. In the previous
Deck 4 trial the tone appeared on observer instance 1. Observer slot numbers
are assigned by first callback arrival, so this run confirms they are not
stable physical deck numbers. The first source type is also common to all
four channels and cannot identify Deck 4. The original launcher SHA-256
`f76856afc9b380d75c0fbafffb3e44a94badc52ff6c9ce33be35363ccc11137d`,
hard-link inode 391596, active Engine service, and removal of trial files and
shared memory were verified after restoration.

The next observer revision records a hash of the complete source-vtable
sequence, sampled on the first call and every 256th call per channel. This
allows a read-only comparison of all 23 source types without storing source
object pointers or PCM. The record format is version 3. The observer and its
synthetic test harness compile for ARM64; live source-sequence results are
pending.

The first isolated ARM64 harness attempt did not reach JP24 because the
default SSH identities were rejected. Explicitly selecting the existing
project identity restored access. The device does not support the SCP/SFTP
transfer attempted here, so the two test binaries were transferred through
SSH standard input into a temporary directory instead. The synthetic
`deck-render-observer-test` then passed on JP24, and its temporary directory
was removed. No Engine restart or live probe was attempted for this revision.

Before the planned live source-sequence comparison, JP24's launcher changed
to SHA-256 `76ee552f40dc056d0364628a32bc3a3f68d42010f6c985111a3f1a8997662b2e`.
It now preloads `libprime-runtime.so.1` before the UI hook and starts a
DJ-EEG service. The Engine ELF is unchanged. The trial helper accepts only
the two reviewed launcher hashes and verifies the new runtime library hash
`3bb2581573594ed8b775202634325d3cfcbdbbb865d52e96f071eec7690a7c03`.
Its read-only preflight passes with the new launcher; the live comparison
was subsequently run against this setup. All four MixerChannel instances
reported 23 sources and the same type-sequence hash
`0xab4ba5c78278c237`, both before and during the Deck 4 tone. With the
tone off, only observer instance 3 had a 112 ppm residual peak; the tone
raised that instance to 23,762 ppm while the other three stayed at zero.
The source-type sequence therefore does not identify a physical deck. The
new launcher SHA-256, its hard-link inode 391599, active Engine service,
and removal of trial files and shared memory were verified after restoration.
No live network audio was enabled.

A future local-stem tap can instead calibrate the Deck 4 channel within each
Engine process using a known isolated Line In pilot and reject ambiguous
results. The selected object identity must remain valid only for that process
and be revalidated after every restart or routing change. This is a proposed
guard, not yet an implemented sender or proof of feedback isolation.
An offline `channel_calibration` helper now rejects non-silent baselines,
multiple pilot responses, significant leakage into another channel, and
missing pilot responses. Its thresholds are provisional values based on the
observed 23,762 ppm Deck 4 tone; a real calibrator still needs synchronized
multi-block windows, an explicit process identity, routing-change detection,
and a final outgoing-stem leakage measurement before it may open the sender.
An offline `local_stem` prototype accepts four equal-sequence channel PCM
blocks with unique object identities from one Engine generation. It excludes
the calibrated Deck 4 identity and converts only the other three channels
to stereo S32; missing, stale, duplicate, non-finite, or mismatched blocks
produce silence. It is not connected to the observer or the network sender.
It also cannot detect a routing change by itself; that requires an explicit
calibration invalidation and ongoing leakage check.

A bounded, opt-in PCM ring now accompanies the `MixerChannel` observer. It
holds 64 stereo blocks of 256 float frames for each of the first four
instances, using per-slot sequence stamps so a reader can reject incomplete
or overwritten blocks. Capture is off unless a supervised trial explicitly
passes `--pcm-capture`; the synthetic ARM64 harness passed on JP24 without
restarting Engine. The ring is not connected to the network sender.
An opt-in `deck-render-pcm-meter` reads completed ring slots and reports only
call number, frame count, and peak. It prints no PCM samples. Its ARM64 build
passes. An approved JP24 Engine trial with `--pcm-capture` then returned
complete 256-frame PCM blocks for all four MixerChannel instances. With the
Deck 4 pilot off, only instance 4 had a small residual peak (169 ppm in the
PCM meter). With capture pair 5/6 pilot on, its PCM block reached 23,727 ppm
while the other three remained at zero. The observer peak independently read
23,675 ppm for the same instance. The pilot identity is valid only for that
Engine process; the slot number differed across earlier runs. The trial was
stopped early, and the original launcher hash, hard-link inode 391599, active
Engine service, and removal of trial files and shared memory were verified.
This establishes readable per-channel PCM on JP24; the subsequent bridge
connects it to the offline `local_stem` prototype, not to the network sender.

An offline `observer_stem` bridge now reads one matching sequence from all
four channel rings and passes it to `local_stem`. The observer generates a
fresh nonblocking random Engine-generation token at startup; the bridge
requires the calibrated gate to carry that exact token and channel object
identity. A synthetic ARM64 bridge test passed on JP24, including stale
generation and out-of-step channel rejection. The bridge is not yet part of
the live daemon and still needs an automatic calibration controller and
leakage monitoring before any network sender can use its PCM.
The bridge now also converts an unambiguous off/on pilot comparison into the
excluded channel's object identity plus the current Engine-generation token.
Ambiguous pilot responses clear the gate. This path passed an isolated ARM64
test on JP24 without an Engine restart. The off/on windows are still supplied
by a test caller; live window collection, routing invalidation, and leakage
monitoring remain to be implemented.

The guarded trial helper now has a `calibrate` action for a supervised run.
It requires the combined MixerChannel, Line In probe, and PCM-ring trial;
checks that all four PCM channels are live; collects four off and four on
meter readings; requires advancing calls and unchanged instance identities
within one Engine generation; then applies the same provisional pilot and
leakage thresholds. The test tone is switched off in a `finally` path even
when the on-window fails. This reports a candidate identity only: it does
not open the sender or persist a gate. Parser and ambiguity checks passed
offline before the following JP24 run.

In an approved JP24 run, `calibrate` selected observer slot 1 with object
identity `0xffff90c6d420` for Engine generation
`17113944167948008545`. The median off-window peaks were
`(150, 0, 0, 0)` ppm; the on-window peaks were `(23704, 0, 0, 0)` ppm.
The helper turned the pilot off, the trial was stopped early, and the
original launcher SHA-256, hard-link inode 391599, active Engine service,
and removal of trial files and shared memory were verified. This is a
successful session-local identification, not persistent Deck 4 numbering
or an enabled sender.

The next supervised calibration revision now runs an `observer-stem-meter`
while the Deck 4 pilot is still on. It reads at least six synchronized
four-channel PCM blocks through the calibrated, process-bound gate and
requires the resulting local stem peak to stay below 1000 ppm. The pilot is
turned off in a `finally` path before the result is reported. The ARM64
meter builds and the helper script passes syntax checks. It does not publish PCM or open
the network sender.

In the approved JP24 leakage run, the pilot selected observer slot 2 with
identity `0xaaaaec2e4d70` for Engine generation
`15291694188464114528`. The off-window peaks were `(0, 162, 0, 0)` ppm
and the on-window peaks were `(0, 23764, 0, 0)` ppm. The gated local stem
reader accepted six complete synchronized blocks and measured **0 ppm**
maximum while the Deck 4 pilot was active. This verifies exclusion for the
silent-local-deck setup; it does not yet verify local track inclusion,
fader/EQ behavior, route changes, or long-term feedback prevention. The
pilot was switched off, the trial stopped early, and the original launcher
hash, hard-link inode 391599, active Engine service, and removal of trial
files and shared memory were verified. The network sender stayed disabled.

A later approved Deck 1 track trial calibrated Deck 4 to observer slot 4,
identity `0xaaaad8e83b60`, Engine generation `11116136155477429445`.
The off/on pilot medians were `(0, 120, 0, 137)` and
`(0, 108, 0, 23743)` ppm; six-block local-stem pilot leakage was 160 ppm.
With a local Deck 1 track playing, 25 consecutive one-second samples each
contained six valid aligned stem blocks and showed substantial local PCM:
peaks ranged from 179,884 to 644,069 ppm. No clear low-fader interval was
visible in those samples. The owner later confirmed that the fader-down
period was absent or missed the measurement window. This observation proves
local track inclusion but does not yet prove
post-fader behavior. The original launcher, hard-link inode 391599, active
Engine service, and removal of trial files and shared memory were verified
after early restoration.

A repeated Deck 1 fader trial was stopped during Deck 4 pilot calibration:
the pilot appeared on more than one observed channel, so no send gate was
created and no fader measurements were taken. The owner confirmed Deck 1
was already playing during the required silent baseline. The helper now
rejects any baseline sample above 2000 ppm and includes off/on peak arrays
in ambiguity errors. The test tone was turned off by the helper, and the
original launcher, hard-link inode 391599, active Engine service, and
removal of trial files and shared memory were verified after restoration.

A third approved Deck 1 trial kept the local decks silent for calibration,
then identified Deck 4 as observer slot 4, identity `0xaaaadace81f0`,
Engine generation `1192959070341580890`. Off/on pilot medians were
`(115, 0, 0, 154)` and `(159, 0, 0, 23762)` ppm; six-block local-stem pilot
leakage was 137 ppm. During a 45-second continuous local-stem measurement,
all 45 readings contained six valid aligned blocks. Multiple loud intervals
ranged roughly 200,000–590,000 ppm, separated by several consecutive quiet
readings around 130–224 ppm. The owner confirmed that the Deck 1 track kept
playing while the channel fader was fully down in those quiet intervals.
This verifies channel-fader response of the calibrated local stem in that
setup; EQ, crossfader, other local decks, and routing changes remain untested.
The trial was stopped early, and the original launcher hash,
hard-link inode 391599, active Engine service, and removal of trial files
and shared memory were verified.

On 2026-12-07 the JP24 reported a different Engine ELF: SHA-256
`15962b58e8772b8f664dde1a532af54a627a4711b3a6802e1d5481dd11494903`,
50,607,944 bytes. The earlier tests used
`63dc843feb6738d463eb68a62c9f1bd2cd86dcb562fcaa77a4fef607fefdf0ed`,
49,089,864 bytes. The launcher hash and hard-link inode were unchanged and
Engine was active. The guarded trial preflight rejected the new ELF before
any restart or preload. An offline disassembly at the former MixerChannel
function address `0x17e1ce0` showed unrelated audio conversion instructions,
so the prior hook offsets cannot be reused.

Offline RTTI relocations in the newer ELF identify a MixerChannel vtable
entry at `0x2e19c30` and the matching LineInChannel entry at `0x2e19720`;
both resolve to `0x18e1040`. Disassembly at that function shows the expected
audio arguments and the MixerChannel source vector at offsets `0xa0`/`0xb8`.
The observer now has a separate mixer-only guard for this exact ELF size,
build ID and seven instruction words. A read-only JP24 guard test accepted
the new file for MixerChannel, rejected it for TrackDeck, and the isolated
observer hook test passed. The guarded trial preflight then passed with
modified launcher SHA-256
`5de85ab65f7cd41ad5058dccf066dc35bf3392038c0c89065bdd2f3341371eb6`.
On 2026-12-09 the guarded observer also ran against the newer live Engine.
The first immediate status check after restart found no calls because Engine
had not yet initialized its audio channels. Waiting for all four PCM channels
resolved that startup race. A fully automatic `stem` trial selected observer
slot 1, identity `0xaaaaf3f38920`, generation `14269438989447380747`.
The quiet Deck 4 pilot baseline was `(159, 0, 0, 96)` ppm and the enabled
pilot was `(23740, 0, 0, 135)` ppm. The calibrated local stem meter reported
six valid blocks and a pilot peak of 196 ppm. The transient producer published
99 valid ring reads with a peak of 486 ppm; a subsequent independent ring
measurement saw 99 valid reads and 591 ppm. All are below the trial's
1000 ppm leakage limit. The trial then restored the launcher and Engine,
removed its files, and left `engine.service` active. This validates live
Deck 4 pilot exclusion and ring publication on the newer build; it does not
yet validate local deck audio in that ring or a network session.

A follow-up on 2026-12-09 first failed the quiet-pilot check because Deck 1
was already playing during calibration; the operator confirmed the early
start. After stopping Deck 1, the repeated quiet calibration selected slot 4,
identity `0xaaab1772d1e0`, generation `10743692857113887001`. Off/on pilot
peaks were `(0, 0, 133, 115)` and `(0, 0, 153, 20069)` ppm. The local stem
pilot peak was 156 ppm, and the published ring's peak was 222 ppm. During a
subsequent 35-window Deck 1 and channel-fader exercise, four quiet windows
were 220–362 ppm, while most open-channel windows were 583,472–983,019 ppm.
The operator confirmed the track played continuously and only the channel
fader moved. This establishes a live local signal in the outgoing ring and
channel-fader control of its level. Engine and launcher hashes were verified
after the trial, with the service active and all temporary files removed.

An EQ trial started with Deck 1 still and passed Deck 4 calibration on the
newer Engine: the pilot selected slot 1, with 214 ppm in the local stem and
274 ppm peak / 97 ppm RMS in the published ring. The chat session was
interrupted during the subsequent normal-EQ baseline, so no complete EQ
comparison was captured. On 2026-12-13 the device had rebooted and the
transient systemd restore timer was gone; the temporary launcher edit had
remained on disk, although its one-shot marker was absent. The manual `stop`
action restored the original launcher SHA-256
`76ee552f40dc056d0364628a32bc3a3f68d42010f6c985111a3f1a8997662b2e`.
Engine stayed active, and trial and ring files were removed. The root
filesystem is read-only, so a persistent `/etc/systemd/system` timer is not
available on this device.

To remove that reboot risk, the guarded trial now stages copies of the
reviewed Engine starter scripts and its modified launcher inside the trial
directory. A temporary `engine.service` drop-in under `/run` selects those
copies; the original launcher and its hard link are never edited. Both the
drop-in and the existing 180-second timer disappear on reboot, so Engine then
starts from its original scripts. The explicit `stop` action removes the
drop-in, reloads systemd, restarts Engine and deletes trial files. Exact
SHA-256 guards cover both starter scripts and the existing Prime UI drop-in.
The new path passed a read-only JP24 preflight and local syntax checks. A
short live JP24 restart on 2026-12-13 then reached four ready PCM channels.
The explicit stop removed the `/run` drop-in, restored the original
`ExecStart`, restarted Engine and removed trial and ring files. SHA-256 values
for Engine, launcher, wrapper and original starter remained unchanged, and
`engine.service` was active. This validates the boot-safe trial launch and
cleanup; the interrupted EQ comparison still needs a fresh test.

A new EQ attempt on 2026-12-13 again passed quiet Deck 4 calibration: slot 2,
151 ppm in the local stem and 203 ppm peak / 92 ppm RMS in the published
ring. With Deck 1 playing at normal EQ, the last four one-second windows
reached 467,093–612,464 ppm peak and 149,578–187,206 ppm RMS. Before an
EQ-minimum window completed, the transient stem producer exited with code 6
and removed its ring. No EQ conclusion can be drawn. The original Engine and
launcher hashes, active service and removal of all trial files were
verified after the manual stop.

The observer already retains 64 PCM blocks per channel, but the prototype
producer had consumed only the newest complete block and treated a missed
poll as fatal. It now replays each still-resident, aligned callback in order,
up to the bounded history limit; a missing or overwritten block still
deactivates the ring. Host and isolated JP24 ARM64 tests pass for catch-up
and unrecoverable gaps. The first live duration attempt could not start the
producer because systemd still held the failed transient unit from the
earlier EQ run. The trial restored Engine without publishing a ring. The
script now resets a failed unit before launch, uses `systemd-run --collect`,
and clears its state on restore.

In the repeated JP24 run on 2026-12-13, Deck 4 calibration selected slot 3;
the quiet pilot measured 104 ppm in the local stem and 185 ppm peak / 102 ppm
RMS in the published ring. All 40 consecutive one-second windows remained
readable, advancing the ring by 2,330,112 frames. Peak was at most 249 ppm
and RMS at most 129 ppm. This passes the previous 26-second failure point,
but does not yet prove long-session stability or EQ behavior. After the run,
original Engine and launcher SHA-256 values, active service, absence of the
`/run` drop-in, ring and trial directory, and unloading of the transient
producer unit were verified.

A later EQ comparison on 2026-12-13 calibrated Deck 4 successfully and
recorded a six-window normal-EQ Deck 1 level of 282,176–710,173 ppm peak
and 99,015–255,775 ppm RMS. The earlier twelve baseline windows were still
quiet despite the operator reporting audible playback later, so only those
six windows establish a valid normal-EQ baseline. The chat session was
interrupted during the EQ-minimum phase and its local command output was
lost. The Prime rebooted before the next turn. Its `/run` service override,
stem ring and timer were gone, Engine and launcher hashes were original,
and Engine was active. A stale trial directory was removed after confirming
that no live unit or shared-memory file referenced it. No EQ conclusion is
recorded from this interrupted comparison.

For subsequent interactive comparisons, `stem-record` starts a bounded
transient meter that writes up to 90 one-second peak/RMS windows to a
root-only file under `/data/prime-unlimited`, outside the temporary trial
directory. A chat interruption or reboot therefore preserves completed
measurement lines. The restore action stops the recorder before stopping
the stem producer. `stem-log` retrieves the file; a new recording refuses
to overwrite an existing one. This logging path has passed syntax and
read-only device preflight checks. An isolated JP24 `systemd-run --collect`
probe wrote three timestamped synthetic meter lines and removed its
temporary script and log before the following live comparison.

A supervised EQ comparison on 2026-12-13 then used the on-device bounded
recorder. Quiet Deck 4 calibration selected observer slot 4; pilot leakage
was 147 ppm in the local stem and 154 ppm peak / 54 ppm RMS in the published
ring. The 92-line raw trace is preserved in
`evidence/jp24-eq-2026-12-13.log`; 87 complete timestamped meter rows were
parsed. After the Deck 1 track became visible, 27 stable normal-EQ windows
had median peak 462,636 ppm and median RMS 207,095 ppm. With all three EQ
controls at minimum, 17 stable windows had median peak 166 ppm and median
RMS 65 ppm. After restoring normal EQ, 17 stable windows had median peak
786,571 ppm and median RMS 359,255 ppm. The operator confirmed Deck 1 played
continuously, the channel fader stayed up, and only the three EQ controls
moved. Thus the local stem follows combined EQ kill and recovery. This test
does not identify the individual bands' transfer functions or prove behavior
for other decks. The ring advanced 3,860,736 frames across parsed windows.
The original Engine and launcher hashes, active service, unloaded recorder,
and absence of trial files and the `/run` drop-in were verified after stop.
The device copy of the log was removed after its SHA-256 matched the saved
project file.

A follow-up Deck 2/Deck 3 comparison used the same guarded trial and bounded
recorder. Quiet Deck 4 calibration selected slot 4; pilot leakage was 111 ppm
in the local stem and 155 ppm peak / 81 ppm RMS in the published ring. With
only Deck 2 playing, 27 stable windows had median peak 306,385 ppm and median
RMS 127,264 ppm, confirming Deck 2 appears in the outgoing local stem. The
subsequent Deck 3 window stayed at the noise floor (median peak 160 ppm),
but the owner could not load a track because channel 3 was still set to
`Line In`. That window is not a valid test of internal Deck 3. The raw
metrics are in `evidence/jp24-deck2-deck3-2026-12-13.log`. Engine and
launcher hashes, active service and removal of trial resources were
verified. The device copy of the log was removed after its SHA-256 matched
the saved project file. The owner then switched channel 3 to `Engine` for
a later internal-deck check.

In that follow-up, channel 3 unexpectedly returned to `Line In` before the
track was started. Once the owner selected `Engine` again and the loaded
track played, the observer showed strong PCM on a non-excluded MixerChannel
instance and the published local stem rose from its prior 150–230 ppm noise
floor. Eleven stable windows after the owner's audible Deck 3 confirmation
had median RMS 750,953 ppm. Every one reached a 1,000,000 ppm peak, the S32
full-scale limit. The owner did not deliberately adjust channel Gain. This
proves that internal Deck 3 reaches the local stem, but the apparent digital
clipping needs investigation before network audio is enabled. The 89-line
raw trace is `evidence/jp24-deck3-2026-12-13.log`. Engine and launcher
hashes, active service and removal of trial resources were verified; the
device log was removed after its SHA-256 matched the saved project file.

The observer's earlier PCM meter capped its reported peak at 1,000,000 ppm,
so the Deck 3 trace alone cannot distinguish an exactly full-scale Engine
sample from a sample clipped while converting the local sum to S32. The
diagnostic meter now also reports its uncapped float peak and the number of
samples at or above full scale in each observed block. The ARM64 build
passes; the added fields still require a live Deck 3 comparison. The audio
conversion and sender gate are unchanged.

A short Deck 3 raw-float trial on 2026-12-23 took 50 one-block snapshots per
second while only Deck 3 was intended to play. In 34 post-start snapshots,
24 had nonzero Deck 3 PCM, with maximum observed raw peak 351,213 ppm and
zero samples at or above full scale. The other three instances remained
zero in those snapshots. The raw trace is
`evidence/jp24-deck3-raw-2026-12-23.log`. This does not resolve the earlier
full-scale ring peak: a single 256-frame snapshot each second can miss a
short transient. The meter now also supports `--window`, which reads every
available PCM callback over one second and reports each instance's uncapped
peak and full-scale sample count. Its ARM64 build passes; the window mode
also passed an isolated JP24 fixture: 170 complete blocks per channel were
read, a single 1.5-times-full-scale transient in channel 3 was reported as
1,500,000 ppm with two full-scale samples, and the other channels stayed at
zero. The fixture and binaries were removed. The window mode still needs a
live measurement. Engine and launcher hashes, active service,
absence of trial files and the `/run` drop-in were verified after stop. The
device log was removed after its hash matched the saved project file.

An isolated JP24 end-to-end test on 2026-12-09 used a synthetic observer
record in `/dev/shm/prime-link-deck-fixture`, the real guarded stem producer,
and the read-only stem meter. The Deck 4 pilot was excluded: 50 quiet reads
had a peak of 0 ppm. After the fixture enabled a local channel, the next 50
reads reached 200,000 ppm. The fixture, producer, meter, and both temporary
shared-memory files were removed; `engine.service` remained active. This
validates the ring data path without claiming live Engine routing.

A second isolated JP24 check started the same producer through a transient
`systemd-run` service with `Type=exec` and `RuntimeMaxSec=120`. The unit became
active and the read-only meter saw 50 valid reads at 0 ppm while only the
synthetic Deck 4 pilot was present. Stopping the unit removed the ring; the
fixture and binaries were cleaned up and `engine.service` stayed active.

## Required validation before live input

An offline `local_stem_ring` producer now accepts the pilot-calibrated
four-channel observer result and writes interleaved S32_LE stereo blocks to a
bounded ring with a separate `PLS1` header. The ring activates only after a
valid block for the calibrated Engine generation. Invalid calibration, a
missing observer block, or a skipped sequence clears its active flag; recovery
requires a fresh ring and calibration. This component passed isolated macOS
and JP24 ARM64 tests. It is not connected to the Engine launcher or the
network sender, so these checks remain prerequisites for live audio.

A read-only `PLS1` reader and a separate Modloader descriptor broker now
exist. The reader rejects inactive or faulted rings, a changed Engine
generation, overrun, and a source stall beyond 250 ms. Only the approved
`prime-link` service with `prime-link-audio` can request its descriptor. The
managed credentials carry the broker socket but do not label it as an
authorized `pre-mix-local` send source yet. The broker and reader passed
isolated JP24 ARM64 tests; no live Engine stem producer is installed.
The managed daemon now selects only this stem socket if a future trusted
credential explicitly labels it `pre-mix-local`. The old post-mix playback
socket cannot satisfy that sender selection. The current credential leaves
the label empty, so this wiring does not start network audio.

A root-only `local_stem_producer` prototype now maps the Engine observer
read-only, derives the Deck 4 exclusion identity from four-channel off/on
pilot measurements, and creates the `PLS1` ring only after the pilot is
unambiguous. It polls the aligned 256-frame MixerChannel blocks, skips
repeated observations, stops on a sequence gap or Engine-generation change,
and deactivates the ring after 250 ms without a new block. It accepts only the
dedicated `/dev/shm/prime-link-local-stem` output path. Its state-machine test
passed locally and on JP24 ARM64; the full ARM64 program compiled and its
argument guard ran on JP24. It is not packaged or launched by Engine yet.

The guarded observer trial script now stages this producer and a read-only
`PLS1` ring meter when PCM capture is enabled. Its `stem` action calibrates
Deck 4 with the existing off/on pilot, starts a transient producer, requires
the published ring's pilot peak to stay below 1000 ppm, and stops the
producer during the existing automatic restore. The `stem-measure` action
reads the active ring for a later local-deck comparison. On the changed
Engine ELF, the quiet-pilot `stem` and `stem-measure` actions passed in the
live test above. A local-deck response and mixer controls still need live
validation.

1. Capture the local decks before Deck 4 Line In is added. Do not send the
   post-mix playback channels as the local stem once remote insertion is on.
2. With local decks silent, feed a known remote tone to Deck 4 and confirm
   that the outgoing local stem remains at its prior noise floor for every
   relevant fader, EQ, crossfader and Cue setting.
3. With local decks playing, verify their outgoing PCM stays continuous and
   responds to each DJ action, while the remote pilot remains absent.
4. Only then enable both devices' Deck 4 remote input and test a long session
   for drift, clipping, reconnects, and audible feedback.

The separate remote stream and common mix already exist in the peer protocol,
but no Deck 4 network PCM injection has been deployed. The output mixer
prototype is also offline only and cannot provide Deck 4 Cue/PFL control.
