# Capabilities

Eine zukünftige Mod legt `runtime.json` in das Paket. Der Modloader liest diese Datei beim Aktivieren und Deaktivieren. Er verzweigt nicht nach Mod-ID. Mods ohne diese Datei bleiben unverändert. Der Katalog v2 und die Registry bekommen kein neues Feld.

Die drei Aufrufe sind für jede Mod dieselben:

1. Discover liefert die Tabelle des Brokers.
2. Subscribe reserviert die genannten Capabilities und abonniert sie.
3. Release gibt die Reservierung wieder frei.

## runtime.json

Die Datei liegt im Installationsverzeichnis der Mod, Modus 0600, höchstens 4 KiB.

```json
{
  "abi": "1",
  "min": "1.1.0",
  "restart": "none",
  "optional": false,
  "capabilities": [
    {"id": "midi.observe", "mode": "shared"},
    {"id": "hw.controls", "mode": "shared"}
  ]
}
```

`mode` ist `shared` oder `exclusive`. Eine exclusive Capability kann nicht shared angefragt werden. `restart` ist `none` oder `engine`. Der Modloader startet die Engine deshalb nicht neu. `optional: true` erlaubt ausschließlich bei einem nicht vorhandenen Broker den Legacy-Pfad; ein vorhandener Broker mit abgelehnter oder noch nicht bereiter Capability wird nie durch einen konkurrierenden Interposer umgangen.

## Broker

Socket: `/run/prime-unlimited/broker.sock`. Eine JSON-Zeile pro Nachricht, höchstens 4 KiB. Jede Zeile außer `pong` trägt das Token aus `/data/prime-unlimited/os/broker.token`. Das Token wird nicht ausgegeben.

| op | Bedeutung |
| --- | --- |
| list | Discover. Antwort: `version` und `capabilities` |
| grant | Reservierung für `mod`, `abi` `"1"` und `capabilities` |
| subscribe | Eine bereits reservierte Capability. Feld `id` |
| release | Reservierung und Abonnements dieser Mod aufheben |
| attach | Nur-Lese-Dateideskriptoren der Ringe per SCM_RIGHTS |
| pong | Antwort auf Heartbeat, ohne Token |

Heartbeat-Zeilen `{"op":"heartbeat","ok":true}` gehören nicht zur Antwort. Ein stiller Client wird nach zwei Lese-Fristen getrennt. Die Go-Bibliothek `os/runtime/client` sendet dafür `pong`.

Fehlertexte des Brokers bleiben diese fünf: `capability not implemented`, `capability unknown`, `capability conflict`, `runtime abi mismatch`, `restart required`. Eine fehlgeschlagene Zeile ohne Text ist `{"ok":false}`.

`audio.capture.observe` und `audio.capture.primary` antworten `restart required`, solange der Capture-Ring nicht von der Engine gemappt ist. `midi.inject` und `audio.process` sind nicht implementiert.

## Bibliothek

`prime-unlimited/runtime-client` exportiert `Dial`, `Discover`, `Subscribe`, `Release`, `Attach` und `Close`. Der Modloader benutzt Discover, Subscribe und Release. Attach bleibt der Mod überlassen, die ihre Ring-Daten selbst lesen will. Abonnements gelten nur, solange die Verbindung offen ist.

DVS und die Runtime teilen sich `snd_pcm_readi`. In `LD_PRELOAD` liegt deshalb nur eine von beiden, zusammen mit `libprime-ui-hook.so`.

## Start

`os/runtime/launch.sh` ist nicht installiert. Es ersetzt `libprime-pcm-live.so` nur durch `os/slots/<slot>/lib/libprime-runtime.so`, und nur wenn `pending-restart.json` `accepted: true` enthält. Drei Starts innerhalb von 30 Sekunden ohne `boot-ok` holen die DVS-Bibliothek zurück. Ein fremder Preload-Pfad lässt die Datei unverändert. Die Labor-Engine lädt seit dem 2026-11-26 `/data/prime-unlimited/lib/libprime-runtime.so.1` und `libprime-ui-hook.so`. Diese Datei liegt außerhalb des OS-Slots. `launch.sh` würde den Pfad ablehnen und die Zeile stehen lassen.
