# Schleuse

Selbst gehosteter VPN auf WireGuard-Basis: ein gehärteter Server, ein ruhiges Web-Panel und ein Desktop-Widget.

> **Stand: Phase 2 (Backend fertig, noch ohne Panel-Oberfläche).** Noch nicht für den Einsatz gedacht. Installation, Betrieb und Fehlerbehebung folgen ab Phase 5.

## Entwicklung

**Voraussetzungen:** Go ≥ 1.27, Node ≥ 24, `golangci-lint` 2.x, GNU Make.

```sh
make dev     # Backend (WireGuard simuliert) + Panel mit Hot Reload
             # → http://127.0.0.1:5173
make check   # Format, Lint, Typen, Tests, Build: alles muss grün sein
make build   # Linux-Binary mit eingebettetem Panel → bin/
make help    # alle Befehle
```

`make dev` braucht weder root noch WireGuard. Das Backend nutzt dann eine Attrappe ohne Geräte; mit `serve -mock -demo` gibt es ein Beispielgerät und simulierten Traffic. Login lokal: `schleuse-entwicklung` (D-16). Lokale Daten liegen in `.dev/` (nicht in Git, `make clean` löscht sie).

Die API ist in [docs/api.md](docs/api.md) beschrieben, die CLI zeigt `schleuse help`.

## Aufbau

```text
cmd/schleuse/      Start und CLI
internal/api/      HTTP, SSE, Middleware
internal/auth/     Login und Sessions
internal/peers/    Geräte, IP-Vergabe, Config, QR, Abgleich
internal/stats/    Live-Raten und Traffic-Verlauf
internal/syscheck/ Prüfung von Forwarding und DNS
internal/store/    SQLite und Migrationen
internal/wg/       WireGuard-Schnittstelle, Kernel und Mock
internal/webui/    eingebettetes Frontend
web/               Svelte-Frontend
desktop/           DMS-/Quickshell-Widget      (Phase 6)
deploy/            systemd, nftables, Unbound  (Phase 1/5)
docs/              Entscheidungen, API, Datenmodell, Bedrohungsmodell
```

## Doku

- [Entscheidungen](docs/decisions.md)
- [API](docs/api.md)
- [Datenmodell](docs/data-model.md)
- [Bedrohungsmodell](docs/threat-model.md)
