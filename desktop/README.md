# desktop/

Threadgate in der Leiste des CachyOS-PCs (Hyprland mit Quickshell). Beschriftungen auf Englisch, wie der Rest der Leiste.

- **Schild** neben Bluetooth: Haken = gesichert, Ausrufezeichen = Server antwortet nicht oder Zustand unbekannt, durchgestrichen = getrennt, leer = in Arbeit. Ohne VPN-Profil bleibt es ausgeblendet.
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
