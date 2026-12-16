# Design-Plan: neues Interface

Stand 2026-12-16. Umgesetzt in Phase 4, wartet auf Freigabe.

## Richtung

„Liquid Glass“ wie bei Apple: durchscheinende Scheiben mit heller Kante vor weichem Licht, ruhig und fein.
Violett bleibt der Akzent. Der erste Entwurf (Portfolio-Schrift, satte Flächen, Torflügel mit Knöpfen)
wirkte kindlich und ist verworfen.

## Form und Schrift

- Nur die Systemschrift (auf Apple-Geräten SF Pro). Überschriften halbfett, große Zahlen dünn.
- Scheiben: Weichzeichner mit erhöhter Sättigung, 1-px-Glanzkante, weicher Schatten. Werte als Tokens in `app.css`.
- Hinter dem Glas drei feste, weiche Lichtfelder.
- Bei `prefers-reduced-transparency` werden die Flächen deckend.
- Echte Lichtbrechung gibt es nicht: Safari kann SVG-Filter nicht als Weichzeichner anwenden.

## Schleuse (das eine auffällige Element)

Zwei Glasscheiben. Läuft der Tunnel, ziehen sie sich zu schmalen Leisten an den Rand zurück, dazwischen
läuft der echte Traffic als feine Linie. Bei Störung schließen sie sich mit rotem Rand.

## Bewegung

Federkurven per CSS `linear()` mit kaum sichtbarem Überschwingen, Sheets, View Transitions.
Nur CSS und Web Animations (CSP). `prefers-reduced-motion` schaltet alles ab.

## Abweichungen von der Vorgabe (Abschnitt 8)

Auf Leons Wunsch: violetter Akzent, Glas auf allen Flächen, violette Lichtverläufe, längere Animationen.
