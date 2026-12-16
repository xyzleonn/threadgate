# deploy/

- `server/`: Vorlagen für die Server-Einrichtung von Hand (`docs/server-setup.md`).
- `deploy.sh` (Mac) und `install.sh` (Server): Installation und Update (`docs/deploy.md`).
- `*.service`, `*.timer`, `backup.sh`, `restore-test.sh`: Dienst, tägliches Backup, Probe-Wiederherstellung.
- `test-install.sh`: spielt Installation, Update und Rollback lokal durch.

Optional in `/etc/schleuse/schleuse.env`: `SCHLEUSE_EMERGENCY_NAME=MacBook Air` benennt das Notfall-Gerät im
Panel. Danach `systemctl restart schleuse`.
