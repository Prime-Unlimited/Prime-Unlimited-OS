# JP24 hardware migration, 2026-12-03

This is the hardware record for the PRIME 4 G2 at `192.168.178.153`. It supplements [JP24_CURRENT_STATE_HANDOFF.md](JP24_CURRENT_STATE_HANDOFF.md). It contains no private keys, bearer tokens, or music data. The user authorized installation and one Engine restart, then separately authorized the full device reboot.

## Source and release identity

- Source branch: `feat/prime-unlimited-mod-loader`, inspected at `0eebd41628236e6af69e30d99383537074a611da`. Bluecy's migration commit `54d7163` is an ancestor.
- Migration-specific changes are on `codex/jp24-hardware-migration-20261203`: preserve the newer, hardware-proven UI hook when its expected SHA-256 matches; atomically replace running Modloader binaries and scripts; update the existing Engine launcher without removing its local customizations; refresh stale launcher bind mounts by comparing device and inode.
- Official Modloader JP24 release: `modloader-v0.2.0-r23`, ZIP SHA-256 `1f0a761548a2f246db5bea3aadd91bfeb7dcdc559ade30f8399415c74b4800ff`, 7,305,658 bytes. This matches the published GitHub asset digest and signed manifest.
- Official OS Stable package: `0.1.2`, JP24 ZIP SHA-256 `2979b2ec0c5578f5189ad05c3bfd66b3dda1efa031815efeb0a00bfc34adc3fa`. Its signed manifest pins `JP24 / aarch64 / gnu / Engine 5.3.0`, `restart: none`, and broker SHA-256 `26f4b424c04f344d779fd3e1bcf0d416248747fd0953a936f7c639f8d6d74a57`.
- Both detached Ed25519 manifests were verified locally against the repository's public trust roots (`prime-unlimited-2026-1` for Modloader; `prime-unlimited-os-1` for OS). No signing key was used.
- AArch64 components built for this migration: central runtime SHA-256 `3bb2581573594ed8b775202634325d3cfcbdbbb865d52e96f071eec7690a7c03`; OS updater SHA-256 `334968bbce636b04f9d4a7b5ffbc308f3765e0167a6226eb523462b346d3720f`; source UI hook SHA-256 `4e66fb39c2dab4e948f996988d852cf295a70f1f5d2a711a147658228a4ad39b`. All were identified as Linux ELF64/AArch64. The source UI hook was deliberately **not** installed.
- Device migration tarball SHA-256 `756c6b11b993c4f4c6a9d2f7b4f9d787433cb5dbd2bc86947109ba41def494cf`. The on-device copy matched this hash before extraction.

## Before migration

Read-only inventory at 2026-12-03 18:26 UTC, boot ID `7b5cb9f4-c500-415a-9259-3324f4994ea2`:

| Item | Observed state |
| --- | --- |
| Device and firmware | `JP24`, `aarch64`, Engine `5.3.0` from `/usr/Engine/Scripts/publish_manifest.yml` |
| Prime Unlimited OS | `0.0.1` |
| Modloader | `0.2.0-r21` |
| Active services | Engine, independent SSH on port 2222, Modloader API, Modloader updater |
| Missing services | OS updater and runtime broker |
| Existing UI hook | `c0b1f93e1e8f760fe9cc8e782a2df9920579daf2f1f331d5e5fcd6b1a9d22c5c`, 16,368 bytes, with `splash_visit` symbols |
| Existing SSH bootstrap | `/data/prime4-mod/boot-activate.sh`, SHA-256 `8f26fb2ec5d1f4264686f97b6f41746cff14eb3459b708af4dbd334f710fab3d` |
| Mod registry | Prime Clock 0.1.2 disabled; Splash Manager 1.1.3 enabled; USB Copy 0.1.4-dev.1 and 0.1.4 enabled |
| Safety state | `safeMode: false`, empty `mods` map |
| Modloader updater | Old r21 process had a GitHub manifest timeout. The later check succeeded. |

The Engine launcher was already a bind-mounted local wrapper. It includes a local DJ-EEG server launch and an existing UI-hook preload. Regenerating it from the repository's stock launcher would have removed that customization. The migration instead changed only the exact preload token and retained the rest of the script.

## Backup and installation

Before writing production files, a root-only (`0600`) archive was created on the device at `/data/prime-unlimited-migration-backup-20261203.tar.gz`. SHA-256: `ee007d6fcacac705a7411ce3d829a4d54f77304f1f3d065379a561465e254cd6`; size: 21,961,539 bytes. It covers the affected Prime Unlimited `bin`, `lib`, `ui`, `catalog`, `trust`, `auth`, `registry`, `safety`, `updater`, and `activation` directories plus `/data/prime4-mod`. It remains on the device; it may contain local credentials and must not be uploaded or committed.

The migration archive and signed OS files were uploaded to `/tmp`, SHA-256 checked on the device, and extracted only under `/tmp/pu-migrate-r23`. The installer ran with `PRESERVE_EXISTING_UI_HOOK=1` and `EXPECTED_UI_HOOK_SHA256=c0b1f93e1e8f760fe9cc8e782a2df9920579daf2f1f331d5e5fcd6b1a9d22c5c`; it exited 0. The installed UI-hook hash remained unchanged. The new launcher source and both bind-mounted targets had matching device/inode pairs after activation. The existing SSH bootstrap hash remained unchanged.

The OS Stable manifest, signature, and JP24 package were copied into `/data/prime-unlimited/os/incoming/` with mode `0600`. The OS updater's `-bootstrap-only` path verified the signed manifest, model, architecture, ABI, firmware, package size, archive SHA-256, and broker SHA-256, then committed slot `a`. It exited 0. The broker at `/data/prime-unlimited/os/slots/a/bin/prime-runtime-broker` matched the signed broker SHA-256 above. The OS updater and broker were started, then the Modloader API, Modloader updater, and Engine were restarted once to load the new files. SSH remained reachable.

## Tests and live verification

- Five JP24 activation contract tests: passed.
- Shell syntax and `git diff --check`: passed.
- Modloader updater Go suite: passed.
- OS updater Go suite: passed when loopback test ports were allowed. The first sandboxed run failed solely because local port binding was blocked; the unrestricted repeat passed.
- JP24 UI hook, runtime library, OS updater, and official Modloader binaries: ELF64/AArch64 confirmed.
- `verify-device.sh`: exit 0 after the Engine restart.
- Post-install versions: Prime Unlimited OS `0.1.2`; Modloader `0.2.0-r23`.
- OS updater status: installed/available `0.1.2`, Stable, no update, no error, no pending restart.
- Modloader updater status: installed/available `0.2.0-r23`, no update, rollback available.
- Catalog API: schema v2, `prime-unlimited-jp24`, official key ID, `catalogStatus: valid`, `catalogTrust: verified`.
- Engine PID `2152` loaded `libprime-runtime.so.1` before the preserved `libprime-ui-hook.so`, once each by unique mapped path. No `libprime-pcm-live.so` was mapped. The hook log recorded SplashScreen replacement, full-screen stretch, version label, Control Center patch, About patch, and overlay injection.
- Engine, independent SSH, Modloader API, Modloader updater, OS updater, runtime broker, and two managed Mod services were active. No failed systemd units or error-level Engine/API journal entries were observed.
- `/run/prime-unlimited` was mode `0755`; `broker.sock` mode `0666`; `runtime.sock` mode `0660`. Safety state remained clear. Existing splash image was unchanged.

## Full device reboot and first-boot acceptance

After separate user approval, `systemctl reboot` closed the SSH session as expected. The first read-only check after the device returned recorded boot ID `1113d94c-969a-4201-857b-dfc30495f19f`, different from the pre-reboot ID. No manual service repair preceded this check.

- Engine, independent SSH, Modloader API, Modloader updater, OS updater, and runtime broker all started automatically. Two managed Mod services also started. There were no failed systemd units.
- OS `0.1.2` remained in active slot `a`; Modloader remained `0.2.0-r23`. Safety state remained clear.
- Engine PID `989` loaded only the central runtime and preserved UI hook, in that order. The broker still matched signed SHA-256 `26f4b424c04f344d779fd3e1bcf0d416248747fd0953a936f7c639f8d6d74a57`; the UI hook retained SHA-256 `c0b1f93e1e8f760fe9cc8e782a2df9920579daf2f1f331d5e5fcd6b1a9d22c5c`.
- The complete JP24 `verify-device.sh` was copied to `/tmp` again (the reboot cleared `/tmp`) and exited `0` on the new boot.
- The Modloader API reported the verified official JP24 catalog; the Modloader updater reported installed/available r23. The OS updater initially reported `offline: true` because its startup check ran before WLAN was ready. A read-only authenticated `/api/v1/check` after WLAN came up reported installed/available `0.1.2`, `offline: false`, no update, no error, and no restart pending. The token stayed on the device and was not logged.
- The owner confirmed that the visible UI and Control Center, splash image, playback, physical controls, and LEDs all work after the reboot.

End-to-end install/update/disable/uninstall/rollback of a test Mod and the Splash Manager web UI were not exercised in this migration. The existing managed services remained active; the installed Mods and user data were not altered for a destructive lifecycle test.
