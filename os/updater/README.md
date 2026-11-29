# prime-os-updater

Phase 1 OS updater. It listens on `127.0.0.1:8100` and installs only `restart: none` packages under `/data/prime-unlimited/os` plus `os-version` and `os-version.qml`.

It does not restart Engine, edit `LD_PRELOAD`, or accept `restart: engine` or `lib/` payloads. Those return `restart required` and are not extracted.

The process token is `/data/prime-unlimited/os/auth.token`. It is not the modloader token. `GET /api/v1/status` and `GET /api/v1/notes` are open. `POST /api/v1/check`, `/install`, `/later`, and `/restart-accept` need `Authorization: Bearer`.

Manifest fetches are limited to the Prime-Unlimited-OS GitHub raw and release-asset prefixes unless a test sets `allowURL`. Tests sign with an ephemeral key. The production public key id is `prime-unlimited-os-1` and lives outside this repository.

```sh
GO=/home/pi/.local/go/bin/go ./build.sh
```

Binaries land in `build/jc11s` and `build/jp24`. Do not run this binary against the lab Prime from this tree.
