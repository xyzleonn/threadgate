# Menüleisten-App für den Mac (Phase 6)

Braucht macOS 26, Xcode und die WireGuard-App mit einem Tunnel namens `schleuse`.

    ./widget/build.sh                      # testen und bauen
    open widget/build/Schleuse.app         # starten

Für den dauerhaften Einsatz die App nach `/Applications` ziehen, dort starten und „Beim Anmelden starten“
anhaken.

- Schloss in der Menüleiste: Status, Up-/Download, Dauer, Verbinden und Trennen, Panel öffnen.
- Verbinden und Trennen überall mit **⌃⌥V**.
- Anderer Tunnelname: `defaults write local.schleuse.bar tunnel <Name>`.

## Grenzen

- Die Dauer zählt, seit die App den Tunnel verbunden sieht. macOS gibt den echten Zeitpunkt nicht heraus.
- Ist in der WireGuard-App „On-Demand“ aktiv, verbindet sie sich nach dem Trennen wieder.
- Kein Kill Switch (noch nicht gebaut).
- Ad-hoc signiert: nur für den eigenen Mac.
