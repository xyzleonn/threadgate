# Mac-App

Braucht macOS 26, Xcode und die WireGuard-App mit einem Tunnel namens `schleuse`.

    ./widget/install.sh      # testen, bauen, nach /Applications kopieren, starten

Die App hat ein Fenster und ein Menü in der Menüleiste:

Das Menü hat keinen eigenen Hintergrund: Es zeigt das Systemglas, die Karten sind Glas. Mit „Transparenz reduzieren“
werden sie deckend, mit „Kontrast erhöhen“ bekommen sie einen Rand. Das Symbol ist ein Template-Bild; die Zustände
unterscheiden sich nur durch die Form.

- **Verbindung:** großer Knopf, Status, Server, Up-/Download, VPN-IP.
- **Übersicht:** eine eigene Mac-Seite mit Live-Werten, Geräten und Verlauf. Sie nutzt dieselbe Anmeldung
  wie die anderen Server-Seiten.
- **Geräte:** eine eigene Mac-Seite. Hinzufügen (**⌘N**) mit QR-Code, umbenennen, pausieren, neu
  einrichten, löschen. QR-Code und Datei gibt es nur einmal.
- **Server:** eine eigene Mac-Seite für Server-Adresse, DNS, MTU, Passwort, Sitzungen und Backup.
- Übersicht, Geräte und Server gehen nur bei verbundenem Tunnel. Einmal mit dem Admin-Passwort
  anmelden, die Anmeldung gilt für alle drei Seiten.
- **Einstellungen:** Erscheinungsbild, Autostart.
- Tabs mit **⌘1** bis **⌘5**, Verbinden und Trennen überall mit **⌃⌥V**.

Anderer Tunnelname: `defaults write local.schleuse.bar tunnel <Name>`.

## Blocker

Der Tab „Blocker“ zeigt, wie viele Domains der Server sperrt. Du kannst Domains erlauben, einzelne Listen abschalten und die Listen sofort aktualisieren. Änderungen wirken nach ein paar Sekunden für alle Geräte. Unter „Domain prüfen“ siehst du, ob und von welcher Liste eine Adresse gesperrt ist. „10 Min. pausieren“ schaltet das Sperren für alle Geräte kurz ab; danach läuft es von selbst wieder.

## Wann „Verbunden“ grün ist

Die App liest den Status und die Schnittstelle des benannten Tunnels aus macOS. Sie prüft, ob der
Netzwerkpfad zum Panel die IPv4-Adresse dieser Schnittstelle verwendet. Alle fünf Sekunden fragt sie
den Server unter /api/health ab. Grün bedeutet, dass die letzte Prüfung erfolgreich war und höchstens
zwölf Sekunden zurückliegt. Bei einem Fehler, beim Aufwachen oder nach einem Netzwechsel entfällt
die Bestätigung. Das Schloss in der Menüleiste folgt derselben Prüfung.

Damit weißt du, dass das Panel geantwortet hat und WireGuard auf dem Server verfügbar war. Den letzten
Handshake, die Internetverbindung und die tatsächlichen DNS-Wege prüft die Anzeige nicht direkt.
Ohne Bestätigung verschwinden die Server-Seiten. Ein offener QR-Code bleibt stehen, sichere ihn trotzdem gleich.

## Kill Switch

Einmal installieren, mit verbundenem VPN:

    sudo ./widget/killswitch/install.sh              # entfernen: … --remove

Danach gibt es unter „Verbindung“ den Schalter. Ist er an, sendet der Mac nur noch durch den Tunnel, außer
zum Server selbst, für DHCP und ins Heimnetz (ohne DNS). Bricht der Tunnel ab, bleibt die Sperre. Beim Verbinden in der App muss
die Sperre bestätigt sein, sofern du sie eingeschaltet hast. Beim manuellen Trennen in der App
oder mit ⌃⌥V öffnet sie sich erst, wenn macOS die Trennung bestätigt. Nach einem Neustart ist sie aus, bis wieder verbunden wird.

**⌘Q** und „Beenden“ im Dock schließen nur das Fenster, Threadgate läuft in der Menüleiste weiter.
Ganz beendest du die App im Menü mit **Ganz beenden**. Abmelden, Neustart und Ausschalten beenden
sie wie gewohnt.

Beim ganzen Beenden mit aktiver oder unklarer Sperre hast du drei Möglichkeiten. Mit **Sperre behalten**
bleibt die Firewall unverändert. **Sperre aufheben** beendet die App erst, wenn das Aufheben bestätigt
ist. Mit **Abbrechen** bleibst du in der App. Das gilt für reguläres Beenden.

Wenn du eine ältere Version des Hilfsskripts nutzt, führe die Installation bei verbundenem VPN erneut
aus, damit Fehler beim Abfragen der Firewall als unbekannter Zustand gemeldet werden.

Die Installation erlaubt deinem Benutzer genau das eine Skript ohne Passwort (`/etc/sudoers.d/`). Damit kann
auch jedes andere Programm unter deinem Konto die Sperre ein- und ausschalten.

Notfall, falls das Netz hängt: `sudo /usr/local/libexec/schleuse-killswitch off` oder den Mac neu starten.

## Grenzen

- Die Dauer zählt, seit die App den Tunnel verbunden sieht.
- „Deine IP“ zeigt getrennt nichts an: Dafür müsste die App einen fremden Dienst fragen.
- Ist in der WireGuard-App „On-Demand“ aktiv, verbindet sie sich nach dem Trennen wieder.
- Ad-hoc signiert: nur für den eigenen Mac.

## Rückmeldung bei Netzwechsel und Ruhezustand

Nach dem Aufwachen oder einem Netzwechsel prüft Threadgate neu. Das Schloss zeigt eine bestätigte
Verbindung erst wieder, wenn der Server antwortet. Unter **Einstellungen** kannst du VPN-Meldungen
und den Verbindungston einschalten. Die Entwarnung folgt auf eine gemeldete Unterbrechung.

Mit **Verbindung prüfen** im Fenster oder Menü siehst du die einzelnen Prüfergebnisse. Dazu gehören ein
Leak-Test (fragt macOS den DNS-Server im Tunnel, geht IPv6 durch den Tunnel) und ob der
Tracker-Blocker antwortet. Kein fremder Dienst wird dafür gefragt. Unter
**Verbindungsverlauf** findest du die letzten Ereignisse seit dem Start der App. Der Verlauf wird
beim Beenden verworfen. In den Einstellungen wählst du auch, ob die Menüleiste die Latenz oder die
gesamte Datenrate anzeigen soll und ob bei Datenverkehr ein Schimmer über den Glasfaden im Menü gleitet.
**Sensible Daten ausblenden** zeigt Server-Adresse, VPN-IPs, DNS und Netz als Punkte, etwa für
Screenshots. Gerätenamen und Datenmengen bleiben sichtbar, ebenso der QR-Code beim Einrichten.
