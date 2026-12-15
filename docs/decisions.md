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
