# Prime Link deck telemetry spike

`src/ui/DeckTelemetry.qml` is a read-only overlay prototype for the JP24
Engine QML context. It displays active deck title, artist, BPM, raw position
and play state, and holds a bounded snapshot with length for a future local
Prime Link service. It does not send data, control decks or touch audio.

Property names were observed in the JP24 Engine binary and
`/GUI/Decks/ActiveDecks` in the saved `EmbeddedMain.qml`. A reversible JP24
trial confirmed that the overlay renders on-screen. The translator values still
need a live deck check before catalog approval. Missing fields remain empty or null.
Position and play-state values are shown raw until their units and enum values
are verified on the device.

The package scripts follow the Prime Clock overlay layout. Build with
`python3 scripts/package.py --target jp24 --output dist`, then run
`python3 scripts/validate_package.py dist/prime-link-v0.1.0-dev.2-jp24.zip --target jp24`.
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
The Modloader does not yet provision the token or start a Prime Link service,
so the bridge is not active on the device. NAT traversal, relay
fallback, audio capture and mixer input remain separate integration work.
