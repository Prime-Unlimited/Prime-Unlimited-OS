# Independent Modloader self-updater

The updater is a separate static service on `127.0.0.1:8099`. It remains
running while the Modloader runtime on port 8098 is replaced, verifies the
new runtime's health, and restores its private backup on failure. Its package
allowlist contains only the two binaries, their start scripts, the two QML
templates and `VERSION.json`. Mods, registry, settings, catalogs, trust keys,
Engine hooks and hardware bootstraps cannot occur in an accepted bundle.

Build both device binaries with `./build.sh`. Reproducible release bundles are
created by `package.py` and `.github/workflows/modloader-self-update.yml`.
The published bundle is not trusted until its immutable GitHub asset ID, size
and SHA-256 are written into `modloader/update/manifest.json` and those exact
manifest bytes are signed by the existing offline Ed25519 catalog key.

Endpoints:

- `GET /api/v1/status` – installed/available version and revision.
- `POST /api/v1/check` – authenticated manual manifest refresh.
- `POST /api/v1/update` – authenticated verified update.
- `POST /api/v1/rollback` – authenticated restore of the retained version.

The service checks automatically at startup. Mutation endpoints use the same
device-owned bearer token as the main runtime; it is never stored in GitHub.

Current signed channel: Modloader `0.2.0` revision `34`. Revision 34 enables the
JP24 5.4.0 live USB import path only for the exact verified Engine binary
SHA-256 and an approved enabled media-import Mod. The existing firmware and
architecture checks still reject all other profiles. Revision 32 removes the
Publish action immediately after a successful workflow and permanently treats
an identical ready artifact as published; a newer development revision restores
the action. Revision 33 also makes newer ready releases override stale older
development catalog entries. Revision 31 added the JP24 updater allowlist bridge described below.
Revision 8 extended
the signed update and rollback boundary to the QRC-backed Control Center tile.
The manifest pins the
immutable GitHub assets for JC11S and JP24 by asset ID, byte size and SHA-256.
Earlier r1/r2 build-validation releases are not referenced by a signed manifest
and therefore cannot be installed by the updater.

JP24 compatibility note: r24 introduced three new allowlisted launcher-helper
paths. Older r23 updaters reject r25-r30 JP24 bundles because of the new
`bin/detect-engine-version.sh` entry. After the signed r24 bridge, the r24
updater rejects those same JP24 bundles as incomplete: they omit the two
JC11S-only helper paths that its global allowlist requires. Revision 31 is the
repair release candidate. Its JP24 bundle includes both paths as scripts that
exit without changing launchers; its JC11S bundle carries the real helpers.
The release workflow checks both target bundles against the exact inherited
allowlist. Do not change the signed r30 manifest to point at a different ZIP.
Publish a new signed r31 manifest only after the r31 release artifacts pass
the reproducibility and allowlist checks. A device still on r23 first needs
the signed r24 bridge manifest, then can install signed r31 from the current
channel. The bridge manifest is preserved in commit `38e28bd`.

Revision 8 is the compatibility bridge for QRC-backed Control Center updates.
The revision 7 updater accepts exactly seven archive entries, so r8 embeds the
canonical, 1156-byte-slot-checked `ControlCenterTab.qml` in the signed updater
binary. On first r8 start it backs up the installed patch under
`updater/backup/ui/patches/`, stages the replacement atomically, and removes the
regenerable Engine QML cache. Rollback restores the previous patch and clears
the cache again. Revision 9 and later include the now-allowlisted QML path as a
normal eighth bundle entry. The live QRC resource adopts a staged tile change
on the next controlled Engine/device restart; the updater never restarts Engine
during a set.

Revision 9 safely migrates catalog and trust directories created by early
installers from `0755` to `0700`, and their regular root-owned metadata files
from `0644` to `0600`. Symlinks, unexpected file types and wrong ownership are
rejected. The migration runs in the shared runtime before its automatic signed
catalog sync, so both JC11S and JP24 recover during the verified self-update
without changing installed mods, registry state, settings or trust material.
