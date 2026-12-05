# JP24 Engine OS 5.4.0 mod compatibility, 2026-12-05

The JP24 runtime reports `JP24 / aarch64 / gnu / Engine OS 5.4.0`. The owner confirmed that Prime Clock's display and controls and Splash Manager's display and controls work on the device. This is the live acceptance required by `ENGINE_OS_5_4_UPDATE_PLAN_2026-12-03.md` for those two mods.

The prior immutable releases stay restricted to Engine OS 5.3.0. Prime Clock 0.1.3 and Splash Manager 1.1.4 are new JP24-only release candidates with the same program behavior and updated platform metadata for 5.3.0 and 5.4.0. The catalog pipeline must publish new immutable assets and sign the resulting entries. The JC11S packages and catalog are unchanged.

USB Copy 0.1.4 remains restricted to JP24 Engine OS 5.3.0. The owner separately confirmed a successful import on the JP24 with Engine OS 5.4.0. The current installed runtime reports `native-status.enabled=false`, because its packaged start script does not enable live import and its exact Engine binary table lacks JP24 5.4.0. The observed 5.4.0 Engine SHA-256 is `15962b58e8772b8f664dde1a532af54a627a4711b3a6802e1d5481dd11494903`. Revision 34 adds this exact profile and enables live import only on JP24 5.4.0. USB Copy 0.1.7 is the new JP24-only package candidate; the existing JC11S 0.1.5 and 0.1.6 development versions remain unchanged.
