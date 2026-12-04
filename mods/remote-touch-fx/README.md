# Remote Touch FX

Remote Touch FX exposes the PRIME Touch FX surface to a paired Android phone on
the same LAN. The PRIME Control Center panel starts a five-minute, six-digit
pairing window. The Android app discovers the service by UDP broadcast, pairs
once, and opens the controller in forced landscape mode.

Version 0.1.5 uses the `TouchFxViewInterface` verified on Engine OS 5.4.0.
Effect selection, channel assignment, latch, XY touch and the first effect
parameter are forwarded to the native Engine interface. The PRIME panel polls
the local service and replaces the pairing code with an explicit confirmation
as soon as an Android client has paired successfully.

The remote bridge activates the native Touch FX surface before forwarding a
selection. This is required because Engine otherwise ignores `selectEffect`
while the on-device Touch FX page is hidden. The Control Center artwork is a
256 x 104 PNG at full tile size with transparent rounded corners. Releasing
the Android touch surface clears `touched`, resets X/Y to the neutral center,
and hides the Android pointer instead of preserving the previous position.
The Android top-to-bottom Y coordinate is inverted for Engine's bottom-to-top
Touch FX axis, so the visible HI and LO regions match the native effect.

Ports: UDP 9138 discovery, TCP 9139 controller/API. Traffic remains in the
local network. No cloud account is used.
