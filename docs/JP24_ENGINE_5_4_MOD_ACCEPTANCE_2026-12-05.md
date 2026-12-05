# JP24 Engine OS 5.4.0 mod compatibility, 2026-12-05

The JP24 runtime reports `JP24 / aarch64 / gnu / Engine OS 5.4.0`. The owner confirmed that Prime Clock's display and controls and Splash Manager's display and controls work on the device. This is the live acceptance required by `ENGINE_OS_5_4_UPDATE_PLAN_2026-12-03.md` for those two mods.

The prior immutable releases stay restricted to Engine OS 5.3.0. Prime Clock 0.1.3 and Splash Manager 1.1.4 are new JP24-only releases with the same program behavior and updated platform metadata for 5.3.0 and 5.4.0. Their new assets and catalog entries were signed through the existing pipeline. The JC11S packages and catalog are unchanged.

USB Copy 0.1.4 remains restricted to JP24 Engine OS 5.3.0. The owner separately confirmed a successful import on the JP24 with Engine OS 5.4.0. Before r34, the installed runtime reported `native-status.enabled=false`: its packaged start script did not enable live import and its exact Engine binary table lacked JP24 5.4.0. The observed 5.4.0 Engine SHA-256 is `15962b58e8772b8f664dde1a532af54a627a4711b3a6802e1d5481dd11494903`. Revision 34 adds this exact profile and enables live import only on JP24 5.4.0. USB Copy 0.1.7 is the new JP24-only release; the existing JC11S 0.1.5 and 0.1.6 development versions remain unchanged.

## Signed release and on-device result

- Modloader `0.2.0-r34` was published through the existing tagged build and protected Ed25519 manifest workflow. The JP24 ZIP is release asset `836385058`, 7,322,742 bytes, SHA-256 `2a5547bdbe6a8414b3b1e846916d5593bdf52e9790c4aa77d7cf123330369581`. The detached manifest signature verified against `prime-unlimited-2026-1`.
- The signed JP24 catalog contains Prime Clock `0.1.3`, Remote Touch FX `0.2.3`, Splash Manager `1.1.4`, and USB Copy `0.1.7`, all with Engine OS 5.4.0 compatibility. Its detached signature verified against the same trust root.
- The regular JP24 updater installed r34 from r31 and then reported installed/available r34 with no update error. The Engine PID and UI hook SHA-256 stayed unchanged during this update.
- The new Clock, Splash Manager, and USB Copy ZIPs passed device cache, stage, and inspect checks. Clock was updated and enabled. Splash Manager and USB Copy were each disabled, updated, and re-enabled through authenticated lifecycle calls. The Modloader API then reported all four catalog entries compatible, installed at the advertised version, and with no pending update. The native USB import endpoint reported `enabled=true`.
- Engine, independent SSH, Modloader API and updater, and runtime broker remained active. A fresh end-to-end import after r34 was not performed in this deployment; the owner had confirmed a successful 5.4.0 import beforehand.
