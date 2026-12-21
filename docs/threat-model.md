# Bedrohungsmodell

Stand: Phase 2. Wird in Phase 7 gegen den fertigen Code geprüft. ✓ = umgesetzt und durch Tests abgedeckt.

## Was schützen wir?

| Gut | Wo es liegt | Was passiert, wenn es wegkommt |
|---|---|---|
| Server-Private-Key | `/etc/wireguard/wg0.conf` (root, 0600) | Angreifer kann sich als Server ausgeben (mit Netzwerk-Position) |
| Preshared Keys der Geräte | SQLite (`schleuse`, 0600) | Allein wertlos: Für einen Tunnel braucht man auch den privaten Key des Geräts |
| Private Keys der Geräte | **nur** auf dem Gerät, einmal im QR-Code | Angreifer kann sich als dieses Gerät verbinden → Gerät im Panel löschen |
| Admin-Passwort-Hash | SQLite (Argon2id) | Offline-Raten, durch Argon2id stark gebremst |
| Session-Tokens | Browser-Cookie; in der DB nur als SHA-256 | Übernahme der Panel-Sitzung bis zum Ablauf |
| Backups | Download aus dem Panel | Enthalten PSKs und Passwort-Hash → wie die DB behandeln |
| Datenverkehr der Geräte | im Tunnel | Der VPS-Anbieter sieht ihn hinter dem Server unverschlüsselt (wie jeder ISP) |

## Wer greift an?

1. **Internet:** scannt Ports, rät SSH-Passwörter, sucht Admin-Panels.
2. **Gleiches WLAN wie ein Gerät** (Café, Hotel): liest und manipuliert unverschlüsselten Verkehr.
3. **Verlorenes oder gestohlenes Gerät:** hat einen gültigen WireGuard-Key.
4. **Böse Website im Browser des Admins:** versucht CSRF oder DNS-Rebinding gegen das Panel.
5. **VPS-Anbieter / Behörden:** haben Zugriff auf die Maschine. *Davor schützt Schleuse nicht.*

## Vertrauensgrenzen

```text
Internet ──(51820/udp, 22/tcp)──> VPS
VPN-Netz 10.66.0.0/24 ──(DNS 53, Panel 8787)──> Server-Dienste
localhost ──> Panel (SSH-Tunnel für den ersten Zugriff)
```

## Bedrohungen und Gegenmaßnahmen

| # | Bedrohung | Gegenmaßnahme | Phase |
|---|---|---|---|
| T1 | Panel aus dem Internet erreichbar | lauscht nur auf `127.0.0.1` und `10.66.0.1`; `0.0.0.0` wird beim Start abgelehnt; nftables lässt nur 22/tcp und 51820/udp öffentlich zu | 0 ✓, 1, 5 |
| T2 | Passwort raten | Argon2id, Rate-Limit pro Quell-IP und global, keine Nutzernamen-Aufzählung (es gibt nur einen Admin) | 2 ✓ |
| T3 | CSRF | `SameSite=Strict`, CSRF-Token-Header bei allen ändernden Anfragen | 2 ✓ |
| T4 | DNS-Rebinding (fremde Domain zeigt auf 127.0.0.1) | strenge Prüfung des `Host`-Headers gegen eine Allowlist | 2 ✓ |
| T5 | XSS | Svelte escaped standardmäßig, kein `{@html}` mit Nutzerdaten, strikte CSP ohne `unsafe-inline` | 0 ✓, 3 |
| T6 | Clickjacking | `frame-ancestors 'none'`, `X-Frame-Options: DENY` | 0 ✓ |
| T7 | Geheimnisse in Logs | Keys/Tokens nie loggen; Config-Antworten mit `Cache-Control: no-store`; Test, der Logs nach Key-Mustern durchsucht | 2 ✓ |
| T8 | Verlorenes Gerät | Gerät pausieren/löschen entfernt den Peer sofort aus `wg0` | 2 ✓ |
| T9 | Schleuse kompromittiert | eigener Nutzer, nur `CAP_NET_ADMIN`, gehärtete systemd-Unit (`ProtectSystem=strict` usw.), kein Zugriff auf den Server-Private-Key | 5 |
| T10 | Schleuse löscht das Notfall-Gerät | `wgctrl` nie mit `ReplacePeers`; Abgleich fasst nur Peers aus der DB an; Hosts `.2–.9` sind reserviert | 0 ✓, 2 ✓ |
| T11 | Aussperren durch Firewall-Änderung | Änderungen mit automatischem Rollback (`nft` + Timer), Hinweis auf die Hoster-Konsole | 1 |
| T12 | SSH-Brute-Force | nur Key-Login, Passwort-Login erst nach bestätigtem Key-Login abschalten | 1 |
| T13 | DNS-Leak | Unbound nur auf `10.66.0.1`; Client-Config setzt `DNS = 10.66.0.1`; Leak-Test auf echten Geräten und im Linux-Client (`threadgate leakcheck`) | 1 |
| T14 | IPv6-Leak | Modus „Alles“ routet `::/0` durch den Tunnel, auch wenn der Server kein IPv6 hätte | 1 |
| T18 | Tunnel auf dem Linux-PC fällt weg, Verkehr läuft offen weiter | freiwilliger Kill Switch mit eigener nftables-Tabelle; sperrt auch bestehende Verbindungen, DNS zum Router und Container | ✓ Skripttest |
| T15 | Backup gerät in falsche Hände | Hinweis in der UI; Datei mit restriktivem Namen, keine Server-Kopie im Web-Root | 2 ✓ |
| T17 | Fremde Blocklisten (Tracker-Blocker) | nur Domainnamen gelangen in die Unbound-Datei; eine Liste kann sperren, aber nicht umleiten; Abbruch bei fehlgeschlagenem oder winzigem Download; Ausnahmeliste und `--remove` | ✓ Skripttest |
| T16 | Lücke in Abhängigkeiten | wenige Abhängigkeiten, `govulncheck` und `npm audit` | 7 |

## Bewusst nicht abgedeckt

- **Anonymität.** Der Server läuft auf deinen Namen; der Anbieter kann den Verkehr sehen.
- **Kompromittierter Server mit root-Zugriff.** Dann ist alles verloren; Gerät-Keys neu ausstellen.
- **Traffic-Analyse** (Zeitpunkte, Paketgrößen).
- **Zero-Day im Kernel-WireGuard.** Automatische Sicherheitsupdates mindern das Risiko.

## Restrisiken

- Das Panel läuft im Tunnel über **HTTP**. Die Verbindung ist durch WireGuard verschlüsselt, aber der Browser behandelt `http://10.66.0.1` nicht als sichere Umgebung (keine Zwischenablage-API, `Secure`-Cookies gehen nicht). Über den SSH-Tunnel auf `127.0.0.1` gilt die Seite dagegen als sicher. Siehe D-07.
- Die Datenbank enthält PSKs. Wer `schleuse.db` und zusätzlich einen privaten Geräte-Key hat, kann sich verbinden. Deshalb Dateirechte 0600 und Backups wie Passwörter behandeln.
