# OS update

Deck button for JC11S and JP24. It asks the signed OS updater on `127.0.0.1:8100` to check the stable channel. When a newer signed package is available, the updater opens the existing update dialog. This mod does not download a package, does not install one, and does not skip a signature check.

The button reads the token from the updater-published `UpdateNotice.qml` on the device when it is pressed. The token is not part of this package.
