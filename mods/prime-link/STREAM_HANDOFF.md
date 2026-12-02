# Streaming app handoff

Prime Link transports the two DJs' audio as PCM and produces one common mix.
TikTok, YouTube or OBS handles its own broadcast encoding. Prime Link does not
need a broadcast encoder for this path.

The current `/v1/audio/stream` and `/v1/audio/wav` endpoints are authenticated
loopback outputs inside the Prime. They establish the PCM handoff format, but
they are **not yet** a selectable audio input in OBS or a phone app. In
particular, the WAV endpoint's custom Bearer header and loopback binding make
it unsuitable as a direct URL on another device. Live WAV input in OBS Media
Source has not been verified.

For a normal DJ setup, the intended handoff is one common mix on a physical
master/record output. An audio interface then supplies that signal to OBS on
a computer or to a compatible phone capture setup. The external app sends
the broadcast to its platform. This keeps DJ collaboration on the two Prime
devices independent of whether either performer broadcasts.

The next hardware integration is to route the remote contribution into a
monitorable/output path without feedback into the captured local PCM. That
requires a reversible JP24 listening test, explicit gain/limiter controls,
and confirmation of the correct output channel pair. Until this is tested,
the common PCM remains available only to the local software consumer.
