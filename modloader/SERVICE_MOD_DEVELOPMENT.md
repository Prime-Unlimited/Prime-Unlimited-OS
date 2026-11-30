# Managed native service mods

A service declaration in a verified schema-v2 catalog permits one native ELF
binary and a bounded runtime capability. Current capabilities are
`splash-image`, `media-import`, `capture-meter`, `deck-telemetry`, and
`deck-audio`.
`capture-meter` copies
the sibling `libprime-analyzer-tap.so` from the verified package into
`/data/prime-unlimited/lib/` and inserts only that library into the existing
Engine `LD_PRELOAD` line, on the same inode, without removing other libraries
and without restarting Engine. The service process publishes levels on
loopback. `deck-telemetry` exposes only a scoped token for a local deck
snapshot bridge to the matching trusted overlay. Its managed service sandbox
permits IPv4 and IPv6 sockets; it does not grant sound-device access or Engine
mixer control. `media-import` exposes opaque USB insertion
events, internal destination summaries, and a bounded USB import preparation
flow to the trusted OverlayHost. Preparation reads audio tags, artwork and
playlists in the runtime process and stores a short-lived private preview;
copying files and writing the Engine database are still withheld until the
native Engine transaction is verified. Neither package metadata nor a mod
script can grant service privileges.

```json
"service": {
  "binary": "example/bin/server-aarch64",
  "sha256": "<SHA-256 of the uncompressed native executable>",
  "capability": "splash-image"
}
```

## Installation and lifecycle

Installation verifies the cached ZIP and staged native digest and architecture,
then records the signed service declaration in the private registry. The package
remains disabled. Enabling starts a transient `pu-mod-<hash>.service` through
`systemd-run`; package shell scripts are not invoked. The root runtime copies
only the verified native executable to an immutable runtime directory in `/run`.

The unit uses `DynamicUser=yes`, an empty capability set, `NoNewPrivileges`,
a read-only system filesystem, private devices/tmp, bounded memory/tasks and
control-group termination. It is bound to the trusted runtime API unit. It is
never installed into a firmware partition or enabled independently at boot.
The runtime reconciles enabled services at startup and every five seconds.
Disable stops the service before committing registry changes. Uninstall stops
any residual unit before removing the disabled package. Safe mode, quarantine
and signed catalog revocation stop services and revoke their scoped credentials.
Three failed starts/crashes quarantine the service; recovery uses the existing
maintainer-authorized recovery endpoint. Any number of service mods may be
enabled together. Each keeps its own unit, tokens and TLS material.

This requires a systemd system manager supporting DynamicUser, Type=exec,
StandardInput=file, BindsTo and the listed sandbox properties (systemd 240+
with the corresponding kernel facilities). Unsupported provisioning fails
closed and returns an error. This support has not been verified on JC11S/JP24
hardware; a Linux unit test is not evidence of device/systemd compatibility.

## Credentials and file access

The runtime generates distinct 256-bit web and broker tokens. It passes them
and the device TLS key to the service as JSON on stdin using a root-private
file, never command-line arguments, environment variables or the mod API token.
The service cannot read the private registry, credential files or mutation token.

The service sends GET/POST to `http://127.0.0.1:8098/api/v1/service-splash`
with its broker token. The runtime checks the enabled installed version against
the current trusted compatible catalog and rejects safe-mode/quarantined mods.
POST requires image/png, at most 10 MiB, full PNG decoding and at most 16 MP.
It atomically writes only `/data/prime-unlimited/ui/splash/SplashScreen.png`.
The service has no general filesystem write capability.

## Browser access

The managed Splash Manager serves HTTPS on port 8443. Its web token authorizes
browser upload/preview, but cannot authorize runtime mutations or broker writes.
The authenticated `POST /api/v1/service-access` endpoint returns a six-digit, single-use pairing
code, LAN URLs and SHA-256 certificate fingerprint to the trusted Modloader UI.
Codes expire after two minutes and lock after five incorrect attempts.
The service exchanges the code at its scoped `/api/v1/service-pair` endpoint;
the browser receives the 256-bit web token automatically over HTTPS.
The WEB ACCESS dialog displays those values on the device, so SSH is not needed
for routine browser use. The browser must verify the displayed fingerprint
before accepting the self-signed certificate. Credentials are revoked at stop;
the root-private device certificate persists until explicitly rotated.

Persistent splash data and the device TLS identity are retained on uninstall.
Runtime executable copies and per-service credentials are removed on stop.

## Deck telemetry bridge

An enabled, signed service with capability `deck-telemetry` may receive its
existing scoped broker token through the trusted OverlayHost. The host fetches
`GET /api/v1/overlay-bridge/<mod-id>` with the root UI credential and assigns
only the returned broker token to an overlay that declares `bridgeToken`.
The runtime requires the matching enabled overlay and signed service record,
and refuses access in Safe Mode or quarantine. It sends `Cache-Control:
no-store`. The package QML never receives the root mutation token.

The Prime Link native service binds `127.0.0.1:8788` and requires this token
for bounded deck snapshots. The direct peer transport and audio path are
separate. This capability's source tests and a standalone service smoke test
on JP24 are not a complete managed-service installation test.

## Prime Link output-ring access

`deck-audio` includes the deck overlay token and IPv4/IPv6 service sockets,
then adds one narrowly scoped audio permission. The root runtime exposes a
local Unix socket under `/run/prime-unlimited-mod-services`. A matching
enabled, catalog-approved, non-quarantined service sends its 256-bit broker
token and receives one read-only descriptor for the root-owned JP24 playback
ring via `SCM_RIGHTS`. The broker rejects unsafe ring ownership, permissions,
size and symlinks. `deck-telemetry` alone cannot request this descriptor.
No audio device or mixer write permission is added to the dynamic service.
The broker and client passed isolated JP24 tests; the updated runtime and
output tap have not been deployed together.
