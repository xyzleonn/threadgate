# desktop/

Threadgate in der Leiste des CachyOS-PCs (Hyprland mit Quickshell). Beschriftungen auf Englisch, wie der Rest der Leiste.

- **Schild** neben Bluetooth: Haken = gesichert, Ausrufezeichen = Server antwortet nicht oder Zustand unbekannt, durchgestrichen = getrennt, Schloss = getrennt und Internet durch den Kill Switch gesperrt, leer = in Arbeit. Ohne VPN-Profil bleibt es ausgeblendet.
- **Linksklick** oder `Strg+Alt+V` verbindet oder trennt, **Rechtsklick** öffnet das Dashboard.
- **Meldungen**, wenn der Server 8 Sekunden als nicht erreichbar gilt, wenn er wieder antwortet und wenn der Tunnel wegfällt. Keine Meldung, wenn du selbst trennst.

## Einbauen

`threadgate` muss in `~/.local/bin` liegen. Aus dem Hauptordner des Repos:

```
cp desktop/quickshell/Vpn.qml ~/.config/quickshell/
patch -b -p1 -d ~/.config < desktop/rice.patch
~/.config/hypr/scripts/restart-shell
```

`patch -b` hebt die alten Dateien als `.orig` auf. Ein Update des Rice überschreibt die Änderungen, danach die Schritte wiederholen.
Rückgängig: `patch -R -p1 -d ~/.config < desktop/rice.patch`, `Vpn.qml` löschen, Shell neu starten.

## Leak-Check

`l` im Dashboard oder `threadgate leakcheck` prüft, ob DNS, IPv4 und IPv6 durch den Tunnel gehen und ob der Tracker-Blocker antwortet. Kein fremder Dienst wird gefragt.

Nicht geprüft wird, ob ein Browser eigenes „sicheres DNS“ (DNS über HTTPS) nutzt. Das läuft auch durch den Tunnel, umgeht aber den Tracker-Blocker.

## Kill Switch

Sperrt alles, was nicht durch den Tunnel läuft, auch wenn der Tunnel wegfällt. Erlaubt bleiben der VPN-Server und das Heimnetz außer DNS. Container unterliegen denselben Regeln. `ufw` bleibt unverändert.

```
sudo desktop/killswitch/install.sh
threadgate killswitch on
```

- Einschalten geht nur bei „Gesichert“, auch mit `k` im Dashboard.
- Trennst du mit Threadgate, geht er mit aus. Trennst du anders, etwa mit `nmcli`, bleibt er an.
- **Notausgang ohne Internet:** `threadgate killswitch off` oder den PC neu starten.
- Nach einem neuen VPN-Profil mit anderer Serveradresse das Skript erneut starten.
- Entfernen: `sudo desktop/killswitch/install.sh --remove`

Das Skript legt drei Dateien an: die Regeln in `/etc/threadgate/`, den Dienst `threadgate-killswitch.service`, eine polkit-Regel, mit der dein Nutzer genau diesen Dienst starten und stoppen darf.
