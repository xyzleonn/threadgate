<p align="center">
  <img src="docs/img/banner.png" width="100%" alt="Threadgate: your own VPN with a WireGuard server, web panel, and native Mac app">
</p>

<p align="center"><strong><a href="#setup">Set it up yourself ↓</a></strong></p>

<p align="center">
  <img src="https://img.shields.io/badge/Swift-0e1521?style=flat-square&logo=swift&logoColor=white" alt="Swift">
  <img src="https://img.shields.io/badge/Go-0e1521?style=flat-square&logo=go&logoColor=white" alt="Go">
  <img src="https://img.shields.io/badge/Svelte-0e1521?style=flat-square&logo=svelte&logoColor=white" alt="Svelte">
  <img src="https://img.shields.io/badge/WireGuard-0e1521?style=flat-square&logo=wireguard&logoColor=white" alt="WireGuard">
  <img src="https://img.shields.io/badge/Debian-0e1521?style=flat-square&logo=debian&logoColor=white" alt="Debian">
</p>

Your own WireGuard-based VPN: a hardened server, a web panel, and a native Mac app. Built for a
single person on a small personal server. In the code and on the server, the project is named
`schleuse`.

<img src="docs/img/verbindung.png" width="380" alt="Mac app: connection view with Kill Switch"> <img src="docs/img/uebersicht.png" width="380" alt="Mac app: overview with traffic and history">

<img src="docs/img/geraete.png" width="380" alt="Mac app: device list"> <img src="docs/img/server.png" width="380" alt="Mac app: server settings">

<img src="docs/img/blocker.png" width="380" alt="Mac app: tracker blocker with domain check and exceptions">

Addresses are redacted in the screenshots.

## Features

- Create devices and connect them to the WireGuard app via QR code
- View active devices and traffic live, with history for 24 hours, 7 days, and 30 days
- Pause, reconfigure, or delete devices
- Daily backups and updates with automatic rollback
- Everything also available natively in the Mac app: connection, overview, devices, and server
- Kill Switch on Mac, disconnect notifications, and launch at login
- Toggle the VPN on Mac from the menu bar or with **⌃⌥V**
- Client for a CachyOS PC: terminal dashboard, bar, settings window tinted to your wallpaper, Kill Switch, and leak check

The tunnel itself is run by the official WireGuard app. The Mac app toggles it and checks whether
the server responds through it.

## Setup

You need a server running Debian 13 with static IPv4 and IPv6 addresses and root access via SSH key,
plus Go ≥ 1.27, Node ≥ 24, and GNU Make on your Mac. In `~/.ssh/config`, the server is named
`schleuse`.

1. **Set up the server** (SSH, WireGuard, firewall, DNS, automatic updates): follow steps 1 to 6 in
   [docs/server-setup.md](docs/server-setup.md). The templates assume `eth0` and the subnets
   `10.66.0.0/24` and `fdd2:8840:f04b::/64`.
2. **Install schleuse**, from the `schleuse/` directory on your Mac:

       (cd web && npm ci)
       ./deploy/deploy.sh --dry-run --endpoint <SERVER_IPV4>:51820
       ./deploy/deploy.sh --endpoint <SERVER_IPV4>:51820

3. **Create the admin account**, with a password of at least 12 characters:

       ssh -t schleuse 'runuser -u schleuse -- schleuse admin init'

4. **Add your first device.** No device is on the VPN yet, so connect over SSH:

       ssh -L 8787:127.0.0.1:8787 schleuse

   Open <http://127.0.0.1:8787>, add a device, and scan the QR code. On a computer, download the
   config file instead and import it into the WireGuard app.

After that, you can reach the panel while connected to the VPN at <http://10.66.0.1:8787>. It is
not accessible from the outside. After a server reboot, everything starts automatically.

## Operations

| Task | Command |
|---|---|
| Update | `./deploy/deploy.sh` |
| Enable or update tracker blocker | `./deploy/blocklist.sh` (disable: `--remove`) |
| Run backup now | `ssh schleuse systemctl start schleuse-backup` |
| Verify backup | `ssh schleuse /usr/local/lib/schleuse/restore-test.sh` |
| Forgot password | `ssh -t schleuse 'runuser -u schleuse -- schleuse admin password'` |
| Logs | `ssh schleuse journalctl -u schleuse -n 50` |

Restoring, copying backups to your Mac, and uninstalling: [docs/deploy.md](docs/deploy.md).
Mac app: [docs/widget.md](docs/widget.md). CachyOS PC: [docs/linux.md](docs/linux.md).

**Panel on iPhone:** turn on the VPN, open `http://10.66.0.1:8787` in Safari, sign in, and save it
via **Share → Add to Home Screen**. It will launch full-screen with its own icon.

**Tracker and malware blocker:** `./deploy/blocklist.sh` configures Unbound to block ad, tracking,
and malware domains using uBlock Origin lists, refreshed daily. Only rules that block an entire
domain are imported: ads served from the same domain as the site remain. If it blocks too much,
allow the domain in the app under “Blocker”. There and in the web panel (including on iPhone) you
can test individual domains, disable specific lists, or pause the blocker for 10 minutes. After an
update, run `./deploy/deploy.sh` and `./deploy/blocklist.sh` once to enable this.
Apps and browsers that use their own encrypted DNS bypass the blocker.

## Troubleshooting

| Symptom | Check |
|---|---|
| Panel does not load | Is the VPN connected? `ssh schleuse systemctl status schleuse` |
| “WireGuard is not responding” | `systemctl status wg-quick@wg0` |
| Connected, but pages do not load | `systemctl status unbound`, `dig @10.66.0.1 debian.org` |
| No handshake | Is UDP 51820 open? Is the endpoint in settings correct? Is the device clock accurate? |
| Some sites hang | Set MTU to 1380 in settings and reconfigure the device |
| Locked out of the network | Use the netcup console (SCP), run `nft flush ruleset`, and inspect the rules |

## Speed

Upload measured with `networkQuality` on a Mac over Wi-Fi, five alternating pairs (2026-12-16),
median:

| | Upload | Latency |
|---|---|---|
| without VPN | 76 Mbit/s | 24 ms |
| with VPN | 58 Mbit/s | 43 ms |

Values vary widely (40 to 83 Mbit/s without VPN). The server itself is not the bottleneck: it
uploads at several hundred Mbit/s.

## Limitations

- **Not for anonymity.** The server is registered in your name; websites see its IP address.
- The panel speaks HTTP. Traffic is encrypted by the tunnel, not by the web page itself.
- The Kill Switch is only available on Mac and the CachyOS PC, each requiring its own installation
  ([Mac](docs/widget.md), [CachyOS](docs/linux.md)).
- Single server, single admin. Login lockouts are stored in memory and reset on restart.
- Security updates install automatically, but a new kernel only takes effect after
  `ssh schleuse reboot`.
- The subnets and `eth0` are hardcoded in the templates and service definitions.
- The Mac app only tracks connection duration from when it sees the tunnel, and is only ad-hoc
  signed.

What schleuse protects against and what it does not: [docs/threat-model.md](docs/threat-model.md).

## Development

Also requires `golangci-lint` 2.x.

```sh
make dev              # backend with simulated WireGuard + panel → http://127.0.0.1:5173
make check            # format, lint, types, tests, build, install test
cd web && npm run e2e # end-to-end tests (Chromium and WebKit)
./widget/install.sh   # build and install the Mac app (macOS 26, Xcode)
./desktop/install.sh  # build and install the client on the CachyOS PC
```

Local login: `schleuse-entwicklung` (D-16). `serve -mock -demo` shows a sample device with traffic.
See also: [API](docs/api.md), [Data Model](docs/data-model.md), [Decisions](docs/decisions.md).

## License

[MIT](LICENSE)