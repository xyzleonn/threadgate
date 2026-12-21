package main

import (
	"bytes"
	"context"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"schleuse/internal/vpnclient"
	"schleuse/internal/wg"
)

type fakeVPN struct {
	state    vpnclient.TunnelState
	imported *vpnclient.Config
	replaced bool
	id       string
}

func (f *fakeVPN) Import(_ context.Context, c vpnclient.Config, _ string, replace bool) error {
	f.imported, f.replaced, f.state = &c, replace, vpnclient.Disconnected
	return nil
}
func (f *fakeVPN) Tunnel(context.Context) (vpnclient.Tunnel, error) {
	return vpnclient.Tunnel{State: f.state, Interface: "threadgate", ID: f.id}, nil
}
func (f *fakeVPN) Connect(context.Context) error {
	if f.state == vpnclient.Missing {
		return vpnclient.ErrMissing
	}
	f.state = vpnclient.Connected
	return nil
}
func (f *fakeVPN) Disconnect(context.Context) error {
	f.state = vpnclient.Disconnected
	return nil
}

type fakeProbe struct {
	bypass bool
	fails  int // probes that fail before the first answer; -1: all
	probes int
}

func (p *fakeProbe) LocalAddr(context.Context, string) (netip.Addr, bool) {
	return netip.MustParseAddr("10.66.0.12"), !p.bypass
}
func (p *fakeProbe) Probe(context.Context) (time.Duration, error) {
	p.probes++
	if p.fails < 0 || p.probes <= p.fails {
		return 0, errors.New("no answer")
	}
	return 40 * time.Millisecond, nil
}

type fakeSwitch struct {
	state  vpnclient.KillSwitchState // zero value: unknown
	err    error
	cuts   *fakeProbe // switching on blocks the server too, as with a wrong address
	sets   []bool
	during func() // runs while it switches
}

func (k *fakeSwitch) State(context.Context) (vpnclient.KillSwitchState, error) {
	if k.state == vpnclient.KillSwitchUnknown {
		return k.state, errors.New("unklar")
	}
	return k.state, nil
}
func (k *fakeSwitch) Set(ctx context.Context, on bool) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if k.err != nil {
		return k.err
	}
	if k.during != nil {
		k.during()
	}
	k.sets = append(k.sets, on)
	k.state = vpnclient.KillSwitchOff
	if on {
		k.state = vpnclient.KillSwitchOn
		if k.cuts != nil {
			k.cuts.fails = -1
		}
	}
	return nil
}

func exec(t *testing.T, vpn *fakeVPN, probe *fakeProbe, args ...string) (string, error) {
	t.Helper()
	return execWith(t, vpn, probe, &fakeSwitch{state: vpnclient.KillSwitchMissing}, args...)
}

func execWith(t *testing.T, vpn *fakeVPN, probe *fakeProbe, ks *fakeSwitch, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	a := app{vpn: vpn, probe: probe, killSwitch: ks, user: "leon", out: &out, firstReply: 30 * time.Millisecond, retry: time.Millisecond}
	err := a.command(t.Context(), args[0], args[1:])
	return out.String(), err
}

func TestUpNeedsAnAnswerThroughTheTunnel(t *testing.T) {
	vpn := &fakeVPN{state: vpnclient.Disconnected}
	out, err := exec(t, vpn, &fakeProbe{fails: 2}, "up")
	if err != nil || out != "Gesichert · 40 ms · 10.66.0.12\n" {
		t.Errorf("%q, %v", out, err)
	}
	for name, p := range map[string]*fakeProbe{"silent": {fails: -1}, "bypass": {bypass: true}} {
		vpn := &fakeVPN{state: vpnclient.Disconnected}
		out, err := exec(t, vpn, p, "up")
		if err == nil || strings.Contains(out, "Gesichert") {
			t.Errorf("%s: %q, %v", name, out, err)
		}
		// Taking it down would send the traffic past the VPN.
		if vpn.state != vpnclient.Connected {
			t.Errorf("%s: tunnel was taken down", name)
		}
		if p.bypass && p.probes > 0 {
			t.Error("asked the server past the tunnel")
		}
	}
	if _, err := exec(t, &fakeVPN{}, &fakeProbe{}, "up"); !errors.Is(err, vpnclient.ErrMissing) {
		t.Errorf("missing: %v", err)
	}
}

func TestStatusSucceedsOnlyWhenSecured(t *testing.T) {
	for _, c := range []struct {
		state   vpnclient.TunnelState
		probe   fakeProbe
		want    string
		secured bool
	}{
		{vpnclient.Connected, fakeProbe{}, "Gesichert", true},
		{vpnclient.Connected, fakeProbe{fails: -1}, "antwortet nicht", false},
		{vpnclient.Connected, fakeProbe{bypass: true}, "antwortet nicht", false},
		{vpnclient.Connecting, fakeProbe{}, "Verbindet", false},
		{vpnclient.Disconnecting, fakeProbe{}, "Trennt", false},
		{vpnclient.Disconnected, fakeProbe{}, "Getrennt", false},
		{vpnclient.Missing, fakeProbe{}, "Kein VPN-Profil", false},
	} {
		out, err := exec(t, &fakeVPN{state: c.state}, &c.probe, "status")
		if !strings.Contains(out, c.want) || (err == nil) != c.secured || (err != nil && !errors.Is(err, errNotSecured)) {
			t.Errorf("state %d: %q, %v", c.state, out, err)
		}
	}
}

func TestToggle(t *testing.T) {
	vpn := &fakeVPN{state: vpnclient.Disconnected}
	for _, want := range []vpnclient.TunnelState{vpnclient.Connected, vpnclient.Disconnected} {
		if _, err := exec(t, vpn, &fakeProbe{}, "toggle"); err != nil || vpn.state != want {
			t.Errorf("state %d, want %d, %v", vpn.state, want, err)
		}
	}
	vpn.state = vpnclient.Connecting
	if _, err := exec(t, vpn, &fakeProbe{}, "toggle"); err != nil || vpn.state != vpnclient.Disconnected {
		t.Errorf("while connecting: state %d, %v", vpn.state, err)
	}
}

func TestImport(t *testing.T) {
	priv, err := wg.GeneratePrivateKey()
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "schleuse.conf")
	text := "[Interface]\nPrivateKey = " + priv.String() + "\nAddress = 10.66.0.12/32\n[Peer]\nPublicKey = " +
		priv.PublicKey().String() + "\nAllowedIPs = 0.0.0.0/0\nEndpoint = 203.0.113.10:51820\n"
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	vpn := &fakeVPN{}
	out, err := exec(t, vpn, &fakeProbe{}, "import", "-replace", file)
	if err != nil || vpn.imported == nil || vpn.imported.PrivateKey != priv || !vpn.replaced {
		t.Fatalf("import failed: %v", err)
	}
	if strings.Contains(out, priv.String()) {
		t.Error("output shows the key")
	}
	if !strings.Contains(out, "keinen DNS-Server") {
		t.Error("no warning about the missing DNS server")
	}
	if _, err := exec(t, vpn, &fakeProbe{}, "import", file+".missing"); err == nil {
		t.Error("missing file accepted")
	}
}

func TestRejectsUnknownInput(t *testing.T) {
	for _, args := range [][]string{{"connect"}, {"up", "now"}, {"import"}} {
		if _, err := exec(t, &fakeVPN{}, &fakeProbe{}, args...); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
}
