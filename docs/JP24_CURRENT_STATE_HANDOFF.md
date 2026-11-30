# JP24 auf den aktuellen Prime-Unlimited-Stand bringen

Arbeits-Handoff für die Umsetzung auf einem Prime 4 G2 (`JP24`). Dieses
Dokument ist keine ungeprüfte Copy-and-paste-Installationsanleitung. Vor jeder
Änderung muss der tatsächliche Gerätezustand inventarisiert und gesichert
werden.

## Zielzustand

Der JP24 soll funktional denselben aktuellen Prime-Unlimited-Stand wie der
verifizierte JC11S erhalten, mit den JP24-spezifischen Artefakten:

- Engine OS 5.3.0 bleibt unverändert.
- Prime Unlimited OS 0.1.2, Stable-Channel.
- Modloader 0.2.0-r23.
- Zentrale Native Runtime und Runtime-Broker starten nach jedem Boot
  automatisch.
- Die Engine lädt genau `libprime-runtime.so.1` und
  `libprime-ui-hook.so`, keinen konkurrierenden Audio-Interposer.
- Modloader, unabhängiger Modloader-Updater und OS-Updater starten
  automatisch.
- Mods werden unabhängig voneinander verwaltet. Ein Fehler einer Capability
  darf andere Mods nicht blockieren.
- Dynamische Control-Center-Kacheln, Splash Manager und alle für JP24
  freigegebenen Mods funktionieren weiterhin.
- Normale Mod-Lifecycle-Operationen erfordern keinen Engine-Neustart.

## Bekannter Ausgangspunkt

Der betroffene JP24 meldet Prime Unlimited OS 0.0.1. Der genaue Modloader-,
Updater-, Runtime- und Mod-Zustand muss auf dem Gerät ermittelt werden.

Die veröffentlichten aktuellen Kanäle sind:

- OS Stable: Branch `os-stable`, Commit `59913f5`, Version 0.1.2.
- JP24-OS-Artefakt: `aarch64` / `gnu`, ZIP-SHA-256
  `2979b2ec0c5578f5189ad05c3bfd66b3dda1efa031815efeb0a00bfc34adc3fa`.
- Darin enthaltener JP24-Broker: SHA-256
  `26f4b424c04f344d779fd3e1bcf0d416248747fd0953a936f7c639f8d6d74a57`.
- Modloader: Tag `modloader-v0.2.0-r23`, signierter Manifest-Commit
  `989c7b9`.
- JP24-r23-Artefakt: SHA-256
  `1f0a761548a2f246db5bea3aadd91bfeb7dcdc559ade30f8399415c74b4800ff`.

OS 0.1.2 enthält absichtlich nur den Runtime-Broker. Eine erfolgreiche
Versionsanzeige 0.1.2 beweist daher allein noch nicht, dass Runtime-Library,
Launcher-Integration und persistente Aktivierung auf einem alten JP24 korrekt
vorhanden sind.

## Vor jeder Änderung erfassen

Den Ist-Zustand mit Zeitstempel dokumentieren:

- Produktcode, `uname -m`, ABI und Engine-Version. Nur
  `JP24 / aarch64 / gnu / 5.3.0` ist für die vorhandenen Artefakte freigegeben.
- Installierte OS- und Modloader-Versionen.
- Status und Startmechanismus von Engine, SSH, Modloader-API,
  Modloader-Updater, OS-Updater, Broker und allen Mod-Diensten.
- Listener auf 8098, 8099 und 8100 sowie mod-spezifische Ports.
- Aktiver OS-Slot, vorhandene OS-Journale und Pending-Restart-Dateien.
- Dateien, Rechte, Eigentümer und SHA-256 unter
  `/data/prime-unlimited/bin`, `lib`, `os`, `ui`, `catalog`, `trust`,
  `registry`, `safety` und `updater`.
- Launcher-Bind-Mounts, systemd-Drop-ins, tatsächliche Engine-PID und deren
  geladene Prime-Bibliotheken.
- Aktueller Safety-/Quarantäne-State, installierte und aktivierte Mods.
- JP24-SSH-Bootstrap unter `/data/prime4-mod`; er muss unabhängig von Engine
  und Prime Unlimited erhalten bleiben.

Vor Schreibzugriffen eine wiederherstellbare Sicherung der betroffenen
`/data`-Dateien anlegen. Keine Musikdatenbanken oder Nutzerinhalte löschen
oder pauschal ersetzen.

## Vorhandene JP24-Lücken prüfen und schließen

Der Quellstand darf nicht blind vom JC11S übernommen werden. Insbesondere
folgende Punkte sind auf dem JP24 zu prüfen beziehungsweise zu implementieren:

Der aktuelle Branch bereitet diese Migration bereits vor: Der JP24-Installer
provisioniert die zentrale AArch64-Runtime, den JP24-OS-Updater, dessen
öffentlichen Trust-Key und Startskript. `activate-jp24.sh` startet OS-Updater
und Broker aus dem aktiven Slot persistent; beide Engine-Wrapper laden die
zentrale Runtime genau einmal vor dem UI-Hook. Diese Änderungen sind lokal
automatisiert getestet, aber noch nicht auf dem betroffenen JP24 abgenommen.

1. Prüfen, dass das aktualisierte
   `modloader/device/jp24/ui-hook/activate-jp24.sh` auf dem Gerät installiert
   ist und OS-Updater sowie Broker aus dem aktiven Slot idempotent mit
   `Restart=on-failure` startet.
2. Die alte JP24-Installation kann keinen OS-Updater auf Port 8100 enthalten.
   Falls er fehlt, muss ein reproduzierbares, JP24-spezifisches und
   verifiziertes Bootstrap-/Migrationsartefakt bereitgestellt werden. Keine
   fremde JC11S-Binärdatei verwenden.
3. Die vorbereitete zentrale AArch64-Runtime-Library muss reproduzierbar
   gebaut, geprüft und kontrolliert installiert werden. OS 0.1.2 liefert sie
   nicht mit.
4. Die aktualisierten JP24-Launcher und Wrapper laden die zentrale Runtime
   genau einmal vor dem UI-Hook. Das muss auf dem Gerät bestätigt werden. Die
   vorhandene OFW-Datei darf nicht dauerhaft verändert werden; vorhandene
   Bind-Mount-/Wrapper- und Recovery-Grenzen erhalten.
5. Die zentrale Runtime darf niemals durch Modloader-Reconciliation entfernt,
   umsortiert oder durch `libprime-pcm-live.so` beziehungsweise einen anderen
   Audio-Interposer ergänzt werden.
6. OS-Updater, Modloader-Updater, Broker und Runtime benötigen die korrekten
   JP24-Identitäten `JP24 / aarch64 / gnu`. Signatur-, Modell-, Firmware-,
   Größen- und SHA-Prüfungen dürfen nicht umgangen werden.
7. Die r23-Self-Update-Grenze enthält nicht automatisch jeden persistenten
   JP24-Aktivierungsskript-Pfad. Sicherstellen, dass ein aktualisiertes
   `activate-jp24.sh` nach Reboot tatsächlich verwendet wird und bei Update
   sowie Rollback konsistent bleibt.
8. Die für isolierte `DynamicUser`-Dienste erforderlichen Broker-Rechte müssen
   vom Broker selbst erzeugt werden: `/run/prime-unlimited` mit `0755` und
   `broker.sock` mit `0666`. Token, Runtime-Socket und Capture-Ring behalten
   ihre engeren Rechte.
9. Bestehende JP24-spezifische Funktionen wie USB Copy und der unabhängige
   SSH-Dienst dürfen nicht durch JC11S-Annahmen beschädigt werden.
10. Falls eine Migration einen Engine-Neustart benötigt, muss sie ihn klar
    ankündigen und erst nach Freigabe ausführen. Gewöhnliche Mod-Operationen
    dürfen danach keinen Engine-Neustart auslösen.

## Automatisierte Tests vor Deployment

Mindestens ausführen und dokumentieren:

- Gesamte Go-Tests der Runtime-Clients, des Brokers, OS-Channels,
  OS-Updaters, Modloader-Runtime-API und Modloader-Updaters.
- QML-Contract-Tests einschließlich dynamischer Control-Center-Kacheln.
- Reproduzierbarer AArch64-Build für Runtime, Broker, OS-Updater,
  Modloader-API, Modloader-Updater und UI-Hook.
- ELF-/Architekturprüfung aller JP24-Binärdateien.
- Byte-für-Byte-Abgleich der gebauten Broker-Datei mit dem Inhalt des
  signierten JP24-OS-Pakets.
- Verifikation der signierten OS- und Modloader-Manifeste gegen die
  eingecheckten öffentlichen Trust-Keys.
- Tests für Installation von 0.0.1 auf 0.1.2, erneutes idempotentes Anwenden,
  unterbrochene Installation, falsches Modell/ABI/Firmware, falschen Hash,
  falsche Signatur, Offline-Start und Rollback.
- Aktivierungstests für frischen Boot, bereits laufende Dienste und einen
  vorübergehend noch nicht verfügbaren Runtime-Capture-Pfad.
- Nachweis, dass ein transienter Startfehler nach stabiler Reconciliation aus
  dem Safety-State entfernt wird und nicht zur späteren Quarantäne kumuliert.

Bereits auf dem Entwicklungs-Pi bestanden:

- Runtime-Client-, Broker-, OS-Updater-, Runtime-API- und
  Modloader-Updater-Go-Suiten;
- 13 QML-Contract-Tests;
- 5 JP24-Aktivierungs-Contract-Tests;
- Shell-Syntaxprüfung aller geänderten JP24-Skripte;
- frische AArch64-Builds von Runtime, Broker, OS-Updater, Modloader-API,
  Modloader-Updater und UI-Hook, jeweils als ELF64/AArch64 bestätigt.

Die lokalen Build-Hashes dieser Vorbereitung sind nur Buildnachweise und
ersetzen keine signierten Release-Hashes:

| Artefakt | SHA-256 |
|---|---|
| zentrale Runtime | `1673e7eac8e92d4e2f90bfab9295f008b205520540741e800078877d58923153` |
| OS-Updater | `8a983d7d650e54912548d3a33cda4234d72951c7c06b27a6fa07e6382dcde838` |
| Modloader-API | `116618b8f9282cb9324c6e02a02f629a6d8de8174104b445cde20c9e2e70e55a` |
| Modloader-Updater | `77d402b038b00fd80e25b9e9590025c5da4a9ef54b3d8cd25be81f59897971a4` |
| UI-Hook | `5de2a96920ad79c78f2ad29c58cabe83d001774af07fecc2ae143747fd3dbe21` |

## Abnahme auf dem JP24

Zuerst ohne Reboot prüfen, danach mit ausdrücklicher Freigabe einen
vollständigen Geräteneustart durchführen. Nach dem Kaltstart darf nichts
manuell repariert oder gestartet werden, bevor der Zustand erfasst wurde.

Erforderliche Ergebnisse:

- OS-Updater meldet installiert/angeboten 0.1.2, kein Update, keinen Fehler
  und keinen ausstehenden Neustart.
- Modloader-Updater meldet installiert/angeboten 0.2.0-r23 und kein Update.
- Engine, unabhängiger SSH-Dienst, Modloader-API, Modloader-Updater,
  OS-Updater, Broker und aktivierte Mod-Dienste sind automatisch aktiv.
- Keine fehlgeschlagenen systemd-Units und keine wiederkehrenden
  Reconciliation-, Preload-, QML-Type- oder Permission-Fehler.
- Broker läuft aus dem aktiven OS-Slot und entspricht dem veröffentlichten
  JP24-Hash.
- Safety-State ist leer beziehungsweise enthält keine unerwartete
  Quarantäne.
- Die Engine mappt genau eine zentrale Runtime und den UI-Hook; kein
  `libprime-pcm-live.so` und kein konkurrierender Audio-Interposer.
- Modloader-Kachel öffnet, dynamische Kacheln belegen freie Slots und bleiben
  nach Reboot erhalten.
- Install, Update, Enable, Disable, Uninstall und Rollback einer geeigneten
  JP24-Testmod funktionieren. Unabhängige Dienste lassen sich getrennt
  starten und stoppen.
- Splash Manager inklusive Weboberfläche funktioniert, sofern auf dem JP24
  installiert.
- USB Copy und vorhandene JP24-Mods behalten ihre Daten und funktionieren.
- Normale Engine-Wiedergabe, Bedienelemente, LEDs und Control Center bleiben
  unbeeinträchtigt.
- Ein Mod-Lifecycle-Test verändert die Engine-PID nicht.
- Ein abschließender Kaltstart reproduziert den Zustand ohne manuellen
  Eingriff.

## Sicherheitsgrenzen

- Kein Flashen und keine Änderung an OFW, Bootloader oder geschützten
  Partitionen.
- Kein Downgrade und kein Rollback auf die alte Runtime-Architektur.
- Keine JC11S-Artefakte auf JP24.
- Keine konkurrierenden Audio-Interposer.
- Keine privaten Schlüssel, Tokens oder Geräte-Credentials in Logs, Commits
  oder Ausgaben.
- Bestehende uncommittete Arbeiten und Nutzerdaten erhalten.
- Vor Deployment einen Diff, alle Artefakt-Hashes und Testergebnisse prüfen.
- Keine ungeprüften Commits, Tags, Releases oder Force-Pushes.

## Abschlussdokumentation

Nach erfolgreicher Umsetzung dieses Dokument oder ein gerätespezifisches
Handoff ergänzen um:

- tatsächlichen Vorher-/Nachher-Zustand;
- alle geänderten Dateien und Commits;
- Release-/Manifest- und Binär-Hashes;
- vollständige automatisierte und Hardware-Testergebnisse;
- Backup- und Recovery-Pfade;
- verbleibende offene Punkte;
- echte Boot-ID und Systemzustand der finalen Kaltstart-Abnahme.
