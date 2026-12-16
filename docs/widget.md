# Mac-App

Braucht macOS 26, Xcode und die WireGuard-App mit einem Tunnel namens `schleuse`.

    ./widget/install.sh      # testen, bauen, nach /Applications kopieren, starten

Die App hat ein Fenster und ein Menü in der Menüleiste:

- **Verbindung:** großer Knopf, Status, Server, Up-/Download, VPN-IP.
- **Übersicht, Geräte, Server:** das Web-Panel, nur bei verbundenem Tunnel. Einmal mit dem Admin-Passwort
  anmelden. Gerätedateien und Backups speicherst du über den üblichen Sichern-Dialog.
- **Einstellungen:** Erscheinungsbild, Autostart.
- Tabs mit **⌘1** bis **⌘5**, Verbinden und Trennen überall mit **⌃⌥V**.

Anderer Tunnelname: `defaults write local.schleuse.bar tunnel <Name>`.

## Wann „Verbunden“ grün ist

macOS verrät anderen Apps nicht, wann der letzte Handshake war. Die App fragt deshalb alle fünf Sekunden
`http://10.66.0.1:8787/api/health` durch den Tunnel. Grün ist nur, wenn in den letzten zwölf Sekunden eine
Antwort kam, sonst gelb. Ist nur der Schleuse-Dienst aus, steht sie ebenfalls auf gelb.

## Kill Switch

Einmal installieren, mit verbundenem VPN:

    sudo ./widget/killswitch/install.sh              # entfernen: … --remove

Danach gibt es unter „Verbindung“ den Schalter. Ist er an, sendet der Mac nur noch durch den Tunnel, außer
zum Server selbst, für DHCP und ins Heimnetz (ohne DNS). Bricht der Tunnel ab, bleibt die Sperre. Trennst du
in der App oder mit ⌃⌥V, geht sie auf. Nach einem Neustart ist sie aus, bis wieder verbunden wird.

Die Installation erlaubt deinem Benutzer genau das eine Skript ohne Passwort (`/etc/sudoers.d/`). Damit kann
auch jedes andere Programm unter deinem Konto die Sperre ein- und ausschalten.

Notfall, falls das Netz hängt: `sudo /usr/local/libexec/schleuse-killswitch off` oder den Mac neu starten.

## Grenzen

- Die Dauer zählt, seit die App den Tunnel verbunden sieht.
- „Deine IP“ zeigt getrennt nichts an: Dafür müsste die App einen fremden Dienst fragen.
- Ist in der WireGuard-App „On-Demand“ aktiv, verbindet sie sich nach dem Trennen wieder.
- Ad-hoc signiert: nur für den eigenen Mac.
