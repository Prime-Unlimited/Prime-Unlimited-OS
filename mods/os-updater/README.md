# OS update

Deck button for JC11S and JP24. OS 0.1.3 does not ship the update dialog, so this mod includes it.

The button asks the signed OS updater on `127.0.0.1:8100` to check the stable channel, then opens the dialog from this package. Install, Later, and Close call the updater. The updater downloads and verifies the signed package. This mod does not embed an OS package and does not skip a signature check.

The button reads the device token from the updater-published `UpdateNotice.qml` when it is pressed. The token is not part of this package.
