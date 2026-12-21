package vpnclient

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	resolvedName = "org.freedesktop.resolve1"
	resolvedPath = dbus.ObjectPath("/org/freedesktop/resolve1")
	resolvedIf   = resolvedName + ".Manager"

	// blockerName is a name that the blocklist on the server adds.
	blockerName = "blocker.threadgate.home.arpa."

	// Public addresses, only to ask the routing table. Nothing is sent there.
	public4 = "1.1.1.1:53"
	public6 = "[2606:4700:4700::1111]:53"
)

var (
	serverAddr      = netip.MustParseAddr("10.66.0.1")
	tunnelResolvers = []netip.Addr{serverAddr, netip.MustParseAddr("fdd2:8840:f04b::1")}
	resolvedStubs   = []netip.Addr{netip.MustParseAddr("127.0.0.53"), netip.MustParseAddr("127.0.0.54")}
)

// LeakResult says which way something takes.
type LeakResult int

// The results of a single check.
const (
	LeakUnknown LeakResult = iota
	ThroughTunnel
	OutsideTunnel
	NoRoute // cannot leave the computer at all
)

// BlockerState says whether the tracker blocker on the server is active.
type BlockerState int

// The states of the blocker.
const (
	BlockerUnknown BlockerState = iota
	BlockerOff
	BlockerOn
)

// LeakReport is the result of a leak check.
type LeakReport struct {
	DNS, IPv4, IPv6 LeakResult
	Blocker         BlockerState
}

// Leak reports whether something goes past the tunnel for sure.
func (r LeakReport) Leak() bool {
	return r.DNS == OutsideTunnel || r.IPv4 == OutsideTunnel || r.IPv6 == OutsideTunnel
}

// Tight reports whether nothing can go past the tunnel. Not knowing is not
// enough.
func (r LeakReport) Tight() bool {
	return !r.Leak() && r.DNS == ThroughTunnel && r.IPv4 != LeakUnknown && r.IPv6 != LeakUnknown
}

// LeakChecker reads local state: the resolver settings and the routing table.
// The only question that leaves the computer goes to our own server.
type LeakChecker struct {
	bus        bus
	resolvConf string
	server     string // DNS server in the tunnel
}

// LeakChecker returns a checker that uses the same bus connection.
func (m *NetworkManager) LeakChecker() *LeakChecker {
	return &LeakChecker{bus: m.service(resolvedName), resolvConf: "/etc/resolv.conf",
		server: netip.AddrPortFrom(serverAddr, 53).String()}
}

// Check examines a connected tunnel.
func (l *LeakChecker) Check(ctx context.Context, iface string) LeakReport {
	link, err := net.InterfaceByName(iface)
	if err != nil {
		return LeakReport{}
	}
	addrs, err := interfaceAddrs(iface)
	if err != nil {
		return LeakReport{}
	}
	r := LeakReport{DNS: l.dns(ctx, link.Index), IPv4: routeLeak(ctx, addrs, public4), IPv6: routeLeak(ctx, addrs, public6)}
	// Past the tunnel, the address would belong to someone else.
	if routeLeak(ctx, addrs, l.server) == ThroughTunnel {
		r.Blocker = l.blocker(ctx)
	}
	return r
}

// dns follows the two ways programs find a name server: /etc/resolv.conf, and
// systemd-resolved behind it. Every server must be ours, even if resolved
// would prefer the tunnel at the moment.
func (l *LeakChecker) dns(ctx context.Context, link int) LeakResult {
	text, err := os.ReadFile(l.resolvConf)
	if err != nil {
		return LeakUnknown
	}
	found, viaResolved := false, false
	for line := range strings.Lines(string(text)) {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "nameserver" {
			continue
		}
		found = true
		addr, err := netip.ParseAddr(fields[1])
		switch {
		case err != nil:
			return LeakUnknown
		case slices.Contains(resolvedStubs, addr):
			viaResolved = true
		case !slices.Contains(tunnelResolvers, addr):
			return OutsideTunnel
		}
	}
	if !found {
		return LeakUnknown
	}
	if !viaResolved {
		return ThroughTunnel
	}
	v, err := l.bus.property(ctx, resolvedPath, resolvedIf, "DNS")
	servers, ok := v.([][]any)
	if err != nil || !ok {
		return LeakUnknown
	}
	for _, s := range servers {
		var index, family int32
		var raw []byte
		if dbus.Store(s, &index, &family, &raw) != nil {
			return LeakUnknown
		}
		addr, _ := netip.AddrFromSlice(raw)
		if int(index) != link || !slices.Contains(tunnelResolvers, addr) {
			return OutsideTunnel
		}
	}
	if len(servers) == 0 {
		return OutsideTunnel // resolved falls back to public servers
	}
	return ThroughTunnel
}

// routeLeak asks the kernel which source address it would use for a target.
// Connecting a UDP socket sends nothing.
func routeLeak(ctx context.Context, tunnel []netip.Addr, target string) LeakResult {
	conn, err := (&net.Dialer{}).DialContext(ctx, "udp", target)
	if errors.Is(err, syscall.ENETUNREACH) || errors.Is(err, syscall.EHOSTUNREACH) {
		return NoRoute
	}
	if err != nil {
		return LeakUnknown
	}
	defer func() { _ = conn.Close() }()
	local, err := netip.ParseAddrPort(conn.LocalAddr().String())
	if err != nil {
		return LeakUnknown
	}
	if slices.Contains(tunnel, local.Addr().Unmap()) {
		return ThroughTunnel
	}
	return OutsideTunnel
}

// blocker asks our server directly, so a cached answer cannot mislead.
func (l *LeakChecker) blocker(ctx context.Context) BlockerState {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	r := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, l.server)
	}}
	addrs, err := r.LookupNetIP(ctx, "ip4", blockerName)
	var dnsErr *net.DNSError
	switch {
	case errors.As(err, &dnsErr) && dnsErr.IsNotFound:
		return BlockerOff
	case err != nil:
		return BlockerUnknown
	case slices.ContainsFunc(addrs, func(a netip.Addr) bool { return a.Unmap() == serverAddr }):
		return BlockerOn
	}
	return BlockerOff
}
