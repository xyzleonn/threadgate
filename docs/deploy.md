# Schleuse installieren (Phase 5)

Voraussetzung: Der Server ist nach `server-setup.md` eingerichtet.

## Installieren und aktualisieren

Auf dem Mac, im Ordner `schleuse/`:

    ./deploy/deploy.sh --dry-run --endpoint <SERVER_IPV4>:51820   # Vorschau
    ./deploy/deploy.sh --endpoint <SERVER_IPV4>:51820             # erste Installation
    ./deploy/deploy.sh                                            # jedes Update

Ist der Dienst nach einem Update nicht gesund, stellt das Skript Programm, Units und Datenbank wieder her.
Die Vorschau kopiert die Dateien nach `/root/schleuse-release`, ändert sonst aber nichts.

## Admin-Konto

Auf dem Server, einmalig. Das Passwort tippst du selbst ein:

    runuser -u schleuse -- schleuse admin init

## Panel öffnen

Mit verbundenem VPN: <http://10.66.0.1:8787>. Von außen ist es nicht erreichbar.

## Backup und Wiederherstellung

Täglich nach `/var/lib/schleuse/backups/` (die letzten 14). Ein Backup enthält Preshared Keys und den
Passwort-Hash, behandle es wie ein Passwort.

    systemctl start schleuse-backup          # sofort sichern
    /usr/local/lib/schleuse/restore-test.sh  # prüfen, ob sich das neueste einspielen lässt

Wirklich wiederherstellen:

    systemctl stop schleuse
    runuser -u schleuse -- schleuse restore /var/lib/schleuse/backups/<datei>.db
    systemctl start schleuse

Kopie auf den Mac (der Server allein ist kein Backup):

    scp 'schleuse:/var/lib/schleuse/backups/daily-*.db' ~/SchleuseBackups/

## Entfernen

    systemctl disable --now schleuse schleuse-backup.timer

Die VPN-Verbindungen aus `wg0.conf` laufen weiter.
