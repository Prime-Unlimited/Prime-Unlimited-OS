# JP24 Engine OS 5.4.0 mod compatibility, 2026-12-05

The JP24 runtime reports `JP24 / aarch64 / gnu / Engine OS 5.4.0`. The owner confirmed that Prime Clock's display and controls and Splash Manager's display and controls work on the device. This is the live acceptance required by `ENGINE_OS_5_4_UPDATE_PLAN_2026-12-03.md` for those two mods.

The prior immutable releases stay restricted to Engine OS 5.3.0. Prime Clock 0.1.3 and Splash Manager 1.1.4 are new JP24-only release candidates with the same program behavior and updated platform metadata for 5.3.0 and 5.4.0. The catalog pipeline must publish new immutable assets and sign the resulting entries. The JC11S packages and catalog are unchanged.

USB Copy 0.1.4 remains restricted to JP24 Engine OS 5.3.0. The JP24 5.4.0 Engine binary SHA-256 was recorded locally for investigation, but the live import implementation still accepts only the JP24 5.3.0 Engine profile. A new JP24 5.4.0 USB Copy release requires a compatible runtime, an exact Engine binary gate, and a complete live import test on hardware. Catalog metadata alone cannot enable that path.
