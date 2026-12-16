# Design-Plan: neues Interface

Stand 2026-12-16. Umgesetzt in Phase 4, wartet auf Freigabe.

## Richtung

Violett wie man es von Proton VPN kennt, weiche Apple-artige Flächen, flüssige Federanimationen.
Aus Leons Portfolio kommt der Charakter (große fette Überschriften, Schwung, spürbares Drücken),
nicht der Neo-Brutalismus (dicke Rahmen, harte Schatten, schiefe Sticker, Punktraster).

## Farben (eigene Töne, nicht Protons Marke kopiert)

| Token | Hell | Dunkel |
|---|---|---|
| Hintergrund | #F6F4FC | #100D1A |
| Fläche | #FFFFFF | #1A1628 |
| Text | #17132A | #F1EEFB |
| Gedämpft | #615B78 | #A8A1C2 |
| Akzent | #6C4BF4 | #9D85FF |
| Akzent weich | #ECE7FE | #2A2248 |

Status bleibt grün, gelb und rot. Höchstens ein dezenter Violett-Verlauf, nur in der Schleuse. Kein Neon.
Kontraste werden beim Bauen nach WCAG AA nachgemessen.

## Form und Schrift

- Überschriften in Bricolage Grotesque (wie im Portfolio), lokal eingebunden, kein Google-Fonts-Aufruf. Fließtext in der Systemschrift.
- Größere Radien (Flächen 22 px, Buttons als Pille), weiche violett getönte Schatten statt Rahmenlinien.
- Glas-Effekt nur bei der unteren Leiste am Handy und bei Dialogen.
- Handy: schwebende Tab-Leiste. Desktop: ruhige Seitenleiste.

## Schleuse (das eine auffällige Element)

Größer, eigene Fläche mit Tiefe: Torflügel schwingen mit Feder auf und zu, beim Öffnen läuft Wasser
in Violett ein. Der echte Traffic bleibt die Linie, jetzt mit weichem Fließen zwischen den Messwerten.

## Bewegung

- Federkurve per CSS `linear()`: kleine Reaktionen 200 ms, Zustandswechsel 350 ms, Schleuse 600 ms.
- Buttons geben beim Drücken nach (Skalierung 0,97).
- Seitenwechsel mit View Transitions, Auswahl im Umschalter gleitet mit, Dialoge kommen als Sheet von unten.
- Neue und gelöschte Geräte klappen weich auf und zu.
- `prefers-reduced-motion` schaltet alles ab.
- Nur CSS und Web Animations, keine Svelte-Transitions (die CSP `style-src 'self'` blockiert sie).

## Abweichungen von der ursprünglichen Vorgabe (Abschnitt 8)

Akzent Violett statt frei gewählt, ein dezenter Verlauf in der Schleuse, längere Animationen als 150–250 ms.

## Reihenfolge

1. Farben, Radien, Schrift, Federkurven als Tokens.
2. Grundbausteine und Navigation.
3. Schleuse.
4. Übersicht und Geräteliste, danach Screenshots zur Freigabe (375 und 1440 px, hell und dunkel).

Vorschlag: zusammen mit Phase 4 (echte Daten), damit Animationen an echten Zuständen geprüft werden.
