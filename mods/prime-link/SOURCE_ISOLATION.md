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

## Required validation before live input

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
