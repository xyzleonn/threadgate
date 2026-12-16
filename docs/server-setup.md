# Server einrichten (Phase 1)

Getestet auf netcup, Debian 13.8. Alle Befehle laufen auf dem Server als root, sofern nichts anderes dabeisteht.
Die Vorlagen liegen in `deploy/server/`. Das Netz (`10.66.0.0/24`, `fdd2:8840:f04b::/64`) und `eth0` sind dort fest eingetragen.

Voraussetzungen: Login per SSH-Key funktioniert, das root-Passwort für die netcup-Konsole ist bekannt,
IPv6 ist auf `eth0` statisch konfiguriert (`sysctl net.ipv6.conf.eth0.accept_ra` ergibt 0).

## 1. Pakete

    apt-get update && apt-get full-upgrade
    apt-get install wireguard-tools nftables unbound unattended-upgrades apt-listchanges

Vom Mac aus die Vorlagen kopieren: `scp -r deploy/server schleuse:/root/schleuse-config`

## 2. SSH nur mit Key

Ziel: `/etc/ssh/sshd_config.d/10-schleuse.conf`. Erst anwenden, wenn der Key-Login klappt.

    install -m 644 /root/schleuse-config/10-schleuse-sshd.conf /etc/ssh/sshd_config.d/10-schleuse.conf
    sshd -t && systemctl reload ssh

Danach in einem zweiten Terminal den Login prüfen, bevor du das erste schließt.

## 3. Weiterleitung und WireGuard

    install -m 644 /root/schleuse-config/99-schleuse-sysctl.conf /etc/sysctl.d/99-schleuse.conf
    sysctl --system
    (umask 077; printf '[Interface]\nAddress = 10.66.0.1/24, fdd2:8840:f04b::1/64\nListenPort = 51820\nPrivateKey = %s\n' "$(wg genkey)" > /etc/wireguard/wg0.conf)
    systemctl enable --now wg-quick@wg0

## 4. Firewall (mit automatischem Zurücksetzen)

Ziel: `/etc/nftables.conf`. Vorher die netcup-Konsole offen halten.

    cp -a /etc/nftables.conf /root/nftables.conf.orig
    systemd-run --unit=schleuse-fw-rollback --on-active=120 /usr/sbin/nft flush ruleset
    nft -f /root/schleuse-config/nftables.conf

In einem zweiten Terminal neu einloggen. Nur wenn das klappt:

    systemctl stop schleuse-fw-rollback.timer
    install -m 755 /root/schleuse-config/nftables.conf /etc/nftables.conf
    systemctl enable nftables

## 5. Unbound und automatische Updates

    install -m 644 /root/schleuse-config/unbound-schleuse.conf /etc/unbound/unbound.conf.d/schleuse.conf
    install -m 644 /root/schleuse-config/20auto-upgrades /etc/apt/apt.conf.d/20auto-upgrades
    unbound-checkconf && systemctl enable unbound && systemctl restart unbound

## 6. Neustart und Prüfung

    reboot
    # danach:
    systemctl --failed
    wg show
    dig @10.66.0.1 debian.org

Von außen darf nur SSH (TCP 22) und WireGuard (UDP 51820) erreichbar sein.

## 7. Notfall-Gerät und iPhone (manuelle Peers)

Manuelle Peers nutzen `.2` bis `.9`: Mac (Notfall-Gerät) `10.66.0.2`, iPhone `10.66.0.3`,
jeweils mit passender IPv6 und eigenem PresharedKey. Sie stehen in `/etc/wireguard/wg0.conf`.
Nach Änderungen: `wg syncconf wg0 <(wg-quick strip wg0)`.

Client-Einstellungen: `DNS = 10.66.0.1, fdd2:8840:f04b::1`, `AllowedIPs = 0.0.0.0/0, ::/0`,
`PersistentKeepalive = 25`, Endpunkt `<SERVER_IPV4>:51820`, MTU Standard (1420).
Private Schlüssel nirgends speichern außer in der WireGuard-App des Geräts.
