# AGENTS.md – Kurzregeln für Coding-Agents

- **Erst lesen:** `docs/decisions.md`, `docs/api.md`, `docs/data-model.md`, `docs/threat-model.md`.
- **Checks:** `make check` muss vor jedem Commit grün sein. Tests nie abschwächen oder löschen, damit sie grün werden.
- **Lokal starten:** `make dev` (WireGuard simuliert, kein root).
- **Sprache:** Code, Bezeichner und Commits auf Englisch (Conventional Commits). UI-Texte und Doku auf Deutsch, per Du, kurz.
- **WireGuard** nur über `internal/wg.Interface`. Keine Shell-Befehle (`wg`, `ip`) aus Go heraus. Nie `ReplacePeers`.
- **Geheimnisse** (Private Keys, PSKs, Tokens, Passwörter, Configs) nie loggen, nie in Fehlermeldungen, nie in Git, nie in Testausgaben.
- **Private Keys von Geräten** werden nie gespeichert.
- **Panel** lauscht nie auf `0.0.0.0` oder `::`.
- **Neue Abhängigkeit** nur mit Begründung in `docs/decisions.md`.
- **Server** (echter VPS): nichts ausführen, sondern Befehle vorschlagen und auf Freigabe warten.
- **Entscheidung getroffen?** Eintrag in `docs/decisions.md`.
