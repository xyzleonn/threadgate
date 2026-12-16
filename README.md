# Schleuse

Ein eigener VPN auf WireGuard-Basis: ein gehärteter Server, ein ruhiges Web-Panel und eine
Menüleisten-App für den Mac. Für eine Person, auf einem kleinen eigenen Server.

![Übersicht am Desktop](docs/img/desktop.png)

<img src="docs/img/phone.png" width="300" alt="Übersicht am Handy">

Die Bilder zeigen Beispieldaten.

## Was es kann

- Gerät anlegen und per QR-Code mit der WireGuard-App verbinden
- aktive Geräte und Traffic live sehen, Verlauf über 24 Stunden, 7 und 30 Tage
- Geräte pausieren, neu einrichten oder löschen
- tägliches Backup, Updates mit automatischem Zurückrollen
- VPN am Mac über die Menüleiste oder **⌃⌥V** schalten

## Neu aufsetzen

Du brauchst einen Server mit Debian 13, fester IPv4 und IPv6 und root-Zugang per SSH-Key, dazu am Mac
Go ≥ 1.27, Node ≥ 24 und GNU Make. In `~/.ssh/config` heißt der Server `schleuse`.

1. **Server einrichten** (SSH, WireGuard, Firewall, DNS, automatische Updates): Schritte 1 bis 6 in
   [docs/server-setup.md](docs/server-setup.md). Die Vorlagen nehmen `eth0` und die Netze
   `10.66.0.0/24` und `fdd2:8840:f04b::/64` an.
2. **Schleuse installieren**, auf dem Mac im Ordner `schleuse/`:

       (cd web && npm ci)
       ./deploy/deploy.sh --dry-run --endpoint <SERVER_IPV4>:51820
       ./deploy/deploy.sh --endpoint <SERVER_IPV4>:51820

3. **Admin-Konto anlegen**, mit einem Passwort ab 12 Zeichen:

       ssh -t schleuse 'runuser -u schleuse -- schleuse admin init'

4. **Erstes Gerät anlegen.** Noch ist kein Gerät im VPN, also gehst du durch SSH:

       ssh -L 8787:127.0.0.1:8787 schleuse

   Öffne <http://127.0.0.1:8787>, füge ein Gerät hinzu und scanne den QR-Code. Am Rechner lädst du
   stattdessen die Datei und importierst sie in die WireGuard-App.

Danach erreichst du das Panel mit verbundenem VPN unter <http://10.66.0.1:8787>. Von außen ist es nicht
erreichbar. Nach einem Neustart des Servers startet alles von selbst.

## Betrieb

| Aufgabe | Befehl |
|---|---|
| Aktualisieren | `./deploy/deploy.sh` |
| Sofort sichern | `ssh schleuse systemctl start schleuse-backup` |
| Backup prüfen | `ssh schleuse /usr/local/lib/schleuse/restore-test.sh` |
| Passwort vergessen | `ssh -t schleuse 'runuser -u schleuse -- schleuse admin password'` |
| Logs | `ssh schleuse journalctl -u schleuse -n 50` |

Wiederherstellen, Kopie auf den Mac und Entfernen: [docs/deploy.md](docs/deploy.md).
Mac-App: [docs/widget.md](docs/widget.md).

## Fehlerbehebung

| Symptom | Prüfen |
|---|---|
| Panel lädt nicht | Ist der VPN verbunden? `ssh schleuse systemctl status schleuse` |
| „WireGuard antwortet nicht“ | `systemctl status wg-quick@wg0` |
| Verbunden, aber keine Seiten | `systemctl status unbound`, `dig @10.66.0.1 debian.org` |
| Kein Handshake | UDP 51820 offen? Endpunkt in den Einstellungen richtig? Uhrzeit am Gerät richtig? |
| Manche Seiten hängen | In den Einstellungen MTU 1380 setzen und das Gerät neu einrichten |
| Aus dem Netz ausgesperrt | netcup-Konsole (SCP), dort `nft flush ruleset` und die Regeln prüfen |

## Geschwindigkeit

Upload mit `networkQuality` am Mac im WLAN, fünf Paare abwechselnd (2026-12-16), Median:

| | Upload | Latenz |
|---|---|---|
| ohne VPN | 76 Mbit/s | 24 ms |
| mit VPN | 58 Mbit/s | 43 ms |

Die Werte schwanken stark (ohne VPN 40 bis 83 Mbit/s). Der Server selbst ist nicht die Grenze: Er lädt mit
mehreren hundert Mbit/s hoch.

## Grenzen

- **Keine Anonymität.** Der Server läuft auf deinen Namen; Webseiten sehen seine Adresse.
- Das Panel spricht HTTP. Verschlüsselt ist der Weg durch den Tunnel, nicht die Seite selbst.
- Den Kill Switch gibt es nur auf dem Mac und nach eigener Installation ([docs/widget.md](docs/widget.md)).
- Ein Server, ein Admin. Die Anmeldesperre liegt im Speicher und beginnt nach einem Neustart neu.
- Sicherheitsupdates kommen automatisch, ein neuer Kernel wirkt aber erst nach `ssh schleuse reboot`.
- Die Netze und `eth0` sind in Vorlagen und Service fest eingetragen.
- Die Mac-App zählt die Dauer erst, seit sie den Tunnel sieht, und ist nur ad-hoc signiert.

Was Schleuse schützt und was nicht: [docs/threat-model.md](docs/threat-model.md).

## Entwicklung

Zusätzlich `golangci-lint` 2.x.

```sh
make dev              # Backend mit simuliertem WireGuard + Panel → http://127.0.0.1:5173
make check            # Format, Lint, Typen, Tests, Build, Installationstest
cd web && npm run e2e # End-to-End-Tests (Chromium und WebKit)
./widget/install.sh   # Mac-App bauen und installieren
```

Login lokal: `schleuse-entwicklung` (D-16). `serve -mock -demo` zeigt ein Beispielgerät mit Traffic.
Außerdem: [API](docs/api.md), [Datenmodell](docs/data-model.md), [Entscheidungen](docs/decisions.md).
