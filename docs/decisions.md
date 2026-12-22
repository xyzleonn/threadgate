# Entscheidungen

Kurz und datiert. Neue Einträge unten anhängen, alte nicht umschreiben. Wenn sich etwas ändert, einen neuen Eintrag schreiben, der den alten ersetzt.

## D-01 · 2026-12-15 · Entwicklung auf macOS, Betrieb auf Debian

Der Master-Prompt nennt CachyOS als PC. Phase 0 entstand auf einem Mac (arm64). Das ist kein Problem: Mit `-mock` läuft alles ohne WireGuard und ohne root. Die Server-Binary wird mit `make build` für `linux/amd64` gebaut, ohne cgo. Das Desktop-Widget (Phase 6) muss auf dem CachyOS-PC entstehen und getestet werden.

## D-02 · 2026-12-15 · SQLite-Treiber `modernc.org/sqlite`

Reines Go, kein cgo. Damit funktioniert Cross-Compiling vom Mac aus ohne C-Toolchain. Er ist etwas langsamer als `mattn/go-sqlite3`, für ein Panel mit einem Admin ist das egal.

## D-03 · 2026-12-15 · Eigene Mini-Migrationen statt Bibliothek

Die SQL-Dateien sind eingebettet und durchnummeriert, der Stand liegt in `PRAGMA user_version`. Jede Migration läuft in einer Transaktion. Das sind etwa 80 Zeilen Code statt einer Abhängigkeit. Es gibt keine Down-Migrationen: Zurück geht es über das Backup.

## D-04 · 2026-12-15 · IP-Vergabe über `host` statt gespeicherter IPs

Ein Gerät bekommt eine Host-Nummer (10–254). IPv4 ist `10.66.0.<host>`, IPv6 ist `<ULA-Präfix>::<host>`. Der `UNIQUE`-Constraint auf `host` verhindert Doppelungen auch bei gleichzeitigen Anfragen. Schreibtransaktionen starten mit `BEGIN IMMEDIATE`, Kollisionen werden wiederholt.
**Reserviert:** `.1` Server, `.2–.9` manuelle Peers (Notfall-Gerät = `.2`). Das sind 245 Plätze für Geräte.

## D-05 · 2026-12-15 · Notfall-Gerät und Abgleich

Schleuse ruft `wgctrl` nie mit `ReplacePeers` auf und entfernt nur Peers, deren Public Key in der Datenbank steht. Alles andere in `wg0` gilt als „manuell“: Es wird angezeigt, aber nicht verändert.
**Folge:** `SaveConfig` in `wg0.conf` muss `false` bleiben. Sonst schreibt `wg-quick` die Schleuse-Peers in die Datei, und sie wären nach dem Löschen wieder da.
**Folge:** Ein `systemctl restart wg-quick@wg0` löscht alle Schleuse-Peers. Deshalb gleicht Schleuse nicht nur beim Start ab, sondern auch alle 30 Sekunden (Phase 2).

## D-06 · 2026-12-15 · Traffic stündlich aggregiert

Gespeichert werden nur Bytes pro Gerät und Stunde, 31 Tage lang. Das reicht für die Ansichten 24 h, 7 T und 30 T. Live-Werte (Rate pro Sekunde) existieren nur im Speicher. Kernel-Zähler sind kumulativ: Schleuse merkt sich den letzten Stand (`counter_state`). Ist der neue Wert kleiner, wurde der Peer neu angelegt, und der Delta-Wert ist dann der neue Wert selbst.

## D-07 · 2026-12-15 · Cookies und „Secure“-Flag

Es gibt zwei Modi, abhängig vom `Host` der Anfrage:
- `127.0.0.1` / `localhost` (SSH-Tunnel): Der Browser behandelt das als sichere Umgebung.
- `10.66.0.1` (im VPN): HTTP, ohne `Secure`-Flag. Die Verschlüsselung macht WireGuard.

Das Cookie heißt `schleuse_session`. Ein `__Host-`-Präfix geht nicht, weil es `Secure` verlangt. Zwischenablage: Wo `navigator.clipboard` fehlt, markiert das Panel den Text und sagt „Mit ⌘C/Strg+C kopieren“.

## D-08 · 2026-12-15 · TypeScript 6.0 statt 7.0

TypeScript 7.0.2 ist zwar die neueste Version, aber `typescript-eslint` 8.76 unterstützt nur `<6.1`. `svelte-check` 4.8 akzeptiert `^6 || ^7.1`. Deshalb fest auf **6.0.3**. Wieder prüfen, sobald `typescript-eslint` TS 7 unterstützt.

## D-09 · 2026-12-15 · Frontend-Build landet in `internal/webui/static/app`

`go:embed` kann nicht aus `web/` außerhalb des Pakets lesen, und ein fehlender Ordner bricht den Go-Build. Deshalb baut Vite direkt in `internal/webui/static/app` (nicht in Git). Ohne Build liefert die Binary eine Hinweisseite aus. So laufen `go test ./...` und `golangci-lint` auch ohne `npm`.

## D-10 · 2026-12-15 · npm statt pnpm/bun

npm ist auf dem Rechner schon da, es gibt eine Abhängigkeit weniger. Versionen sind mit `--save-exact` fest, dazu kommt `package-lock.json`.

## D-11 · 2026-12-15 · Panel-Port 8787

Port 8080 ist oft schon belegt. Das Panel lauscht in Produktion auf `127.0.0.1:8787` und `10.66.0.1:8787`. Beim Start werden nur IP-Literale angenommen, `0.0.0.0` und `::` lehnt Schleuse ab.

## D-12 · 2026-12-15 · Geräte-Modus wird gespeichert

„Alles über den VPN“ und „Nur Heimnetz“ betrifft nur die `AllowedIPs` in der **Client**-Config, der Server-Peer ist identisch. Der Modus steht trotzdem in der DB, damit „Neu einrichten“ denselben Modus vorschlägt.

## D-13 · 2026-12-15 · „Sperren“ = Pausieren

Ziel 1 spricht von „sperren“, Abschnitt 7 von „pausieren“. Gemeint ist dasselbe: Der Peer wird aus `wg0` entfernt, bleibt aber mit Name, IP und PSK in der DB. „Fortsetzen“ trägt ihn wieder ein. Weil der Peer sofort weg ist, bricht die Verbindung sofort ab.

## D-14 · 2026-12-15 · VPN-Netz IPv6: `fdd2:8840:f04b::/64`

Zufällig erzeugt nach RFC 4193 (`fd` + 40 Bit aus `secrets.token_bytes`, Subnetz-ID `0000`). Server: `fdd2:8840:f04b::1`, Geräte: `fdd2:8840:f04b::<host>`, z. B. `fdd2:8840:f04b::a` für Host 10. Wird in Phase 1 in `wg0.conf` und in Phase 2 als Standardwert für `settings.ipv6_prefix` verwendet.
**Folge:** Für den Modus „Alles über den VPN“ braucht der Server NAT66 (Masquerade) in nftables, weil ULA-Adressen nicht ins Internet geroutet werden.

## D-15 · 2026-12-15 · Argon2id mit 32 MiB, t=3, p=1

Die Parameter liegen über dem OWASP-Minimum (19 MiB, t=2). Höchstens zwei Hash-Vorgänge laufen gleichzeitig, also maximal ~64 MiB kurzzeitig, was auf dem 1-GB-VPS unkritisch ist. Ein Login dauert dadurch etwa 50–100 ms. Die Parameter stehen in jedem Hash (PHC-Format), spätere Änderungen brechen alte Hashes nicht.
**Folge:** Go gibt Speicher nicht sofort ans System zurück. Nach einem Login zeigte `ps` 49 MB RSS, ohne Login 15 MB. Für Phase 5 ist deshalb `GOMEMLIMIT=80MiB` in der systemd-Unit vorgesehen.

## D-16 · 2026-12-15 · Dev-Passwort nur für `.dev/`

`make dev` legt in der lokalen Wegwerf-Datenbank `.dev/schleuse.db` ein Admin-Konto mit `schleuse-entwicklung` an (änderbar über `SCHLEUSE_DEV_PASSWORD`). Das Panel lauscht dabei nur auf `127.0.0.1`. Auf dem Server gibt es **kein** Standardpasswort: Das Konto entsteht nur über `schleuse admin init`, die Eingabe läuft ohne Echo im Terminal.

## D-17 · 2026-12-15 · Waisen-Regel im Abgleich

Ein Peer, der nicht in der Datenbank steht, gilt als „Waise“ und wird entfernt, wenn er **keine** AllowedIPs hat oder eine IPv4 aus dem Schleuse-Bereich `.10–.254`. Waisen entstehen, wenn beim Neu-Einrichten oder Löschen der zweite Schritt fehlschlägt. Peers in `.2–.9` (Notfall-Gerät) fasst Schleuse nie an. Die Regel funktioniert nur, solange manuelle Peers in `.2–.9` bleiben. Das steht deshalb auch in der Betriebsdoku (Phase 5).

## D-18 · 2026-12-15 · Config-Dateiname `schleuse.conf`

Die WireGuard-Apps nehmen den Dateinamen als Tunnelnamen, unter Linux ist er auch der Interface-Name (max. 15 Zeichen). Auf jedem Gerät heißt der Tunnel deshalb einfach „schleuse“.

## D-19 · 2026-12-15 · Traffic: alle 2 s messen, alle 10 s speichern

Die Live-Raten kommen aus Messungen alle 2 s (nur im Speicher). Die Datenbank wird alle 10 s und beim Beenden geschrieben. Stürzt der Prozess ab, fehlen höchstens 10 s Traffic in der Statistik. Die Verbindungen selbst laufen weiter.

## D-20 · 2026-12-15 · Tagesgrenzen in der Server-Zeitzone

Die Ansichten 7 T und 30 T fassen Stunden nach Kalendertagen in `time.Local` des Servers zusammen. Debian-VPS stehen meist auf UTC. Deshalb setzt die systemd-Unit in Phase 5 `TZ=Europe/Berlin`.

## D-21 · 2026-12-15 · Wiederherstellen nur per CLI, mit Sperre

`schleuse serve` hält eine `flock`-Sperre auf `<db>.lock`. `schleuse restore` verweigert sich, solange sie besteht. Vor dem Einspielen prüft Restore das Backup (`integrity_check`, Schema-Version, Tabellen) und sichert die alte Datenbank als `<db>.before-restore-<zeit>`.

## D-22 · 2026-12-15 · VPN-Netze sind Startparameter, keine Einstellung

`-net4` und `-net6` stehen fest beim Start (Standard: `10.66.0.0/24`, `fdd2:8840:f04b::/64`). Sie müssen zu `wg0.conf` passen und dürfen sich nach dem ersten Gerät nicht mehr ändern. Deshalb lassen sie sich im Panel nicht bearbeiten.

## D-23 · 2026-12-15 · QR-Code mit `rsc.io/qr`

Die Bibliothek ist klein, hat keine Abhängigkeiten, ist BSD-lizenziert und seit Jahren stabil. Das SVG wird selbst erzeugt: ein einziger `<path>`, schwarz auf weiß, ohne Skripte oder Styles. Getestet wird mit einem unabhängigen Decoder (`gozxing`, nur in Tests), einmal auch am echten SVG, das macOS gerendert hat.

## D-24 · 2026-12-16 · Design-System

Eigene CSS-Tokens in `web/src/app.css`, Systemschrift, eine Akzentfarbe (Kanalblau). Hell und dunkel sind getrennt gewählt.
Die Schleuse ist von oben gezeichnet; geschlossene Torflügel stehen als flaches V wie bei einer echten Schleuse.
Keine Inline-Styles und keine Svelte-Transitions, weil die CSP `style-src 'self'` vorschreibt. Navigation über `location.hash`,
ohne Router-Bibliothek. Eigene SVG-Icons statt Icon-Paket. Klassennamen dürfen nicht wie Tailwind-Utilities heißen.

## D-25 · 2026-12-16 · Neues Design (ersetzt Farben und Bewegung aus D-24)

Violetter Akzent, Bricolage Grotesque lokal für Überschriften, Federkurven per CSS `linear()`, Sheets und
schwebende Tab-Leiste. Details in `docs/design-plan.md`. Die Vorschauseite entfällt.

## D-26 · 2026-12-16 · Veraltete Werte erkennen

Kommt 7 Sekunden lang kein Snapshot, zeigt das Panel „Keine Verbindung“ und verbindet neu. Ein weggebrochener
Tunnel löst oft keinen Fehler aus.

## D-27 · 2026-12-16 · Attrappe ohne erfundene Daten

`-mock` legt kein Beispielgerät mehr an und simuliert keinen Traffic. Beides gibt es nur noch mit `-demo`.

## D-28 · 2026-12-16 · Liquid Glass, Systemschrift (ersetzt D-25)

Bricolage Grotesque und die satten Flächen entfallen. Details in `docs/design-plan.md`.

## D-29 · 2026-12-16 · End-to-End-Tests mit Playwright

`cd web && npm run e2e`, Desktop-Chromium und iPhone-WebKit gegen das gebaute Panel aus dem Go-Binary
(gleiche CSP wie auf dem Server) mit Wegwerf-Datenbank.

## D-30 · 2026-12-16 · Deployment

Binary vom Mac per `scp`, Installation und Update in einem Skript mit `--dry-run` und Rollback. Keine Pakete,
kein Docker. Der Dienst läuft als `schleuse` mit nur `CAP_NET_ADMIN`. `schleuse health` ersetzt `curl`.

## D-31 · 2026-12-16 · Phase 5 auf dem Server abgenommen

Installiert (Version 6e5dcbd), Probe-Wiederherstellung ok, Neustart überstanden: Dienste aktiv, beide manuellen
Peers wieder verbunden. Von außen über IPv4: TCP 22 offen; 53, 80, 443, 8787 zu. IPv6 von außen nicht geprüft.

## D-32 · 2026-12-16 · Widget ist eine Mac-App

Die Vorgabe nannte DMS und Hyprland, das war ein Fehler (Leon). SwiftUI-Menüleisten-App, gesteuert über
`scutil --nc` (kein root), Zähler vom Tunnel-Interface, Farben aus dem Panel, ⌃⌥V statt Hyprland-Kürzel.
Der Kill Switch ist zurückgestellt: auf macOS braucht er eine `pf`-Regel mit root.

## D-33 · 2026-12-16 · Security-Review Phase 7 (Code)

Behoben: Die Anmeldesperre zählte erst nach der Prüfung, parallele Versuche kamen an der Grenze vorbei.
Das Ändern des Passworts hatte keine Grenze. Beides hat jetzt einen Test. Außerdem: Kontraste nach WCAG AA
als Test, Kurzmeldungen werden vorgelesen, abgebrochene Anfragen sind kein Fehler im Log mehr.

## D-34 · 2026-12-16 · Abnahme Phase 7 (Server und Abhängigkeiten)

Server geprüft (nur lesend): SSH nur mit Key, Dienst nur mit `CAP_NET_ADMIN` (`systemd-analyze security` 1,6),
Datenbank und Backups 0600, Firewall Standard `drop`, keine Schlüssel in den Logs, keine offenen Updates.
`govulncheck` 1.11.0 und `npm audit`: keine bekannten Lücken. `X11Forwarding no` ist seit dem
selben Tag auch auf dem Server aktiv. Langsamerer Upload: keine Änderung am Server, MTU und CPU sind nicht die
Ursache.

## D-35 · 2026-12-16 · Sicherung und IPv6

Privates Repo `xyzleonn/schleuse` als Sicherung des Codes (ohne Schlüssel und Datenbanken; die Schlüssel in
`config_test.go` sind erfunden). IPv6 von außen geprüft: TCP 22 offen, 53, 80, 443 und 8787 zu.

## D-36 · 2026-12-16 · Neues Design und Mac-App

Vorgabe des Nutzers: ruhiges Liquid Glass mit blauem Akzent (ersetzt Lila), Tabs oben, keine Fake-Funktionen.
Die hellen Farben der Vorgabe füllen und leuchten, für Text gelten dunklere Varianten (WCAG AA, getestet).
Die Schleusen-Grafik entfällt, die Übersicht zeigt die Geräte gleich unter dem Status.

Die App zeigt das Web-Panel in einem `WKWebView`, das nur `10.66.0.1` laden darf, statt die Verwaltung neu zu
bauen. Zwei rein lesende Zugriffe sind neu: `/api/health` durch den Tunnel und die Zeile `RemoteAddress` aus
`scutil --nc show`. Tunnel, Schlüssel, Routing und Entitlements sind unverändert.

## D-37 · 2026-12-16 · Kill Switch

`pf`-Anker unter `com.apple/` (keine Änderung an `/etc/pf.conf`), geschaltet über ein root-eigenes Skript mit
festen Befehlen und `NOPASSWD` in sudoers. Eine Network Extension mit `includeAllNetworks` bräuchte einen
bezahlten Entwickler-Account. Nach Neustart aus (Notausgang), Heimnetz offen außer DNS, manuelles Trennen
hebt die Sperre auf.

Getestet am 2026-12-16 auf macOS 27.3: Mit Sperre kommt am Tunnel vorbei nichts raus (IPv4, IPv6, DNS zum
Router), auch nach Abbruch des Tunnels; Neuverbinden klappt; Trennen in der App hebt die Sperre auf. Nicht
getestet: Ruhezustand, WLAN-Wechsel und Neustart mit aktiver Sperre.

## D-38 · 2026-12-16 · Verbindungsanzeige und Panel

Fenster und Menüleiste verwenden dieselbe Prüfung. Die Schnittstelle muss zum benannten Tunnel gehören,
die lokale Quelladresse zum Panel passen und die API einen gesunden WireGuard-Dienst melden.
Nach Netzwechsel, Ruhezustand oder Fehler wird das Panel gestoppt. Die Pfadprüfung ist eine Momentaufnahme.
Sie erzwingt keine Bindung jedes WebKit-Pakets an eine Schnittstelle. Downloads ersetzen eine vorhandene
Datei erst nach Abschluss per Umbenennung auf demselben Volume.

## D-39 · 2026-12-16 · Kill Switch und Beenden

Die App führt Firewallaktionen nacheinander aus und prüft das Ergebnis. Ist die Sperre gewünscht, wartet
der Verbindungsaufbau auf die Bestätigung. Beim manuellen Trennen bleibt sie bis zur Bestätigung von
macOS bestehen. Beim regulären Beenden mit aktiver oder unbekannter Sperre wählst du zwischen Behalten,
Aufheben und Abbrechen. Keine Änderung der Filterregeln oder der Entitlements.

## D-40 · 2026-12-16 · Sitzungen, Geräte und Tests

Vor dem Eintragen einer Sitzung oder einem Passwortwechsel wird der zuvor geprüfte Passwortstand in
derselben Schreibtransaktion abgeglichen. Beim Neu-Einrichten eines Geräts bleiben die bisherigen
Traffic-Summen erhalten. Handshake und Zählerbasis beginnen neu. Die Statistik wartet während des
Austauschs. Tests geben keine Konfigurationen in Fehlermeldungen aus. Playwright zeichnet keine
Traces oder Seitenansichten zur Fehleranalyse auf.

## D-41 · 2026-12-16 · Darstellung auf dem Mac

Liquid Glass bleibt auf Navigation und Bedienelemente konzentriert. Server und Messwerte teilen eine
ruhige Fläche. Bei geringer Fensterhöhe wird der Verbindungsknopf kleiner. Das eingebettete Panel
folgt dem Erscheinungsbild des Mac-Fensters. Im Browser bleibt die eigene Einstellung erhalten.
Bei reduzierter Bewegung entfallen die Rotation und die Seitenübergänge.

## D-42 · 2026-12-16 · Rückmeldung nach Netzwechsel und Ruhezustand

Die Statusprüfung wartet nicht auf die Anzeige der Serveradresse. VPN-Meldungen sind freiwillig.
Nach acht Sekunden ohne Bestätigung meldet die App die Unterbrechung. Sobald der Server wieder
antwortet, folgt die Entwarnung. Der Verlauf hält bis zu 30 Einträge im Arbeitsspeicher. Die Diagnose
liest Tunnel, Pfad, Serverantwort und Firewallstatus getrennt. Menüleistenwerte erscheinen nur bei
bestätigter Verbindung. Ton und Glasfaden sind freiwillig. Der Glasfaden bleibt bei reduzierter
Bewegung statisch. Die App verwendet den bestehenden Server-Endpunkt.

## D-43 · 2026-12-16 · Übersicht nativ in der Mac-App

Die Übersicht ist eine SwiftUI-Seite mit Swift Charts; Geräte und Server bleiben Web-Seiten. Sie liest
`/api/status`, `/api/devices`, `/api/settings` und `/api/stats/traffic`, der Server bleibt unverändert.
Die Sitzung liegt im Cookie-Speicher von WebKit, eine Anmeldung gilt also für beide Arten von Seiten.
Das Passwort geht nur in die eine Anfrage und wird nicht gespeichert. Anfragen verlassen die App nur,
wenn der Server über den Tunnel bestätigt ist. Jede Änderung an der Übersicht betrifft jetzt zwei Stellen.

## D-44 · 2026-12-16 · Geräte nativ in der Mac-App

Die Geräte sind eine SwiftUI-Seite mit denselben Funktionen wie die Web-Seite; nur Server bleibt eine
Web-Seite. Der Server bleibt unverändert. Vor jeder Änderung holt die App das CSRF-Token der Sitzung.
Die neue Konfiguration lebt nur im Arbeitsspeicher, solange das Blatt offen ist. Das Blatt bleibt auch
bei einer kurzen Unterbrechung offen. „Text kopieren“ gibt die Konfiguration nicht an andere Geräte
weiter (Universal Clipboard aus) und bittet Zwischenablage-Verläufe, sie nicht zu speichern.

## D-45 · 2026-12-16 · Server-Seite nativ, kein eingebetteter Browser mehr

Auch „Server“ ist jetzt eine SwiftUI-Seite. Damit entfallen die WebKit-Ansicht, ihre Navigationsregeln
samt Test und die Download-Behandlung. Nur der Cookie-Speicher von WebKit bleibt für die Sitzung. Das
Web-Panel bleibt für den Browser unverändert; Änderungen an den Server-Seiten betreffen also zwei Stellen.

## D-46 · 2026-12-16 · Öffentliches Repo unter MIT-Lizenz

Das Repo heißt `xyzleonn/threadgate`, ist öffentlich und steht unter MIT-Lizenz. Vorher wurde die
Historie nach Schlüsseln, Passwörtern und der Server-Adresse durchsucht. Neue Commits dürfen nichts
davon enthalten, auch nicht in Bildern. Ersetzt die Angabe zum privaten Repo weiter oben.

## Panel auf dem iPhone: Home-Bildschirm statt App oder Domain

Das Panel lässt sich in Safari als Web-App ablegen (Icon, Name, Vollbild). Eine Domain mit HTTPS ist dafür nicht nötig: Der Weg ist durch WireGuard verschlüsselt, und Offline-Betrieb per Service Worker bringt nichts, weil das Panel ohnehin den Tunnel braucht.

## Tracker-Blocker mit den Listen von uBlock Origin

Unbound sperrt Domains aus uBlock filters (inkl. Badware und Privacy), EasyList, EasyPrivacy, Peter Lowe's und URLhaus (Hosts-Variante). Übernommen werden nur Regeln, die eine ganze Domain sperren; `$third-party`-Regeln nicht, weil DNS das nicht unterscheiden kann. Shell-Skript statt Teil des Go-Dienstes: läuft als eigener Timer und lässt sich einzeln entfernen. `curl` kommt auf dem Server dazu. Die Listen werden zur Laufzeit geladen, nicht im Repo verteilt.

## Ausnahmen und Listen in der App (2026-12-17)

- Das Panel bekommt **keine** Rechte über Unbound. Es schreibt `/var/lib/schleuse/blocklist.request`; eine systemd-Path-Unit startet das Skript als root, das die Datei prüft (kein Symlink, nur Domains und bekannte Listen) und in `/var/lib/schleuse-blocklist/status` antwortet.
- Verworfen: SSH als root aus der App (gäbe ihr vollen Serverzugriff) und Root-Rechte für das Panel.
- Nur die festen Quellen lassen sich an- und abschalten, keine eigenen URLs.
- Die Listen liegen zwischengespeichert auf dem Server, damit eine Ausnahme ohne neuen Download wirkt.
- Die Ausnahmen stehen in der Request-Datei, nicht in der Datenbank, und damit nicht im Backup.
- Kein Protokoll gesperrter Anfragen: Der Server schreibt weiterhin keine DNS-Anfragen mit.
- Pause: fest 10 Minuten, das Skript nimmt nie mehr als eine Stunde an. Ein `systemd-run`-Timer beendet sie; nach einem Neustart erneuert ihn der Apply-Dienst.
- „Domain prüfen“ liest die aktive Unbound-Konfiguration und die zwischengespeicherten Listen, keine Anfrageprotokolle.

## Menü der Menüleiste nutzt Systemglas

- Kein eigener Hintergrund mehr im Menü, sondern das Material des Fensters; Karten und der Kreis im Kopf nutzen `glassEffect`.
- Das Symbol bleibt ein reines Template-Bild ohne farbigen Punkt, wie die Symbole des Systems. Der Zustand „verbindet“ ist ein gestrichelter Faden, nicht blasser.

## Web-Dashboard für Desktop und Mobil (18.12.2026)

- Die Übersicht bündelt Serverzustand, Weiterleitung und DNS. Das Fadenmotiv ist dekorativ. Bei unterbrochenem Live-Stream verschwinden aktuelle Raten und Gerätedaten aus der Übersicht.
- Verlauf und Geräte stehen auf breiten Bildschirmen nebeneinander, mobil untereinander. Die Navigation sitzt mobil unten und berücksichtigt die sicheren Bildschirmränder.
- Die Oberfläche verwendet die bestehenden Datenquellen. Die Tabelle zum Diagramm bleibt zugänglich.

## Glasfaden im Mac-Menü (18.12.2026)

Bei sichtbarem Datenverkehr gleitet ein Schimmer von links nach rechts über den Glasfaden.
Ab 1 MB/s für Download und Upload zusammen folgt nach einer halben Sekunde ein zweiter.
So bleibt die Geschwindigkeit gleich. Bei „Bewegung reduzieren“ bleibt die Linie ruhig.

## Tempo des Glasfadens (18.12.2026)

Ein Durchlauf dauert 1,5 Sekunden. Der Abstand zum zweiten Schimmer bleibt gleich.

## CI-Prüfung (18.12.2026)

CI führt `make check` auf Linux und `swift test --package-path widget` auf macOS aus. Der lokale Schnellcheck bleibt für gezielte Entwicklungsprüfungen verfügbar. Runner installieren die bereits lokal verwendete golangci-lint-Version 2.16.0. Gitleaks 8.30.1 prüft neue Git-Änderungen in CI und lokal vor Commits, damit versehentlich enthaltene Geheimnisse vor der Veröffentlichung erkannt werden. Die lokale Prüfung gibt nur den Status aus; CI deaktiviert Kommentare, Berichte und Uploads mit Fundstellen.

Der macOS-Job nutzt den Xcode-27-Runner (arm64), nachdem der macOS-26-Runner in der Warteschlange abgebrochen wurde. Der Swift-Pakettest und das Mindestziel macOS 26 bleiben gleich.

## Linux-Client: Verbindungskern (21.12.2026)

`threadgate` ist ein Go-Programm nur für den CachyOS-PC mit den Befehlen `import`, `up`, `down`, `toggle` und
`status`. Das Terminal-Dashboard folgt. Server und API bleiben unverändert.

Den Tunnel baut NetworkManager auf, angesprochen über D-Bus: kein root, keine Shell-Befehle. Neue Abhängigkeit
dafür: `github.com/godbus/dbus/v5`, reines Go und ohne weitere Pakete. Das D-Bus-Protokoll selbst zu schreiben
wäre mehr Code und fehleranfälliger. `internal/wg` bleibt der Weg zu WireGuard auf dem Server, der PC spricht
nur mit NetworkManager.

- **Schlüssel:** Der private Schlüssel liegt nur bei NetworkManager (`/etc/NetworkManager/system-connections`,
  root, 0600). Lesen und nutzen darf das Profil nur der importierende Nutzer und root. Fehler nennen die Zeile
  der Datei, nie ihren Inhalt. Meldungen von NetworkManager zum Import werden nicht weitergegeben.
- **Import:** Unbekannte Einträge wie `PostUp` oder ein zweiter Peer brechen ab, statt still zu entfallen.
- **Profil:** feste UUID, kein automatisches Verbinden. DNS-Priorität −50 und Suchdomain `~`, damit
  `systemd-resolved` nicht zusätzlich den Router fragt (T13). Am 21.12.2026 am echten Tunnel geprüft: IPv4, IPv6 und DNS laufen
  hindurch, nach dem Trennen ist alles wie vorher.
- **„Gesichert“** wie am Mac: Der Tunnel ist aktiv, die Route zum Panel führt hindurch und `/api/health` hat
  gerade geantwortet. NetworkManager allein meldet WireGuard auch ohne Handshake als aktiv.
- Antwortet der Server nach `up` nicht, bleibt der Tunnel stehen. Trennen würde den Verkehr am VPN vorbeileiten.

## Linux-Client: Terminal-Dashboard (21.12.2026)

`threadgate` ohne Argumente öffnet das Dashboard: Zustand, Antwortzeit, VPN-Adresse, Verlauf von Download und
Upload und die letzten Ereignisse. `c` verbindet oder trennt, `q` schließt, das VPN bleibt dabei, wie es ist.
Farben und Aufbau wie bei `gatewatch`.

Neue Abhängigkeiten: `charm.land/bubbletea/v2` für Tastatur, Größenänderungen und das Wiederherstellen des Terminals und
`charm.land/lipgloss/v2` für Farben. Beide sind reines Go und stecken nur in `cmd/threadgate`, nicht im Server.
Rahmen und Balken zeichnet eigener Code.

- „Gesichert“ gilt höchstens 12 Sekunden nach der letzten Antwort, gemessen mit der Wanduhr. Die monotone Uhr
  steht im Ruhezustand, eine alte Antwort sähe danach frisch aus.
- Wechselt der Tunnel oder führt die Route an ihm vorbei, zählen frühere und noch laufende Antworten nicht mehr.
- Die Zähler kommen aus `/sys/class/net`, der Verlauf bleibt nur im Speicher.

## Linux-Client: Leiste und Meldungen (21.12.2026)

`threadgate watch` schreibt bei jeder Änderung eine JSON-Zeile mit `state` und, wenn eine Meldung angebracht ist,
`event`. Die Quickshell-Leiste startet es, zeigt den Zustand und die Meldungen. Ein eigener Dienst entfällt.
`desktop/` enthält die Komponente und das Installationsskript.

- Prüfung und Regeln für „Gesichert“ teilt sich `watch` mit dem Dashboard (`monitor.go`).
- Meldungen wie am Mac (D-42): Unterbrechung nach acht Sekunden ohne bestätigte Verbindung, danach die Entwarnung.
  Dazu kommt „Tunnel weggefallen“, denn dann läuft der Verkehr ohne VPN weiter. Nur für Verbindungen, die einmal
  bestätigt waren.
- Ob jemand selbst getrennt hat, sagt der Grund im Signal `StateChanged` von NetworkManager. Es zählt der erste
  Grund, spätere Signale nennen nur die Folge. Mit dem Signal gilt der Tunnel sofort als beendet, sonst würde die
  letzte Antwort die Warnung nach dem eigenen Trennen wieder scharf schalten.
- Alle 30 Sekunden wiederholt `watch` den Zustand. Ist die Leiste weg, scheitert das Schreiben und `watch` endet.
  Endet umgekehrt `watch`, zeigt die Leiste nicht weiter „gesichert“.
- Die Zeilen enthalten weder Adressen noch Schlüssel.

## Linux-Client: Kill Switch (21.12.2026)

Ein systemd-Dienst lädt feste nftables-Regeln in eine eigene Tabelle. `threadgate` schaltet ihn über D-Bus, eine
polkit-Regel erlaubt das genau einem Nutzer für genau diesen Dienst. Damit läuft kein eigener Code als root. Ein
eigener root-Dienst wäre mehr privilegierter Code, Regeln in `ufw` würden sich mit den vorhandenen mischen.

- **Keine Ausnahme für bestehende Verbindungen**, sie liefen sonst nach dem Wegfall des Tunnels außen weiter.
- DNS (53, 853) und das VPN-Netz gehen nur durch den Tunnel, auch nicht zum Router. DNS über HTTPS ins Internet
  ist wie alles andere gesperrt.
- Eigenes Trennen schaltet ihn aus, aber erst nach dem Tunnel. Nach einem Neustart ist er aus.
- Einschalten nur bei „Gesichert“. Antwortet der Server danach nicht, wird er zurückgenommen, auch nach Strg+C.
- Ein nicht lesbarer Zustand gilt nie als „aus“.
- **Grenze:** `threadgate` sieht den Dienst, nicht die Regeln selbst, denn die liest nur root. Löscht ein anderes
  Programm mit root-Rechten alle nftables-Regeln, zeigt die Leiste ihn weiter als aktiv.
- Die Regeln prüft `desktop/killswitch/test.sh` in eigenen Netzwerk-Namespaces.

## Linux-Client: Leak-Check (21.12.2026)

Prüft dasselbe wie die Mac-App, dazu IPv4. Gelesen wird nur lokaler Zustand, die einzige Anfrage geht an den eigenen
Server (`blocker.threadgate.home.arpa`).

- **DNS:** `/etc/resolv.conf` und dahinter `systemd-resolved` über D-Bus. Jeder bekannte Nameserver muss der im Tunnel
  sein, auch wenn `resolved` einen anderen gerade nicht bevorzugt. Gar kein Nameserver zählt als Leak, denn dann fragt
  `resolved` eingebaute öffentliche Server.
- **IPv4 und IPv6:** Der Kernel nennt die Absenderadresse für ein öffentliches Ziel. Gesendet wird dabei nichts.
- „Kein Leak gefunden“ steht nur da, wenn alles geprüft werden konnte. „Nicht geprüft“ ist kein Erfolg.
- Ein inaktiver Blocker ist kein Leak und ändert den Exit-Code nicht.

## Linux-Client: Fenster (22.12.2026)

Ein Rechtsklick auf das Schild öffnet ein Fenster im Stil von Windows XP, darin ein kleines Terminal mit den
Ausgaben. Die Farben kommen vom Wallpaper. Das Terminal-Dashboard bleibt und ist im Fenster verlinkt.

- Das Fenster startet nur `threadgate` mit festen Befehlen, ohne Shell. Eigene Logik für das VPN hat es nicht.
- Adresse und Antwortzeit kommen aus `threadgate status`, solange das Fenster offen ist. `watch` bleibt ohne Adressen.
- Ein Profil ersetzen geht nur getrennt und nach einer Rückfrage, denn der alte Schlüssel ist danach weg.
- Vom Pfad der Gerätedatei zeigt das Fenster nur den Namen.

## Linux-Client: Installation (21.12.2026)

`desktop/install.sh` installiert, aktualisiert und entfernt Programm, Leiste und Kill Switch. Es läuft als normaler
Nutzer und ruft `sudo` nur für den Kill Switch.

- **Ankerzeilen statt Patch:** Der erste Entwurf nutzte `patch`. Ändert sich im Rice eine Nachbarzeile, fügt `patch` mit
  Unschärfe denselben Block ein zweites Mal ein. Jetzt sucht das Skript je Datei genau eine Zeile und prüft vorher, ob
  der Eintrag schon da ist.
- Erst werden alle Dateien geprüft, dann die erste geändert. Entfernt werden nur Zeilen, die unverändert von uns sind.
- Beim Entfernen kommt der Kill Switch zuerst. Scheitert das, bleibt `threadgate` da, um ihn auszuschalten.
- Das VPN-Profil bleibt beim Entfernen liegen: Der private Schlüssel lässt sich nicht wiederherstellen.
