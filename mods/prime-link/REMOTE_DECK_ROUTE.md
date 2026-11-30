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
