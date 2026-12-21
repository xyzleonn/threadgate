#!/usr/bin/env bash
# Tests the kill switch rules between two throwaway network namespaces. The
# network of this computer is not touched.
set -euo pipefail
cd "$(dirname "$0")"
self=$PWD/$(basename "$0")

if [[ ${1:-} != inside ]]; then
  # CI images may forbid unprivileged namespaces but have sudo without password.
  if unshare -rn true 2>/dev/null; then exec unshare -rn "$self" inside; fi
  exec sudo -n unshare -n "$self" inside
fi

# Peer namespace: plays the VPN server, the router, the internet, all in one.
unshare -n sleep 60 &
peer=$!
trap 'kill $(jobs -p) 2>/dev/null || true' EXIT
for _ in {1..50}; do [[ $(readlink /proc/$peer/ns/net) != $(readlink /proc/self/ns/net) ]] && break; sleep 0.05; done
there() { nsenter -t "$peer" -n "$@"; }

ip link set lo up
for link in lan0 threadgate; do
  ip link add "$link" type veth peer name "p$link" netns "$peer"
  ip link set "$link" up
  there ip link set "p$link" up
done
there ip link set lo up
ip addr add 192.168.178.38/24 dev lan0
ip addr add 10.66.0.12/24 dev threadgate
ip -6 addr add fd00::38/64 dev lan0 nodad
there ip addr add 192.168.178.1/24 dev plan0
there ip addr add 10.66.0.1/24 dev pthreadgate
there ip addr add 203.0.113.10/32 dev lo # the VPN server
there ip addr add 198.51.100.7/32 dev lo # somewhere on the internet
there ip -6 addr add fd00::1/64 dev plan0 nodad
there ip -6 addr add 2001:db8::7/128 dev lo
ip route add default via 192.168.178.1
ip -6 route add default via fd00::1
there ip route add 172.17.0.0/24 via 192.168.178.38

# A container behind this computer.
unshare -n sleep 60 &
box=$!
for _ in {1..50}; do [[ $(readlink /proc/$box/ns/net) != $(readlink /proc/self/ns/net) ]] && break; sleep 0.05; done
ip link add docker0 type veth peer name eth0 netns "$box"
ip addr add 172.17.0.1/24 dev docker0
ip link set docker0 up
inbox() { nsenter -t "$box" -n "$@"; }
inbox ip addr add 172.17.0.2/24 dev eth0
inbox ip link set eth0 up
inbox ip route add default via 172.17.0.1
echo 1 > /proc/sys/net/ipv4/ip_forward

nsenter -t "$peer" -n python3 -I -c '
import socket, selectors
sel = selectors.DefaultSelector()
for port in (53, 80, 853, 51820, 51821):
    s = socket.socket(socket.AF_INET6, socket.SOCK_DGRAM)
    s.setsockopt(socket.IPPROTO_IPV6, socket.IPV6_V6ONLY, 0)
    s.setsockopt(socket.IPPROTO_IPV6, socket.IPV6_RECVPKTINFO, 1)
    s.setsockopt(socket.IPPROTO_IP, socket.IP_PKTINFO, 1)
    s.bind(("::", port)); sel.register(s, 1)
while True:
    for k, _ in sel.select():
        d, anc, _, a = k.fileobj.recvmsg(99, 99)
        # answer from the address that was asked
        k.fileobj.sendmsg([d], [x for x in anc if x[0] == socket.IPPROTO_IPV6], 0, a)
' &

ask='
import socket, sys
s = socket.socket(socket.AF_INET6 if ":" in sys.argv[1] else socket.AF_INET, socket.SOCK_DGRAM)
s.settimeout(0.4)
try:
    s.connect((sys.argv[1], int(sys.argv[2]))); s.send(b"x"); s.recv(9)
except OSError:
    sys.exit(1)
'
failed=0
check() { # yes|no, name, command...
  local want=$1 name=$2 got=no
  shift 2
  if "$@"; then got=yes; fi
  [[ $got == "$want" ]] || { echo "FAIL $name: got $got, want $want"; failed=1; }
}
udp() { python3 -I -c "$ask" "$@"; }
boxed() { nsenter -t "$box" -n python3 -I -c "$ask" "$@"; }

for _ in {1..40}; do udp 198.51.100.7 80 && udp 2001:db8::7 80 && break; sleep 0.1; done
# Without the rules everything must work, or the test proves nothing.
for target in "198.51.100.7 80" "2001:db8::7 80" "192.168.178.1 53" "203.0.113.10 51820" "203.0.113.10 51821" "10.66.0.1 53"; do
  check yes "before: $target" udp $target
done
check yes "before: container" boxed 198.51.100.7 80

# A connection that is open already must not go on past the tunnel.
coproc OLD { python3 -I -u -c '
import socket, sys
s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); s.settimeout(0.4); s.connect(("198.51.100.7", 80))
for _ in sys.stdin:
    try: s.send(b"x"); s.recv(9); print("yes")
    except OSError: print("no")
'; }
old() { local answer; echo >&"${OLD[1]}"; read -r answer <&"${OLD[0]}"; [[ $answer == yes ]]; }
check yes "before: open connection" old
sed -e 's/@FAMILY@/ip/' -e 's/@ADDRESS@/203.0.113.10/' -e 's/@PORT@/51820/' killswitch.nft | nft -f -
check no  "open connection" old
check no  "internet" udp 198.51.100.7 80
check no  "internet over IPv6" udp 2001:db8::7 80
check yes "VPN server" udp 203.0.113.10 51820
check no  "other port of the VPN server" udp 203.0.113.10 51821
check yes "home network" udp 192.168.178.1 80
check yes "home network over IPv6" udp fd00::1 80
check no  "DNS of the router" udp 192.168.178.1 53
check no  "DNS over TLS of the router" udp 192.168.178.1 853
check no  "DNS of the router over IPv6" udp fd00::1 53
check yes "DNS through the tunnel" udp 10.66.0.1 53
check no  "container to the internet" boxed 198.51.100.7 80
check no  "container to the router's DNS" boxed 192.168.178.1 53
check yes "container to the home network" boxed 192.168.178.1 80

ip route replace default dev threadgate via 10.66.0.1 onlink
there ip route add 10.66.0.12/32 dev pthreadgate 2>/dev/null || true
check yes "internet through the tunnel" udp 198.51.100.7 80
ip link set threadgate down
ip route replace default via 192.168.178.1
check no "internet after the tunnel went away" udp 198.51.100.7 80
check no "VPN network past the tunnel" udp 10.66.0.1 80
check yes "VPN server after the tunnel went away" udp 203.0.113.10 51820

nft destroy table inet threadgate_killswitch
check yes "after switching off" udp 198.51.100.7 80
[[ $failed == 0 ]] && echo "Kill switch rules: ok"
exit $failed
