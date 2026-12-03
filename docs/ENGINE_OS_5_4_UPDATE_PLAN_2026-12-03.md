# Engine OS 5.4.0 update plan (JC11S and JP24)

This document records the supported Prime Unlimited preparation for an Engine OS 5.4.0 update. It does not contain private keys or authorize flashing a device. Denon's updater remains solely responsible for the Engine OS image; Prime Unlimited OS does not modify OFW, the bootloader, or protected partitions.

## Compatibility boundary

- Prime Unlimited OS 0.1.3 adds Engine `5.4.0` to its signed compatibility manifest. Its payload remains the model-specific runtime broker and declares `restart: none`.
- Modloader r24 is an intentional compatibility bridge. It teaches the installed updater the new launcher/version-detector paths but does not ship those paths yet.
- Modloader r25 ships the shared Engine version detector for both JC11S and JP24. JC11S additionally receives its firmware-launcher refresh helpers.
- JP24/G2 keeps its hardware-proven UI hook, SSH bootstrap, launcher customizations, runtime preload order, catalogs, registry, and user data.
- Existing 5.3.0 devices remain supported. The detector passes the actual installed Engine version to the Runtime API and OS updater; it does not guess when installed by r25.

## Required order on JP24/G2

Perform these steps while Engine 5.3.0 is still installed:

1. Confirm the accepted baseline in [JP24_HARDWARE_MIGRATION_2026-12-03.md](JP24_HARDWARE_MIGRATION_2026-12-03.md): Prime Unlimited OS 0.1.2, Modloader r23, runtime broker and OS updater active, and no failed units.
2. Install Modloader r24 through the signed self-update channel. Verify that the device reports r24 and all existing services remain active.
3. Install Modloader r25 through the signed self-update channel. Verify `/data/prime-unlimited/bin/detect-engine-version.sh` exists and reports `5.3.0`.
4. Install Prime Unlimited OS 0.1.3 through the signed OS channel. This updates only the broker slot and must not require an Engine restart.
5. Re-run the JP24 verification and preserve the existing root-only migration backup. Do not upload that backup because it may contain local credentials.
6. Only after the above checks pass, install the official Denon Engine OS 5.4.0 image using Denon's normal update path.

Do not skip directly from r23 to r25. The r23 updater does not allow the detector path; r24 exists specifically to extend that allowlist safely.

## Post-update acceptance on JP24/G2

After the device returns on 5.4.0, record and verify:

- `/tmp/com.denondj.engine.version` and the shared detector both report `5.4.0`.
- Engine, independent SSH, Modloader API/updater, OS updater, runtime broker, and enabled Mod services start automatically.
- Engine maps `libprime-runtime.so.1` before the preserved `libprime-ui-hook.so`, once each, and does not map `libprime-pcm-live.so`.
- The preserved JP24 splash hook and local launcher/DJ-EEG customizations still work.
- Playback, physical controls, LEDs, Control Center, Modloader tile, Splash Manager and web UI, and Prime Clock work normally.
- No recurring preload reconciliation error, failed systemd unit, or service-wide failure caused by one capability is present.
- The OS updater reports model `JP24`, architecture `aarch64`, ABI `gnu`, firmware `5.4.0`, and OS 0.1.3 without a pending restart.

Prime Clock and Splash Manager may receive new immutable JP24 catalog releases declaring 5.3.0/5.4.0 compatibility after this live acceptance. Do not rewrite an existing release's compatibility metadata.

JP24 USB Copy remains pinned to Engine 5.3.0 until the 5.4.0 Engine binary SHA-256 is recorded and the complete import flow is tested on JP24. The JC11S USB Copy release is independent and must not be changed by JP24 work.

## JC11S

JC11S already has the launcher-preserving 5.4.0 path and shared version detection. Its normal acceptance remains: runtime and UI hook loaded once in the correct order, runtime broker healthy, Audio Analyzer/Clock/Splash Manager active, USB insertion detected without an Engine restart, and a real USB Copy import completing successfully.

## Rollback boundary

Prime Unlimited rollback may restore its own Modloader or broker slots. It must not attempt to downgrade Engine OS, overwrite Denon's firmware launcher with a stock repository copy, remove a preserved JP24 UI hook, reinstall the legacy PCM interposer, or touch OFW/bootloader partitions. If the JP24 UI hook or local launcher differs after 5.4.0, stop and compare against the device backup before making any write.
