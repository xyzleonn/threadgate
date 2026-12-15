# Datenmodell

Quelle der Wahrheit: [`internal/store/migrations/`](../internal/store/migrations/). Diese Seite erklärt das Warum.

```text
admin (1 Zeile)          sessions
                         ─ token_hash (SHA-256)
devices ─┬─< traffic_hourly (device, hour)
         └── counter_state (letzter Kernel-Zählerstand)
settings (key → JSON)
```

## devices

| Spalte | Typ | Bedeutung |
|---|---|---|
| `id` | int | stabile ID für API und URLs |
| `name` | text, unique (ohne Groß/Klein) | 1–40 Zeichen, z. B. „iPhone“ |
| `kind` | `phone · tablet · laptop · desktop · other` | wählt das Symbol |
| `mode` | `full · vpn_only` | „Alles über den VPN“ bzw. „Nur Heimnetz der Schleuse“ |
| `host` | int 10–254, unique | ergibt `10.66.0.<host>` und `<ULA>::<host>` (D-04) |
| `public_key` | text, unique | Public Key des Geräts |
| `preshared_key` | text | nötig, um den Peer nach einem Neustart wieder einzutragen |
| `paused` | 0/1 | 1 = nicht in `wg0` |
| `last_handshake_at` | int, NULL | zuletzt gesehener Handshake, überlebt Neustarts |

**Nicht gespeichert:** der private Key des Geräts, Endpoint-IPs, besuchte Ziele, DNS-Anfragen.

**Status in der UI** (berechnet, nicht gespeichert):
- `aktiv`: Handshake ≤ 3 min her
- `inaktiv`: „zuletzt aktiv vor …“
- `nie verbunden`: `last_handshake_at` ist NULL
- `pausiert`: `paused = 1`

## Manuelle Peers (Notfall-Gerät)

Sie stehen nicht in der DB. Die API liest sie live aus `wg0` und gibt sie mit `managed: false` zurück. Sie haben keinen Verlauf, nur Live-Werte.

## traffic_hourly / counter_state

- Der Collector liest alle 2 s die Kernel-Zähler (Live-Raten), bildet die Differenz zum letzten Stand und schreibt alle 10 s in die aktuelle Stunde (D-19).
- Sinkt ein Zähler, wurde der Peer neu angelegt (Neustart, Pause). Dann ist das Delta der neue Wert selbst (D-06).
- Zeilen, die älter als 31 Tage sind, löscht derselbe Job.
- `rx` = vom Gerät empfangen (sein **Upload**), `tx` = an das Gerät gesendet (sein **Download**).

## sessions

- Das Cookie enthält 32 zufällige Bytes (base64url). Die DB speichert nur den SHA-256-Hash.
- Ablauf: 12 h ohne Aktivität, spätestens nach 7 Tagen.
- „Alle Sessions beenden“ löscht alle Zeilen.

## settings

| key | Beispiel | Bedeutung |
|---|---|---|
| `endpoint` | `"203.0.113.10:51820"` | Server-Adresse für Client-Configs |
| `dns` | `["10.66.0.1"]` | DNS für Client-Configs |
| `theme` | `"system"` | `light · dark · system` |
| `mtu` | `1420` | aus Phase 1; `0` = Client entscheidet |

Die VPN-Netze sind **keine** Einstellung, sondern Startparameter (D-22).
