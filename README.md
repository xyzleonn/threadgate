<p align="center">
  <img src="docs/img/banner.png" width="100%" alt="Threadgate: dein eigener VPN mit WireGuard-Server, Web-Panel und nativer Mac-App">
</p>

<p align="center"><strong><a href="#neu-aufsetzen">Selbst aufsetzen ↓</a></strong></p>

<p align="center">
  <img src="https://img.shields.io/badge/Swift-0e1521?style=flat-square&logo=swift&logoColor=white" alt="Swift">
  <img src="https://img.shields.io/badge/Go-0e1521?style=flat-square&logo=go&logoColor=white" alt="Go">
  <img src="https://img.shields.io/badge/Svelte-0e1521?style=flat-square&logo=svelte&logoColor=white" alt="Svelte">
  <img src="https://img.shields.io/badge/WireGuard-0e1521?style=flat-square&logo=wireguard&logoColor=white" alt="WireGuard">
  <img src="https://img.shields.io/badge/Debian-0e1521?style=flat-square&logo=debian&logoColor=white" alt="Debian">
</p>

Ein eigener VPN auf WireGuard-Basis: ein gehärteter Server, ein Web-Panel und eine native App für den
Mac. Für eine Person, auf einem kleinen eigenen Server. Im Code und auf dem Server heißt das Projekt
`schleuse`.

<img src="docs/img/verbindung.png" width="380" alt="Mac-App: Verbindung mit Kill Switch"> <img src="docs/img/uebersicht.png" width="380" alt="Mac-App: Übersicht mit Traffic und Verlauf">

<img src="docs/img/geraete.png" width="380" alt="Mac-App: Geräteliste"> <img src="docs/img/server.png" width="380" alt="Mac-App: Server-Einstellungen">

<img src="docs/img/blocker.png" width="380" alt="Mac-App: Tracker-Blocker mit Domain-Prüfung und Ausnahmen">

Adressen sind in den Bildern ausgeblendet.

## Was es kann

- Gerät anlegen und per QR-Code mit der WireGuard-App verbinden
- aktive Geräte und Traffic live sehen, Verlauf über 24 Stunden, 7 und 30 Tage
- Geräte pausieren, neu einrichten oder löschen
- tägliches Backup, Updates mit automatischem Zurückrollen
- alles auch nativ in der Mac-App: Verbindung, Übersicht, Geräte und Server
- Kill Switch am Mac, Meldungen bei Unterbrechungen, Start beim Anmelden
- VPN am Mac über die Menüleiste oder **⌃⌥V** schalten
- Client für einen CachyOS-PC: Dashboard im Terminal, Leiste, Einstellungsfenster in den Farben des Hintergrundbilds, Kill Switch und Leak-Check

Den Tunnel selbst betreibt die offizielle WireGuard-App. Die Mac-App schaltet ihn und zeigt, ob der
Server durch ihn antwortet.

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
| Tracker-Blocker ein oder aktualisieren | `./deploy/blocklist.sh` (aus: `--remove`) |
| Sofort sichern | `ssh schleuse systemctl start schleuse-backup` |
| Backup prüfen | `ssh schleuse /usr/local/lib/schleuse/restore-test.sh` |
| Passwort vergessen | `ssh -t schleuse 'runuser -u schleuse -- schleuse admin password'` |
| Logs | `ssh schleuse journalctl -u schleuse -n 50` |

Wiederherstellen, Kopie auf den Mac und Entfernen: [docs/deploy.md](docs/deploy.md).
Mac-App: [docs/widget.md](docs/widget.md). CachyOS-PC: [docs/linux.md](docs/linux.md).

**Panel auf dem iPhone:** VPN einschalten, `http://10.66.0.1:8787` in Safari öffnen, anmelden und über
**Teilen → Zum Home-Bildschirm** ablegen. Es startet dann mit eigenem Icon im Vollbild.

**Tracker- und Malware-Blocker:** `./deploy/blocklist.sh` lässt Unbound Werbe-, Tracking- und
Malware-Domains sperren, mit den Listen von uBlock Origin, täglich neu. Übernommen werden nur Regeln,
die eine ganze Domain sperren: Werbung auf derselben Domain wie die Seite bleibt. Blockt er zu viel,
erlaube die Domain in der App unter „Blocker“. Dort und im Web-Panel (auch auf dem iPhone) prüfst du einzelne Domains, schaltest Listen ab oder pausierst den Blocker 10 Minuten. Nach einem Update braucht es dafür einmal `./deploy/deploy.sh` und `./deploy/blocklist.sh`.
Apps und Browser mit eigenem verschlüsselten DNS gehen am Blocker vorbei.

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
- Den Kill Switch gibt es nur auf dem Mac und dem CachyOS-PC, jeweils nach eigener Installation
  ([Mac](docs/widget.md), [CachyOS](docs/linux.md)).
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
./widget/install.sh   # Mac-App bauen und installieren (macOS 26, Xcode)
./desktop/install.sh  # Client auf dem CachyOS-PC bauen und installieren
```

Login lokal: `schleuse-entwicklung` (D-16). `serve -mock -demo` zeigt ein Beispielgerät mit Traffic.
Außerdem: [API](docs/api.md), [Datenmodell](docs/data-model.md), [Entscheidungen](docs/decisions.md).

## Lizenz

[MIT](LICENSE)
