# Remote Touch FX

Remote Touch FX exposes the PRIME Touch FX surface to a paired Android phone on
the same LAN. The PRIME Control Center panel starts a five-minute, six-digit
pairing window. The Android app discovers the service by UDP broadcast, pairs
once, and opens the controller in forced landscape mode.

Version 0.2.0 uses the `TouchFxViewInterface` verified on Engine OS 5.4.0.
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

The PRIME panel offers separate QR codes for the Android APK published in the
GitHub release and for the controller's local HTTP address. The browser client
uses the same six-digit pairing flow and therefore works without installing an
app. The Android title-bar close button exits the app. If a saved pairing is
revoked or rejected, the app removes only that PRIME's saved token and returns
to discovery and pairing instead of remaining on a disconnected controller.

The Android launcher icon is built from `android/app-icon.svg`; the packaged
512 px PNG lives in the Android drawable resources. GitHub Actions builds the
APK and attaches it to the matching `remote-touch-fx-android-v*` release tag.

Ports: UDP 9138 discovery, TCP 9139 controller/API. Traffic remains in the
local network. No cloud account is used.

Version 0.2.3 also packages the same service and UI bridge for JP24/aarch64.
That target is deliberately development-only until its Engine 5.3/5.4 Touch FX
interface has been confirmed on JP24 hardware; publishing it does not imply a
hardware approval or change the verified JC11S path.

Version 0.2.4 hardens the Engine-side bridge for cold starts: authenticated
overlay discovery is supplied by Modloader r35, while the bridge remains
timer-active when visually hidden, retains asynchronous state requests and
serializes the native effect list into plain JSON values. The JP24 package
remains development-only until it has been confirmed on physical hardware.

Version 0.2.5 preserves the delayed surface-activation workaround but resolves
the selected UI position through the native `touchFx.fxList` before calling
`selectEffect`. This restores the native-ID behavior introduced in 0.1.2 and
prevents Engine from reconciling a temporary selection back to Filter Echo.

Version 0.2.6 verifies the selection through `loadedEffectName`. JC11S keeps
the native `fxList` call while JP24 automatically falls back to the numeric
position when its Engine build silently ignores the native value.
