# Remote Touch FX

Remote Touch FX exposes the PRIME Touch FX surface to a paired Android phone on
the same LAN. The PRIME Control Center panel starts a five-minute, six-digit
pairing window. The Android app discovers the service by UDP broadcast, pairs
once, and opens the controller in forced landscape mode.

Version 0.1.2 uses the `TouchFxViewInterface` verified on Engine OS 5.4.0.
Effect selection, channel assignment, latch, XY touch and the first effect
parameter are forwarded to the native Engine interface. The PRIME panel polls
the local service and replaces the pairing code with an explicit confirmation
as soon as an Android client has paired successfully.

Effect selection resolves the visible effect position through Engine's
`fxList` before calling `selectEffect`; list positions are not native effect
IDs on Engine OS 5.4.0.

Ports: UDP 9138 discovery, TCP 9139 controller/API. Traffic remains in the
local network. No cloud account is used.
