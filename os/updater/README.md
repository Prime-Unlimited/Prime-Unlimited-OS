# prime-os-updater

The OS updater listens on `127.0.0.1:8100` and installs signed `restart: none`
packages into alternating slots under `/data/prime-unlimited/os`. Stable packages
contain the target-specific runtime broker and updater. When a signed package ships
a newer updater, the process re-executes it from the active slot and promotes that
verified binary to `/data/prime-unlimited/bin/prime-os-updater`, so it survives the
next device boot.

The embedded `UpdateNotice.qml` provides the compact guided update dialog used on
both JC11S and JP24. It shows availability, explicit confirmation, installation
phases, progress, completion, and errors without restarting Engine.

It does not restart Engine, edit `LD_PRELOAD`, or accept `restart: engine` or `lib/` payloads. Those return `restart required` and are not extracted.

The process token is `/data/prime-unlimited/os/auth.token`. It is not the modloader token. `GET /api/v1/status` and `GET /api/v1/notes` are open. `POST /api/v1/check`, `/install`, `/later`, and `/restart-accept` need `Authorization: Bearer`.

Manifest fetches are limited to the Prime-Unlimited-OS GitHub raw and release-asset prefixes unless a test sets `allowURL`. Tests sign with an ephemeral key. The production public key id is `prime-unlimited-os-1` and lives outside this repository.

```sh
GO=/home/pi/.local/go/bin/go ./build.sh
```

Binaries land in `build/jc11s` and `build/jp24`. Do not run this binary against the lab Prime from this tree.
