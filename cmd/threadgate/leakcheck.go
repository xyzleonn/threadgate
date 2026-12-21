package main

import (
	"context"
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"schleuse/internal/vpnclient"
)

type leakChecker interface {
	Check(ctx context.Context, iface string) vpnclient.LeakReport
}

const noLeak = "Kein Leak gefunden"

func (a app) leakCheck(ctx context.Context) error {
	t, err := a.vpn.Tunnel(ctx)
	if err != nil {
		return err
	}
	if t.State != vpnclient.Connected {
		return errors.New("der Leak-Check braucht das VPN, zuerst: threadgate up")
	}
	r := a.leaks.Check(ctx, t.Interface)
	for _, c := range leakRows(r) {
		a.say(fmt.Sprintf("%-16s %s", c.name, map[vpnclient.LeakResult]string{
			vpnclient.ThroughTunnel: "über VPN",
			vpnclient.OutsideTunnel: "am VPN vorbei",
			vpnclient.NoRoute:       "kein Weg nach außen",
			vpnclient.LeakUnknown:   "nicht geprüft",
		}[c.result]))
	}
	a.say(fmt.Sprintf("%-16s %s", "Tracker-Blocker", blockerText(r.Blocker)))
	if !r.Tight() {
		return errNotSecured
	}
	a.say(noLeak)
	return nil
}

type leakRow struct {
	name   string
	result vpnclient.LeakResult
}

func leakRows(r vpnclient.LeakReport) []leakRow {
	return []leakRow{{"DNS", r.DNS}, {"IPv4", r.IPv4}, {"IPv6", r.IPv6}}
}

func blockerText(s vpnclient.BlockerState) string {
	switch s {
	case vpnclient.BlockerOn:
		return "aktiv"
	case vpnclient.BlockerOff:
		return "nicht aktiv"
	}
	return "nicht geprüft"
}

type leakMsg struct {
	tunnel vpnclient.Tunnel
	report vpnclient.LeakReport
}

func (m *dashboard) checkLeaks() tea.Cmd {
	if m.action != "" || !m.loaded || m.pollErr != nil {
		return nil
	}
	if m.tunnel.State != vpnclient.Connected {
		m.record("Leak-Check braucht das VPN", toneWarn)
		return nil
	}
	m.action = "Prüft auf Leaks …"
	t := m.tunnel
	return func() tea.Msg { return leakMsg{t, m.leaks.Check(m.ctx, t.Interface)} }
}

func (m *dashboard) recordLeaks(msg leakMsg) {
	m.action = ""
	if msg.tunnel != m.tunnel {
		m.record("Leak-Check abgebrochen, Tunnel wechselte", toneWarn)
		return
	}
	t := toneMuted
	if msg.report.Blocker != vpnclient.BlockerOn {
		t = toneWarn
	}
	m.record("Tracker-Blocker "+blockerText(msg.report.Blocker), t)
	for _, c := range leakRows(msg.report) {
		switch c.result {
		case vpnclient.OutsideTunnel:
			m.record(c.name+" läuft am VPN vorbei", toneBad)
		case vpnclient.LeakUnknown:
			m.record(c.name+" ließ sich nicht prüfen", toneWarn)
		}
	}
	if msg.report.Tight() {
		m.record(noLeak, toneGood)
	}
}
