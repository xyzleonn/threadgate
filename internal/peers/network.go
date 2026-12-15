package peers

import (
	"errors"
	"fmt"
	"net/netip"
)

// Host numbers. .1 is the server, .2–.9 are reserved for manual peers such
// as the emergency device (D-04).
const (
	ServerHost = 1
	MinHost    = 10
	MaxHost    = 254
)

// Network is the VPN address plan: an IPv4 /24 and an IPv6 /64.
// A device with host number h gets V4.h and V6::h.
type Network struct {
	V4 netip.Prefix
	V6 netip.Prefix
}

// ParseNetwork validates and normalises the address plan.
func ParseNetwork(v4, v6 string) (Network, error) {
	p4, err := netip.ParsePrefix(v4)
	if err != nil {
		return Network{}, fmt.Errorf("IPv4-Netz: %w", err)
	}
	if !p4.Addr().Is4() || p4.Bits() != 24 {
		return Network{}, errors.New("IPv4-Netz muss ein /24 sein, z. B. 10.66.0.0/24")
	}
	p6, err := netip.ParsePrefix(v6)
	if err != nil {
		return Network{}, fmt.Errorf("IPv6-Netz: %w", err)
	}
	if !p6.Addr().Is6() || p6.Addr().Is4In6() || p6.Bits() != 64 {
		return Network{}, errors.New("IPv6-Netz muss ein /64 sein, z. B. fdd2:8840:f04b::/64")
	}
	return Network{V4: p4.Masked(), V6: p6.Masked()}, nil
}

// Addrs returns the IPv4 and IPv6 address for a host number.
func (n Network) Addrs(host int) (netip.Addr, netip.Addr) {
	a4 := n.V4.Addr().As4()
	a4[3] = byte(host) //nolint:gosec // host is 1..254
	a6 := n.V6.Addr().As16()
	a6[14], a6[15] = byte(host>>8), byte(host) //nolint:gosec // host is 1..254
	return netip.AddrFrom4(a4), netip.AddrFrom16(a6)
}

// ServerAddrs returns the server's addresses inside the VPN.
func (n Network) ServerAddrs() (netip.Addr, netip.Addr) { return n.Addrs(ServerHost) }

// PeerAllowedIPs are the server-side AllowedIPs of a device: its own two
// addresses and nothing else.
func (n Network) PeerAllowedIPs(host int) []netip.Prefix {
	a4, a6 := n.Addrs(host)
	return []netip.Prefix{netip.PrefixFrom(a4, 32), netip.PrefixFrom(a6, 128)}
}

// HostOf returns the host number of an IPv4 address inside the network.
func (n Network) HostOf(a netip.Addr) (int, bool) {
	a = a.Unmap()
	if !n.V4.Contains(a) {
		return 0, false
	}
	return int(a.As4()[3]), true
}
