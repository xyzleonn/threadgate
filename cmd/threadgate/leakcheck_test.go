package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"schleuse/internal/vpnclient"
)

type fakeLeaks struct {
	report vpnclient.LeakReport
	asked  int
}

func (f *fakeLeaks) Check(_ context.Context, iface string) vpnclient.LeakReport {
	f.asked++
	if iface != "threadgate" {
		return vpnclient.LeakReport{}
	}
	return f.report
}

var tight = vpnclient.LeakReport{DNS: vpnclient.ThroughTunnel, IPv4: vpnclient.ThroughTunnel,
	IPv6: vpnclient.ThroughTunnel, Blocker: vpnclient.BlockerOn}

func leakcheck(t *testing.T, state vpnclient.TunnelState, r vpnclient.LeakReport) (string, error) {
	t.Helper()
	var out bytes.Buffer
	a := app{vpn: &fakeVPN{state: state}, leaks: &fakeLeaks{report: r}, out: &out}
	err := a.command(t.Context(), "leakcheck", nil)
	return out.String(), err
}

func TestLeakCheckCommand(t *testing.T) {
	out, err := leakcheck(t, vpnclient.Connected, tight)
	if err != nil || strings.Count(out, "über VPN") != 3 || !strings.Contains(out, "aktiv") || !strings.Contains(out, "Kein Leak gefunden") {
		t.Errorf("tight: %q, %v", out, err)
	}
	r := tight
	r.DNS = vpnclient.OutsideTunnel
	if out, err = leakcheck(t, vpnclient.Connected, r); !errors.Is(err, errNotSecured) || !strings.Contains(out, "am VPN vorbei") || strings.Contains(out, "Kein Leak") {
		t.Errorf("leak: %q, %v", out, err)
	}
	r.DNS = vpnclient.LeakUnknown
	if out, err = leakcheck(t, vpnclient.Connected, r); !errors.Is(err, errNotSecured) || strings.Contains(out, "Kein Leak") {
		t.Errorf("unknown: %q, %v", out, err)
	}
	r = tight
	r.Blocker = vpnclient.BlockerOff // no leak, so no failure either
	if out, err = leakcheck(t, vpnclient.Connected, r); err != nil || !strings.Contains(out, "nicht aktiv") {
		t.Errorf("blocker: %q, %v", out, err)
	}
	if _, err = leakcheck(t, vpnclient.Disconnected, tight); err == nil || errors.Is(err, errNotSecured) {
		t.Errorf("disconnected: %v", err)
	}
}

func TestDashboardLeakCheck(t *testing.T) {
	b := newBench(t, vpnclient.Connected)
	b.step()
	b.want("l Leak-Check")
	b.leaks.report = tight
	cmd := b.press('l')
	b.want("Prüft auf Leaks")
	b.Update(cmd())
	b.want("Kein Leak gefunden", "Tracker-Blocker aktiv", "● Gesichert")

	b.leaks.report.IPv6 = vpnclient.OutsideTunnel
	b.leaks.report.DNS = vpnclient.LeakUnknown
	b.Update(b.press('l')())
	b.want("IPv6 läuft am VPN vorbei", "DNS ließ sich nicht prüfen")

	// The tunnel changed while the check ran: its result proves nothing.
	b.leaks.report = tight
	b.events = nil
	cmd = b.press('l')
	b.vpn.state = vpnclient.Disconnected
	b.step()
	b.Update(cmd())
	if strings.Contains(b.text(), "Kein Leak") {
		t.Error("result of an old tunnel shown")
	}
	if b.press('l') != nil {
		t.Error("checked without a tunnel")
	}
}

func TestNarrowDashboardShowsNews(t *testing.T) {
	b := newBench(t, vpnclient.Connected)
	b.Update(tea.WindowSizeMsg{Width: 60, Height: 30})
	b.step()
	b.leaks.report = tight
	b.Update(b.press('l')())
	b.want("Kein Leak gefunden")
	for range 12 {
		b.step()
	}
	b.want("c Trennen")
}
