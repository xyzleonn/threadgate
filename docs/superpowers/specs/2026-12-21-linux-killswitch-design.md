# Kill Switch für den Linux-Client

**Ziel:** Fällt der Tunnel ungewollt weg, läuft kein Verkehr am VPN vorbei. Nur für diesen CachyOS-PC.
**Nicht das Ziel:** Schutz beim Hochfahren, dauerhaftes Sperren, Änderungen an `ufw` oder am Server.

## Verhalten
- `k` im Dashboard, `threadgate killswitch on|off|status`. Einschalten nur bei „Gesichert“. Antwortet der Server
  danach nicht durch den Tunnel, geht er wieder aus und meldet den Fehler.
- An: erlaubt sind Tunnel, Loopback, die Serveradresse, DHCP und das Heimnetz. DNS (53, 853) und das VPN-Netz
  gehen nur durch den Tunnel. Weitergeleiteter Verkehr (Container) unterliegt denselben Regeln.
- Tunnel fällt weg: bleibt an, neu verbinden geht. Meldung „Internet blockiert“.
- Selbst trennen mit Threadgate: erst trennen, dann Kill Switch aus (Entscheidung von Leon, 21.12.2026).
- Neustart: aus.

## Wege
1. **systemd-Dienst mit festen nft-Regeln, per polkit freigegeben (gewählt):** kein eigener Code mit root-Rechten.
2. Eigener root-Dienst mit D-Bus-Schnittstelle: mehr privilegierter Code ohne Zusatznutzen.
3. Regeln in `ufw`: vermischt sich mit den eigenen Regeln.

## Aufgaben
1. `desktop/killswitch/`: Regeln, Dienst, polkit-Regel, `install.sh`; `test.sh` prüft die Regeln in eigenen Netzwerk-Namespaces.
2. `internal/vpnclient/killswitch.go`: Zustand lesen und schalten über D-Bus (`State`, `Set`).
3. `cmd/threadgate`: Befehl, `down`/`toggle`, Dashboard, `watch` (`killSwitch` in der JSON-Zeile), `Vpn.qml`.
4. Doku, `make check`, PR. Danach Installation und echter Test nur mit Freigabe.

## Fälle, die Tests brauchen
- Schon offene Verbindungen dürfen nicht am Tunnel vorbei weiterlaufen.
- Tunnel weg, `down`: Kill Switch geht trotzdem aus.
- Nicht installiert: `up`, `down` und Dashboard funktionieren wie bisher.
- Falsche Serveradresse in den Regeln: Einschalten wird zurückgenommen.
- Abschalten scheitert: Fehler zeigen, nicht „aus“ behaupten.
