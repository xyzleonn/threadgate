# AGENTS.md – Kurzregeln für Coding-Agents

- **Kontext:** Lies die für die Aufgabe relevanten Abschnitte in `docs/decisions.md`, `docs/api.md`, `docs/data-model.md` und `docs/threat-model.md`. Bei Netzwerk-, Auth- und Datenänderungen das Bedrohungsmodell berücksichtigen.
- **Checks:** `make check` muss vor jedem Commit grün sein. Tests nie abschwächen oder löschen, damit sie grün werden.
- **Lokal starten:** `make dev` (WireGuard simuliert, kein root).
- **Sprache:** Code, Bezeichner und Commits auf Englisch (Conventional Commits). UI-Texte und Doku auf Deutsch, per Du, kurz; README auf Englisch.
- **WireGuard** nur über `internal/wg.Interface`. Keine Shell-Befehle (`wg`, `ip`) aus Go heraus. Nie `ReplacePeers`.
- **Geheimnisse** (Private Keys, PSKs, Tokens, Passwörter, Configs) nie loggen, nie in Fehlermeldungen, nie in Git, nie in Testausgaben.
- **Private Keys von Geräten** werden nie gespeichert.
- **Panel** lauscht nie auf `0.0.0.0` oder `::`.
- **Neue Abhängigkeit** nur mit Begründung in `docs/decisions.md`.
- **Server** (echter VPS): nichts ausführen, sondern Befehle vorschlagen und auf Freigabe warten.
- **Architektur- oder Sicherheitsentscheidung?** Eintrag in `docs/decisions.md`.

- **Mac-App:** Bei Änderungen unter `widget/` zusätzlich `swift test --package-path widget`. CI prüft beide Plattformen.
