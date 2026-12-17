# API

Basis: `/api`. Alles JSON (UTF-8), außer SSE und Backup-Download.
Stand Phase 2: alles umgesetzt und getestet (`internal/api/api_test.go`).

## Konventionen

- **Auth:** Cookie `schleuse_session` (`HttpOnly`, `SameSite=Strict`, `Path=/`).
- **CSRF:** Jede Anfrage außer `GET`/`HEAD` braucht den Header `X-CSRF-Token`. Der Wert kommt aus `POST /auth/login` bzw. `GET /auth/session`.
- **Host-Check:** Erlaubt sind nur die Listen-Adressen, `localhost:<port>` bei Loopback und Einträge aus `-allowed-hosts`. Alles andere bekommt `421 wrong_host`, auch statische Dateien.
- **Bodies:** nur `Content-Type: application/json`, max. 64 KiB, unbekannte Felder → `400 invalid_json`.
- **Fehlerformat** für alle 4xx/5xx:
  ```json
  { "error": { "code": "device_name_taken", "message": "Es gibt schon ein Gerät mit diesem Namen." } }
  ```
  `code` ist stabil und englisch (für den Code), `message` ist deutsch (für die UI).
- **Zeiten:** RFC 3339 in UTC. **Bytes:** Ganzzahlen.
- **Geheimnisse** stehen nur in Antworten von `POST /devices` und `POST /devices/{id}/reissue`, immer mit `Cache-Control: no-store`.

## Endpunkte

### System

| Methode | Pfad | Auth | Zweck |
|---|---|---|---|
| GET | `/health` | nein | `{status, version, wireguard}` für Monitoring und Widget |
| GET | `/status` | ja | siehe `Status` unten |
| GET | `/events` | ja | SSE-Stream, siehe unten |

```ts
type Status = {
  version: string;
  wireguard: { up: boolean; interface: string; listenPort: number; publicKey?: string };
  checks: { forwarding: 'ok' | 'fail' | 'unknown'; dns: 'ok' | 'fail' | 'unknown' };
  devices: { active: number; total: number };   // inkl. manueller Peers
  rxRate: number;                                // Summe aller Peers, Bytes/s
  txRate: number;
  endpointConfigured: boolean;                   // false → Geräte anlegen geht nicht
};
```

### Blocker

| Methode | Pfad | Body | Antwort |
|---|---|---|---|
| GET | `/blocker` | – | `Blocker` |
| PUT | `/blocker` | `{allow: string[], disabled: string[]}` | `Blocker`; ersetzt Ausnahmen und abgeschaltete Listen. `400 invalid_domain`/`invalid_list`, `409 blocker_missing` |
| POST | `/blocker/refresh` | – | `Blocker`; Listen jetzt neu laden |
| POST | `/blocker/pause` | `{minutes: 10 \| 0}` | `Blocker`; 0 beendet die Pause |
| GET | `/blocker/check?domain=` | – | `{domain, blocked, rule?, lists: string[], allowed}`; liest die aktive Sperrliste |

```ts
type Blocker = {
  installed: boolean;
  count: number;              // gesperrte Domains
  updatedAt: string | null;   // letzter Download der Listen
  pending: boolean;           // Änderung noch nicht übernommen
  failed: boolean;            // letzte Änderung gescheitert, alter Stand gilt
  pausedUntil: string | null; // solange wird nichts gesperrt
  allow: string[];
  lists: { id: string; name: string; enabled: boolean }[];
};
```

### Auth

| Methode | Pfad | Body | Antwort |
|---|---|---|---|
| POST | `/auth/login` | `{password}` | `200 {csrfToken, expiresAt}` + Cookie; `401` falsches Passwort; `429` + `Retry-After` bei Rate-Limit (5 Fehlversuche / 15 min pro IP, 30 global) |
| GET | `/auth/session` | – | `{csrfToken, expiresAt}`; sonst `401 unauthorized` oder `409 no_admin` (noch kein Konto) |
| POST | `/auth/logout` | – | `204` |
| POST | `/auth/logout-all` | – | `204`, beendet alle Sessions |
| PUT | `/auth/password` | `{current, new}` | `204`, beendet alle anderen Sessions |

### Geräte

| Methode | Pfad | Body | Antwort |
|---|---|---|---|
| GET | `/devices` | – | `[Device]`, inkl. manueller Peers |
| POST | `/devices` | `{name, kind, mode}` | `201 {device, setup}` |
| GET | `/devices/{id}` | – | `Device` |
| PATCH | `/devices/{id}` | `{name?, kind?, paused?}` | `Device` |
| DELETE | `/devices/{id}` | – | `204` |
| POST | `/devices/{id}/reissue` | `{mode?}` | `{device, setup}`: neue Keys, gleiche IP, alte Config sofort ungültig |

```ts
type Device = {
  id: number | null;            // null bei manuellen Peers
  managed: boolean;             // false = Notfall-Gerät aus wg0.conf
  name: string;
  kind: 'phone' | 'tablet' | 'laptop' | 'desktop' | 'other';
  mode: 'full' | 'vpn_only' | null;
  status: 'active' | 'idle' | 'never' | 'paused';
  ipv4: string;                 // "10.66.0.10"
  ipv6: string | null;
  publicKey: string;
  lastHandshakeAt: string | null;
  rxBytesTotal: number;         // Upload des Geräts, Summe aus traffic_hourly
  txBytesTotal: number;         // Download des Geräts
  rxRate: number;               // Bytes/s, live
  txRate: number;
  createdAt: string | null;
};

// Nur einmal ausgeliefert, nie gespeichert.
type Setup = {
  config: string;               // komplette wg-quick-Config
  filename: string;             // "schleuse-iphone.conf"
  qrSvg: string;                // SVG, serverseitig erzeugt (keine externe Lib im Browser)
};
```

Es gibt keinen eigenen Download-Endpunkt. Das Panel erzeugt die `.conf`-Datei aus `setup.config` per Blob im Browser. So liegt der private Key nie unter einer abrufbaren URL.

### Statistik

| Methode | Pfad | Antwort |
|---|---|---|
| GET | `/stats/traffic?range=24h\|7d\|30d&device={id}` | `{range, bucket: "hour"\|"day", points: [{t, rx, tx}]}` |

`device` ist optional, ohne Angabe gilt die Summe aller Geräte. Lücken werden mit 0 aufgefüllt.

### Einstellungen und Backup

| Methode | Pfad | Body / Antwort |
|---|---|---|
| GET | `/settings` | `{endpoint, dns, mtu, theme, version, network: {ipv4, ipv6}}` |
| PATCH | `/settings` | Teilmenge davon; geänderte DNS-Werte gelten nur für **neu** erzeugte Configs |
| GET | `/backup` | `application/octet-stream`, konsistenter Snapshot per `VACUUM INTO` |

Das Wiederherstellen läuft absichtlich **nur über die CLI** (`schleuse restore <datei>`), weil dabei der Dienst stoppen muss.

## SSE `/events`

```text
event: snapshot
data: {"status": {...}, "devices": [Device, ...]}
```

- Alle 2 s ein vollständiger Snapshot. Bei wenigen Geräten ist das einfacher und robuster als Diffs.
- Alle 15 s ein Kommentar `: ping`, damit Proxies die Verbindung offen halten.
- Bei Logout oder abgelaufener Session sendet der Server `event: logout` und schließt den Stream.
- Höchstens 8 gleichzeitige Streams, danach `503 too_many_streams`.

## CLI

```text
schleuse serve                 Panel + API
schleuse admin init            Admin-Konto anlegen (Passwort ohne Echo, nie als Argument;
                               für Skripte: -password-stdin)
schleuse admin password        Passwort neu setzen, beendet alle Sessions
schleuse devices [-json]       Geräteliste (nur Datenbank, braucht kein WireGuard)
schleuse backup <datei>        Snapshot schreiben
schleuse restore <datei>       Snapshot einspielen (Dienst muss gestoppt sein)
schleuse version
```
