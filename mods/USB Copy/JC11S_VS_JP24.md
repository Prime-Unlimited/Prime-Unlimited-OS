# USB Copy device paths: JC11S versus JP24

USB Copy uses the same signed capability (`media-import`), overlay contract and
shared worker logic on both devices. Device admission is nevertheless exact:
an artifact and runtime profile for one model is never treated as compatible
with the other.

| Boundary | JC11S / Prime 4+ | JP24 / Prime 4 G2 |
| --- | --- | --- |
| Published app line | 0.1.6 development | 0.1.4 ready, unchanged |
| Verified Engine OS | 5.4.0 | 5.3.0 |
| CPU / ABI | ARMv7 / `gnueabihf` | AArch64 / `gnu` |
| Service binary | `usb-copy-service-armhf` | `usb-copy-service-aarch64` |
| Internal media topology | USB-attached internal bridge `3-1.4` | platform SATA (`ataN`) |
| Removable source topology | external USB branch, tested at `3-1.5` | USB; SD also appears behind USB |
| Import mode | live native registration, no Engine restart | live native registration, no Engine restart |
| Exact Engine binary gate | JC11S 5.4.0 SHA profile | JP24 5.3.0 SHA profile |
| Database special case | sibling `../Sessions/...` rows are excluded from library duplicate matching | no change to existing JP24 behavior |

The JC11S internal disk must not be classified as removable merely because its
kernel path contains USB. Recognition requires the exact model and internal
bridge topology; unknown USB paths remain ineligible as destinations.

JC11S Engine databases can contain recording rows below `../Sessions/...`.
Those rows refer to a sibling of `Engine Library`, so they are intentionally
ignored for import duplicate matching. This exception is narrow: absolute
paths, other parent-directory paths and malformed paths still fail closed.

The runtime owns mount discovery, destination identity, job admission and
native registration. Package QML receives opaque IDs and cannot supply paths,
commands or SQL. A failed or revoked capability blocks only USB Copy and does
not alter Runtime Broker, OS Updater or unrelated mods.

Release isolation is deliberate. Version 0.1.6 contains only `jc11s.zip` and a
JC11S target in `mod.json`. It does not publish `jp24.zip`; therefore the
existing JP24 0.1.4 release asset, catalog entry and executable remain byte-for-
byte unchanged. A future JP24 revision may be published separately, but this
JC11S validation is not authorization to rebuild it.
