package vpnclient

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"github.com/godbus/dbus/v5"
)

type fakeResolved struct {
	bus
	servers any
	err     error
}

func (f fakeResolved) property(_ context.Context, path dbus.ObjectPath, iface, name string) (any, error) {
	if path != resolvedPath || iface != resolvedIf || name != "DNS" {
		return nil, errors.New("unexpected property")
	}
	return f.servers, f.err
}

// server is one entry as godbus decodes the type (iiay).
func server(link int32, addr string) []any {
	return []any{link, int32(2), netip.MustParseAddr(addr).AsSlice()}
}

func TestDNSLeak(t *testing.T) {
	const tunnel = 8
	stub := "# comment\nnameserver 127.0.0.53\noptions edns0\n"
	for name, c := range map[string]struct {
		resolvConf string
		servers    any
		err        error
		want       LeakResult
	}{
		"tunnel only":         {stub, [][]any{server(tunnel, "10.66.0.1")}, nil, ThroughTunnel},
		"both families":       {stub, [][]any{server(tunnel, "10.66.0.1"), server(tunnel, "fdd2:8840:f04b::1")}, nil, ThroughTunnel},
		"router too":          {stub, [][]any{server(tunnel, "10.66.0.1"), server(2, "192.168.178.1")}, nil, OutsideTunnel},
		"global server":       {stub, [][]any{server(0, "9.9.9.9"), server(tunnel, "10.66.0.1")}, nil, OutsideTunnel},
		"same address in LAN": {stub, [][]any{server(2, "10.66.0.1")}, nil, OutsideTunnel},
		// systemd-resolved then asks its built-in public servers.
		"no server":           {stub, [][]any{}, nil, OutsideTunnel},
		"router in file":      {"nameserver 127.0.0.53\nnameserver 192.168.178.1\n", [][]any{server(tunnel, "10.66.0.1")}, nil, OutsideTunnel},
		"server in file":      {"nameserver 10.66.0.1\n", nil, errors.New("not running"), ThroughTunnel},
		"scoped address":      {"nameserver fe80::1%enp6s0\n", nil, nil, OutsideTunnel},
		"empty file":          {"", [][]any{server(tunnel, "10.66.0.1")}, nil, LeakUnknown},
		"resolved is silent":  {stub, nil, errors.New("gone"), LeakUnknown},
		"resolved is strange": {stub, "what", nil, LeakUnknown},
	} {
		file := filepath.Join(t.TempDir(), "resolv.conf")
		if err := os.WriteFile(file, []byte(c.resolvConf), 0o600); err != nil {
			t.Fatal(err)
		}
		l := &LeakChecker{bus: fakeResolved{servers: c.servers, err: c.err}, resolvConf: file}
		if got := l.dns(t.Context(), tunnel); got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}
	l := &LeakChecker{bus: fakeResolved{}, resolvConf: "/does/not/exist"}
	if got := l.dns(t.Context(), tunnel); got != LeakUnknown {
		t.Errorf("missing file: %d", got)
	}
}

func TestRouteLeak(t *testing.T) {
	loopback := []netip.Addr{netip.MustParseAddr("127.0.0.1")}
	if got := routeLeak(t.Context(), loopback, "127.0.0.1:9"); got != ThroughTunnel {
		t.Errorf("through: %d", got)
	}
	if got := routeLeak(t.Context(), []netip.Addr{netip.MustParseAddr("10.66.0.12")}, "127.0.0.1:9"); got != OutsideTunnel {
		t.Errorf("outside: %d", got)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got := routeLeak(ctx, loopback, "127.0.0.1:9"); got != LeakUnknown {
		t.Errorf("cancelled: %d", got)
	}
}

// dnsServer answers every question with the given code and, if set, address.
func dnsServer(t *testing.T, code byte, addr string) string {
	t.Helper()
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	go func() {
		buf := make([]byte, 1500)
		for {
			n, from, err := conn.ReadFrom(buf)
			if err != nil {
				return
			}
			end := 12
			for end < n && buf[end] != 0 {
				end += int(buf[end]) + 1
			}
			question := buf[12 : end+5]
			answers := byte(0)
			if addr != "" {
				answers = 1
			}
			reply := []byte{buf[0], buf[1], 0x81, 0x80 | code, 0, 1, 0, answers, 0, 0, 0, 0}
			reply = append(reply, question...)
			if addr != "" {
				reply = append(reply, 0xc0, 12, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4)
				reply = append(reply, netip.MustParseAddr(addr).AsSlice()...)
			}
			_, _ = conn.WriteTo(reply, from)
		}
	}()
	return conn.LocalAddr().String()
}

func TestBlocker(t *testing.T) {
	const nxdomain = 3
	for name, c := range map[string]struct {
		server string
		want   BlockerState
	}{
		"on":           {dnsServer(t, 0, "10.66.0.1"), BlockerOn},
		"off":          {dnsServer(t, nxdomain, ""), BlockerOff},
		"other answer": {dnsServer(t, 0, "192.0.2.1"), BlockerOff},
		"silent":       {"127.0.0.1:1", BlockerUnknown},
	} {
		if got := (&LeakChecker{server: c.server}).blocker(t.Context()); got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}
}

func TestLeakReport(t *testing.T) {
	for _, c := range []struct {
		r            LeakReport
		leak, proven bool
	}{
		{LeakReport{DNS: ThroughTunnel, IPv4: ThroughTunnel, IPv6: ThroughTunnel}, false, true},
		{LeakReport{DNS: ThroughTunnel, IPv4: ThroughTunnel, IPv6: NoRoute}, false, true},
		{LeakReport{DNS: ThroughTunnel, IPv4: ThroughTunnel, IPv6: OutsideTunnel}, true, false},
		{LeakReport{DNS: OutsideTunnel}, true, false},
		{LeakReport{DNS: ThroughTunnel, IPv4: ThroughTunnel}, false, false},
		{LeakReport{}, false, false},
	} {
		if c.r.Leak() != c.leak || c.r.Tight() != c.proven {
			t.Errorf("%+v: leak %v, tight %v", c.r, c.r.Leak(), c.r.Tight())
		}
	}
}
