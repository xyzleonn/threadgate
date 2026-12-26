# Threadgate auf dem CachyOS-PC

`threadgate` verbindet diesen PC mit dem VPN: als Fenster, als Dashboard im Terminal, als Befehl und als Schild in der Leiste
(Hyprland mit Quickshell). Den Tunnel baut NetworkManager auf. Für andere Distributionen ist es nicht gedacht.

## Installieren

Du brauchst Go ab 1.27 (`sudo pacman -S go`) und eine Gerätedatei aus dem Panel oder der Mac-App (**Geräte → ⌘N**).
Kopiere sie per USB-Stick oder `scp`, nicht per Chat oder Mail: Sie enthält den privaten Schlüssel.

```
./desktop/install.sh
threadgate import <datei>
./desktop/install.sh
```

Der erste Lauf installiert Programm und Leiste, der zweite den Kill Switch, denn der braucht die Serveradresse aus dem
Profil. Er fragt dafür nach deinem Passwort und schaltet nichts ein. Lösch danach die Gerätedatei und alle Kopien.

| Aufgabe | Befehl |
|---|---|
| Aktualisieren, auch nach einem Update des Rice | `./desktop/install.sh` |
| Ohne Kill Switch, ohne `sudo` | `./desktop/install.sh --no-killswitch` |
| Alles entfernen, das VPN-Profil bleibt | `./desktop/install.sh --remove` |
| Neue Gerätedatei | `threadgate down`, `threadgate import -replace <datei>`, dann `./desktop/install.sh` |

Das Skript ändert nur seine eigenen Zeilen in `Bar.qml`, `shell.qml` und `hyprland.lua`. Findet es die Stelle dafür
nicht, ändert es nichts und nennt die Datei. Alte Dateien liegen in `~/.local/state/threadgate-backup-…`.

## Benutzen

| | |
|---|---|
| `threadgate` | Dashboard: `c` verbinden oder trennen, `k` Kill Switch, `l` Leak-Check, `q` schließen |
| `threadgate up`, `down`, `toggle`, `status` | dasselbe als Befehl; `status` endet nur mit 0, wenn „Gesichert“ |
| `Strg+Alt+V` oder Linksklick auf das Schild | verbinden oder trennen |
| Rechtsklick auf das Schild | Fenster: verbinden, Kill Switch, Leak-Check, Profil importieren oder ersetzen |

„Gesichert“ heißt: Der Server hat in den letzten 12 Sekunden durch den Tunnel geantwortet. Das VPN verbindet sich nie
von selbst, auch nicht nach einem Neustart. Schließt du das Dashboard, bleibt es an.

**Das Schild:** Haken = gesichert, Ausrufezeichen = Server antwortet nicht oder Zustand unbekannt, durchgestrichen =
getrennt, Schloss = getrennt und Internet gesperrt, leer = in Arbeit. Ohne VPN-Profil ist es ausgeblendet.

**Meldungen** kommen, wenn der Server nicht mehr antwortet, wenn er wieder da ist und wenn der Tunnel wegfällt. Trennst
du selbst, kommt keine.

## Kill Switch

Sperrt alles, was nicht durch den Tunnel läuft, auch wenn der Tunnel wegfällt. Erlaubt bleiben der VPN-Server und das
Heimnetz außer DNS. Für Container gelten dieselben Regeln. `ufw` bleibt unverändert.

- Ein mit `k` oder `threadgate killswitch on`, nur bei „Gesichert“.
- Trennst du mit Threadgate, geht er mit aus. Trennst du anders, etwa mit `nmcli`, bleibt er an.
- Nach einem Neustart ist er aus.
- **Notausgang ohne Internet:** `threadgate killswitch off` oder den PC neu starten.

Dafür liegen die Regeln in `/etc/threadgate/`, der Dienst `threadgate-killswitch.service` und eine polkit-Regel im
System. Dein Nutzer darf damit genau diesen Dienst starten und stoppen.

## Leak-Check

`l` oder `threadgate leakcheck` prüft, ob DNS, IPv4 und IPv6 durch den Tunnel gehen und ob der Tracker-Blocker
antwortet. Kein fremder Dienst wird gefragt. Nutzt ein Browser eigenes „sicheres DNS“ (DNS über HTTPS), merkt der Test
das nicht: Das läuft auch durch den Tunnel, umgeht aber den Blocker.

## Fehlerbehebung

| Symptom | Lösung |
|---|---|
| Kein Internet, Schloss in der Leiste | Schild anklicken oder `threadgate killswitch off` |
| „Server antwortet nicht“ | `threadgate down`, dann `threadgate up`. Bleibt es, den Server prüfen: [README](../README.md#troubleshooting) |
| Kill Switch geht nicht an | Neues Profil mit anderer Serveradresse? `./desktop/install.sh` erneut starten |
| Schild fehlt | Profil vorhanden (`threadgate status`)? Nach einem Rice-Update `./desktop/install.sh` |
| `threadgate` nicht gefunden | `~/.local/bin` in den `PATH` aufnehmen |

Entscheidungen und Grenzen: [decisions.md](decisions.md) ab „Linux-Client“, [Bedrohungsmodell](threat-model.md).
