package wg

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"net/netip"

	"golang.zx2c4.com/wireguard/wgctrl"
	"golang.zx2c4.com/wireguard/wgctrl/wgtypes"
)

// Kernel talks to a real WireGuard interface through wgctrl (netlink on
// Linux). It needs CAP_NET_ADMIN.
//
// Not covered by unit tests: it is exercised by the network-namespace
// integration tests, which need root (see docs/decisions.md).
type Kernel struct {
	name   string
	client *wgctrl.Client
}

// NewKernel opens a wgctrl client for the named interface.
func NewKernel(name string) (*Kernel, error) {
	c, err := wgctrl.New()
	if err != nil {
		return nil, err
	}
	return &Kernel{name: name, client: c}, nil
}

// Device implements Interface.
func (k *Kernel) Device(ctx context.Context) (Device, error) {
	if err := ctx.Err(); err != nil {
		return Device{}, err
	}
	d, err := k.client.Device(k.name)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Device{}, ErrDeviceNotFound
		}
		return Device{}, err
	}
	out := Device{
		Name:       d.Name,
		PublicKey:  d.PublicKey,
		ListenPort: d.ListenPort,
		Peers:      make([]Peer, 0, len(d.Peers)),
	}
	for _, p := range d.Peers {
		out.Peers = append(out.Peers, Peer{
			PublicKey:         p.PublicKey,
			HasPresharedKey:   p.PresharedKey != wgtypes.Key{},
			AllowedIPs:        toPrefixes(p.AllowedIPs),
			Endpoint:          toAddrPort(p.Endpoint),
			LastHandshake:     p.LastHandshakeTime,
			ReceiveBytes:      p.ReceiveBytes,
			TransmitBytes:     p.TransmitBytes,
			KeepaliveInterval: p.PersistentKeepaliveInterval,
		})
	}
	return out, nil
}

// UpsertPeer implements Interface. It never touches other peers.
func (k *Kernel) UpsertPeer(ctx context.Context, pc PeerConfig) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	psk := pc.PresharedKey
	return k.configure(wgtypes.PeerConfig{
		PublicKey:         pc.PublicKey,
		PresharedKey:      &psk,
		ReplaceAllowedIPs: true,
		AllowedIPs:        toIPNets(pc.AllowedIPs),
	})
}

// RemovePeer implements Interface.
func (k *Kernel) RemovePeer(ctx context.Context, publicKey Key) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return k.configure(wgtypes.PeerConfig{PublicKey: publicKey, Remove: true})
}

// Close implements Interface.
func (k *Kernel) Close() error { return k.client.Close() }

func (k *Kernel) configure(p wgtypes.PeerConfig) error {
	// ReplacePeers stays false: peers that Schleuse does not manage
	// (the emergency device from wg0.conf) must survive every call.
	err := k.client.ConfigureDevice(k.name, wgtypes.Config{Peers: []wgtypes.PeerConfig{p}})
	if errors.Is(err, fs.ErrNotExist) {
		return ErrDeviceNotFound
	}
	return err
}

func toPrefixes(nets []net.IPNet) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(nets))
	for _, n := range nets {
		addr, ok := netip.AddrFromSlice(n.IP)
		if !ok {
			continue
		}
		ones, _ := n.Mask.Size()
		out = append(out, netip.PrefixFrom(addr.Unmap(), ones))
	}
	return out
}

func toIPNets(prefixes []netip.Prefix) []net.IPNet {
	out := make([]net.IPNet, 0, len(prefixes))
	for _, p := range prefixes {
		p = p.Masked()
		out = append(out, net.IPNet{
			IP:   p.Addr().AsSlice(),
			Mask: net.CIDRMask(p.Bits(), p.Addr().BitLen()),
		})
	}
	return out
}

func toAddrPort(a *net.UDPAddr) netip.AddrPort {
	if a == nil {
		return netip.AddrPort{}
	}
	return a.AddrPort()
}

var _ Interface = (*Kernel)(nil)
