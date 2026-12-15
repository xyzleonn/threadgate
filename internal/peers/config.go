package peers

import (
	"fmt"
	"net/netip"
	"strings"

	"schleuse/internal/wg"
)

// Modes of a device (D-12).
const (
	ModeFull    = "full"     // everything through the VPN
	ModeVPNOnly = "vpn_only" // only the VPN network itself
)

// Kinds of a device; only used for the icon.
var kinds = map[string]bool{"phone": true, "tablet": true, "laptop": true, "desktop": true, "other": true}

// ClientConfig is everything needed to render a wg-quick config.
type ClientConfig struct {
	PrivateKey      wg.Key
	PresharedKey    wg.Key
	ServerPublicKey wg.Key
	Address4        netip.Addr
	Address6        netip.Addr
	DNS             []string
	MTU             int
	Endpoint        string
	Mode            string
	Network         Network
}

// keepalive keeps NAT mappings on phones alive; 25 s is the usual value.
const keepalive = 25

// Render returns the config in wg-quick format. The result contains the
// private key: never log it, never store it.
func (c ClientConfig) Render() string {
	var b strings.Builder
	b.WriteString("[Interface]\n")
	fmt.Fprintf(&b, "PrivateKey = %s\n", c.PrivateKey)
	fmt.Fprintf(&b, "Address = %s/32, %s/128\n", c.Address4, c.Address6)
	if len(c.DNS) > 0 {
		fmt.Fprintf(&b, "DNS = %s\n", strings.Join(c.DNS, ", "))
	}
	if c.MTU > 0 {
		fmt.Fprintf(&b, "MTU = %d\n", c.MTU)
	}
	b.WriteString("\n[Peer]\n")
	fmt.Fprintf(&b, "PublicKey = %s\n", c.ServerPublicKey)
	fmt.Fprintf(&b, "PresharedKey = %s\n", c.PresharedKey)
	if c.Mode == ModeVPNOnly {
		fmt.Fprintf(&b, "AllowedIPs = %s, %s\n", c.Network.V4, c.Network.V6)
	} else {
		b.WriteString("AllowedIPs = 0.0.0.0/0, ::/0\n")
	}
	fmt.Fprintf(&b, "Endpoint = %s\n", c.Endpoint)
	fmt.Fprintf(&b, "PersistentKeepalive = %d\n", keepalive)
	return b.String()
}
