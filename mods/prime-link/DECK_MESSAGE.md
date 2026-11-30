# Deck status message v1

The future local Prime Link service receives snapshots from the trusted QML
adapter. The current overlay only displays them; it does not transmit. The
`src/peer` Go package validates this message before a peer consumes it. The
transport must authenticate peers before decoding and explicitly reset the
sequence gate when a new authenticated session begins.

```json
{
  "version": 1,
  "type": "deck_status",
  "sessionEpoch": "random-session-id",
  "sequence": 1,
  "sentMonotonicMs": 123456,
  "decks": [{
    "deck": 1,
    "title": "Example",
    "artist": "Artist",
    "bpm": 128.0,
    "position": 42.5,
    "length": 300.0,
    "playState": "playing"
  }]
}
```

The decoder caps messages at 4096 bytes, decks at four and labels at 256 UTF-8
bytes; it rejects duplicate deck numbers, extra fields, malformed values and
trailing JSON. Null numeric/state values mean unavailable. Position/length
units and Engine play-state values remain unverified. This schema carries no
remote-control command. Media transport and authorization require separate
protocols.

The direct transport in `src/peer/transport.go` sends this JSON as a
two-byte-length-prefixed frame over mutual TLS 1.3. Both peers pin the exact
SHA-256 certificate fingerprint exchanged during a separate authenticated
pairing step. Local tests exercise IPv4 and IPv6 loopback and reject a wrong
server pin. Direct TCP still requires a reachable address; NAT traversal,
signaling and relay fallback are not implemented.

`LocalBridge` is the intended adapter between QML and the peer transport. It
accepts `{"decks":[...]}` on a loopback-only HTTP handler when the request
carries a distinct 256-bit scoped token. The bridge generates a random session
epoch and monotonic sequence numbers; QML cannot choose these fields. The
trusted Modloader must provision the scoped token and service lifecycle before
this handler can be enabled on hardware. It must never expose the Modloader's
root mutation token to package QML.

The Dev.3 JP24 package contains a managed ARM64 daemon that binds only
`127.0.0.1:8788`. A temporary hardware smoke test sent a deck snapshot to
that daemon and read it back with a test token; the unauthenticated POST was
rejected. The daemon is not yet connected to the direct peer transport and
the combined Modloader capability/OverlayHost package has not been installed.
