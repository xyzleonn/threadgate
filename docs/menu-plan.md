# Plan: Menü in der Menüleiste

Stand 2026-12-17. Umgesetzt mit Weg A (nur Template); das Systemglas reichte ohne `NSVisualEffectView`. Betrifft nur `widget/` (keine Server-, WireGuard-, Tunnel- oder DNS-Logik).

## Ziel

Das Menü soll wie die anderen Menüleisten-Werkzeuge wirken: durchscheinendes Glas, das Hintergrund und Wallpaper
durchlässt, ein Symbol mit dem Gewicht der Systemsymbole und ruhige, native Zeilen. Violett/Blau bleibt der Akzent.

## Warum es jetzt „plain“ wirkt

1. **Das Panel ist deckend.** [PanelView.swift:64](../widget/Sources/SchleuseBar/PanelView.swift) legt `Backdrop()` hinter alles.
   Das ist ein undurchsichtiger blauer Verlauf ([Theme.swift:57](../widget/Sources/SchleuseBar/Theme.swift)). Das Systemmaterial des
   Fensters scheint nie durch.
2. **Glas auf Glas auf Farbe.** Die Karte (`card`) füllt zusätzlich mit 70 % Weiß und einem Rand. Im Hauptfenster gibt es
   echtes `glassEffect` ([MainWindow.swift:108](../widget/Sources/SchleuseBar/MainWindow.swift)), im Menü nicht.
3. **Das Symbol ist handgezeichnet und dünn.** [MenuMark.swift](../widget/Sources/SchleuseBar/MenuMark.swift) zeichnet 19 × 16 pt mit
   1,3–1,5 pt Strichstärke. Systemsymbole sind in der Menüleiste kräftiger und optisch auf eine Mitte ausgerichtet.
4. **Die Zeilen sind eigene Buttons** (`MenuRow`) mit Akzent-Hover, nicht das ruhige Systemgefühl.

## Entscheidung für dich

Das Menüleisten-Symbol selbst kann macOS nicht durchsichtig oder farbig machen: Es ist ein Template-Bild, das System färbt
es und legt es auf die durchscheinende Menüleiste. „Wie die anderen“ heißt hier: gleiches Gewicht, gleiche Größe, gleiche
Ausrichtung. Zwei Wege:

- **A: nur Template (empfohlen).** Wie Wi-Fi, Control Center und die meisten Werkzeuge. Zustände unterscheiden sich weiter nur durch
  die Form.
- **B: Template plus kleiner farbiger Punkt** (grün bei gesichert, rot bei Problem). Besser sichtbar, aber das Symbol wird
  dann nicht mehr vom System eingefärbt und sticht aus der Leiste heraus.

## Aufgaben

Jede Aufgabe endet mit `cd widget && swift test` grün und einem Screenshot des geöffneten Menüs.

### 1. Ausgangsbild festhalten

Vier Screenshots des Menüs (hell, dunkel; je auf hellem und dunklem Wallpaper), dazu die Menüleiste im Zustand
gesichert, getrennt, verbindend und Problem. Liegen im Scratchpad, nicht im Repo (sie könnten Adressen zeigen).

### 2. Deckenden Hintergrund entfernen

- `Backdrop()` aus `PanelView` löschen, `.frame(width: 304)` und Innenabstand bleiben.
- Schauen, ob das `.window`-Fenster von `MenuBarExtra` das Systemglas selbst zeigt. Falls ja, ist nichts weiter nötig.
- Falls nein: `.containerBackground(.regularMaterial, for: .window)` an `PanelView`. Reicht das nicht, ein `NSVisualEffectView`
  (Material `.popover`) hinter dem Inhalt. Das ist der unsichere Teil des Plans, daher zuerst ausprobieren.
- Mit „Transparenz reduzieren“ muss es deckend werden (`accessibilityReduceTransparency`, wie `Card`), mit „Kontrast
  erhöhen“ bekommt es einen sichtbaren Rand.

### 3. Karten und Zeilen auf Glas umstellen

- Tempo/Kill-Switch-Karte: `glassEffect(.regular, in: RoundedRectangle(cornerRadius: 14, style: .continuous))` statt 70 %-Weiß-Fläche,
  ohne zusätzlichen Schatten im Menü. Die Karten liegen in einem `GlassEffectContainer`, damit sie zusammen rendern.
- Neue Stil-Variante `Card` für das Menü (z. B. `card(radius:, inMenu: true)`), die Reduce-Transparency-Fallbacks bleiben erhalten.
- `MenuRow`: Hover als sehr leichte Füllung (`.primary.opacity(0.08)`) mit Akzent nur beim Drücken, Abstände wie ein Systemmenü,
  Schriftgröße `.body`/13 pt, Kürzel in `.secondary`.

### 4. Kopfbereich

- Der Kreis hinter dem Zustandssymbol wird eine Glasscheibe (`glassEffect(.regular.tint(style.colour.opacity(0.25)), in: .circle)`)
  statt flacher Tönung, wie schon in [Orb.swift:63](../widget/Sources/SchleuseBar/Orb.swift).
- Titel und Untertitel bleiben, der Schalter ebenfalls.
- Zustandswechsel (gesichert ↔ getrennt) mit einer kurzen Feder-Animation (`.smooth(duration: 0.3)`) und `contentTransition(.symbolEffect)`
  beim Symbol. Mit „Bewegung reduzieren“ keine Animation.

### 5. Menüleisten-Symbol

- `MenuMark.image` neu zeichnen: 18 pt hoch, Strichstärke 1,75 pt (wie SF-Symbole „regular“), optische Mitte an der Menüleiste.
  Formen der vier Zustände bleiben unterscheidbar ohne Farbe.
- `.busy` nutzt jetzt 45 % Alpha, das ist auf heller Leiste kaum lesbar. Stattdessen gestrichelter Faden oder die halbe Stärke.
- Prüfen auf Retina (2×) und 1×, in hellem und dunklem Modus, mit Wert (`menuMetric`) und ohne.
- Nur bei Weg B: kleiner Punkt als zweite, nicht-Template-Ebene.

### 6. Texte und Barrierefreiheit

- Kontrast der Texte (`Theme.text`, `Theme.secondary`) über sehr hellem und sehr dunklem Wallpaper prüfen. Bei Bedarf in den
  Karten ein dünnes Material unterlegen statt die Textfarbe zu ändern.
- VoiceOver-Reihenfolge und -Beschriftungen bleiben, Test mit „Transparenz reduzieren“, „Kontrast erhöhen“ und „Bewegung reduzieren“.

### 7. Doku und Abschluss

- `docs/widget.md`: Abschnitt Menü aktualisieren. `docs/decisions.md`: Eintrag „Menü nutzt Systemglas statt eigenem Hintergrund“
  mit Weg A oder B.
- `swift test`, App installieren (`widget/install.sh`, `open -a Threadgate`), Vorher-/Nachher-Screenshots ansehen.
  `make check` läuft unverändert mit, weil kein Go- oder Web-Code berührt wird.
- Erst auf „push“ von dir committen (Commit auf Englisch, Conventional Commits).

## Nicht Teil dieses Plans

Neue Funktionen im Menü (z. B. Blocker pausieren), ein anderes Fenster-Layout, Änderungen am Verhalten des Tunnels oder Kill Switch.

## Risiken

- Wie viel Glas ein `MenuBarExtra(.window)` von selbst bekommt, hängt von der macOS-Version ab. Aufgabe 2 klärt das als Erstes
  und entscheidet, ob ein `NSVisualEffectView` nötig ist.
- Glas über sehr buntem Wallpaper kann Text unruhig machen. Deshalb Aufgabe 6 mit Extremfällen.
