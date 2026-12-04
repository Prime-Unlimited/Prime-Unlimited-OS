# Remote Touch FX

Remote Touch FX exposes the PRIME Touch FX surface to a paired Android phone on
the same LAN. The PRIME Control Center panel starts a five-minute, six-digit
pairing window. The Android app discovers the service by UDP broadcast, pairs
once, and opens the controller in forced landscape mode.

Version 0.1.0 is a hardware-inspection MVP. Discovery, pairing, the controller,
command transport, and QML interface introspection are implemented. Engine FX
mutation intentionally remains fail-closed until the actual
`TouchFxViewInterface` properties have been recorded on Engine OS 5.4.0.

Ports: UDP 9138 discovery, TCP 9139 controller/API. Traffic remains in the
local network. No cloud account is used.
