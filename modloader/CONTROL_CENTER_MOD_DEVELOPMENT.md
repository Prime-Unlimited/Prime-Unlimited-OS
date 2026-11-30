# Control Center tiles for mods

Catalog schema v2 mods may request one Control Center tile. Prime Unlimited OS
owns placement and lifecycle; a mod cannot select or overwrite a slot.

```json
{
  "controlCenter": {
    "tile": "example/ui/tile.svg",
    "panel": "example/ui/Panel.qml"
  }
}
```

Both paths are relative paths inside the signed mod ZIP. `tile` accepts SVG,
PNG or JPEG and `panel` must be QML. Each file is limited to 2 MiB when it is
published by the runtime API. Symlinks, writable installed assets, traversal,
absolute paths and undeclared files are rejected.

The panel root must expose `signal closeRequested()`. Emitting it closes the
shared trusted panel loader. A panel must not create another Control Center
tile, load a second instance of itself or write Mod Loader state directly.
Mutations still go through the loopback API and its authorization boundary.

## Slot lifecycle

- Installation allocates the smallest free positive mod slot.
- Disabled mods keep their reservation but are not rendered.
- Re-enabling restores the same relative ordering.
- Updates keep the slot, including version changes.
- Uninstalling or updating away from a tile releases the slot.
- A newly installed tile receives the smallest released slot.
- The Prime Unlimited Mod Loader tile remains the fixed system entry before
  all mod slots.

The Control Center host polls the read-only tile endpoint and changes the Flow
only when the enabled tile set changes. Enable, disable, install, uninstall and
update therefore need no Engine restart.

## Failure isolation

Only installed, enabled and registry-valid mods are returned by
`GET /api/v1/control-center-tiles`. If any enabled declaration becomes unsafe,
the endpoint fails closed and the host removes mod tiles while retaining the
system recovery tile. A missing or undecodable image gets an ID fallback. A
panel load failure cannot replace the Mod Loader tile or other mod payloads.
