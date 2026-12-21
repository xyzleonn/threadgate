package vpnclient

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"time"
)

// PanelAddr is the server inside the tunnel.
const PanelAddr = "10.66.0.1:8787"

// ErrUnhealthy means that the server answered, but is not in order.
var ErrUnhealthy = errors.New("server meldet ein Problem")

const probeTimeout = 3 * time.Second

// Prober checks whether the server answers through the tunnel.
type Prober struct {
	Addr string // PanelAddr, except in tests
	// InterfaceAddrs returns the addresses of a network interface.
	InterfaceAddrs func(name string) ([]netip.Addr, error)
}

// NewProber returns a Prober for the real server.
func NewProber() *Prober {
	return &Prober{Addr: PanelAddr, InterfaceAddrs: interfaceAddrs}
}

// LocalAddr returns the address of this computer in the tunnel, or false if
// traffic to the server would not use the given interface. It asks the kernel
// which source address it would pick; connecting a UDP socket sends nothing.
func (p *Prober) LocalAddr(ctx context.Context, iface string) (netip.Addr, bool) {
	addrs, err := p.InterfaceAddrs(iface)
	if err != nil {
		return netip.Addr{}, false
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "udp", p.Addr)
	if err != nil {
		return netip.Addr{}, false
	}
	defer func() { _ = conn.Close() }()
	local, err := netip.ParseAddrPort(conn.LocalAddr().String())
	if err != nil {
		return netip.Addr{}, false
	}
	for _, a := range addrs {
		if a == local.Addr().Unmap() {
			return a, true
		}
	}
	return netip.Addr{}, false
}

// Probe asks the server for its health and returns the round trip time. It
// needs no login and sends nothing about this computer.
func (p *Prober) Probe(ctx context.Context) (time.Duration, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+p.Addr+"/api/health", nil)
	if err != nil {
		return 0, err
	}
	client := &http.Client{
		// Own transport: the default one honours HTTP_PROXY, and a proxy's
		// answer says nothing about the tunnel.
		Transport:     &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return 0, errors.New("server antwortet nicht")
	}
	defer func() { _ = resp.Body.Close() }()
	var h struct {
		Status    string `json:"status"`
		WireGuard string `json:"wireguard"`
	}
	if resp.StatusCode != http.StatusOK ||
		json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&h) != nil ||
		h.Status != "ok" || h.WireGuard != "up" {
		return 0, ErrUnhealthy
	}
	return time.Since(start), nil
}

func interfaceAddrs(name string) ([]netip.Addr, error) {
	iface, err := net.InterfaceByName(name)
	if err != nil {
		return nil, err
	}
	list, err := iface.Addrs()
	if err != nil {
		return nil, err
	}
	var out []netip.Addr
	for _, a := range list {
		if p, err := netip.ParsePrefix(a.String()); err == nil {
			out = append(out, p.Addr())
		}
	}
	return out, nil
}
