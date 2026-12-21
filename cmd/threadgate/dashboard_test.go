package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"schleuse/internal/vpnclient"
)

// bench drives the dashboard without a terminal and with its own clock.
type bench struct {
	*dashboard
	t     *testing.T
	vpn   *fakeVPN
	probe *fakeProbe
	ks    *fakeSwitch
	leaks *fakeLeaks
	clock time.Time
	bytes vpnclient.Counters
}

func newBench(t *testing.T, state vpnclient.TunnelState) *bench {
	b := &bench{t: t, vpn: &fakeVPN{state: state}, probe: &fakeProbe{},
		ks:    &fakeSwitch{state: vpnclient.KillSwitchMissing},
		leaks: &fakeLeaks{},
		clock: time.Date(2026, 12, 21, 22, 0, 0, 0, time.UTC)}
	b.dashboard = newDashboard(t.Context(), b.vpn, b.probe, b.ks, b.leaks)
	b.now = func() time.Time { return b.clock }
	b.counters = func(string) (vpnclient.Counters, error) { return b.bytes, nil }
	b.Update(tea.WindowSizeMsg{Width: 92, Height: 28})
	return b
}

// step lets a second pass: one poll, and the server's answer if one was asked for.
func (b *bench) step() {
	b.clock = b.clock.Add(time.Second)
	if answer := b.pollOnly(); answer != nil {
		b.Update(answer())
	}
}

// pollOnly returns the question to the server without answering it.
func (b *bench) pollOnly() tea.Cmd {
	wasProbing, at := b.probing, b.probedAt
	b.Update(b.poll())
	if !b.probing || (wasProbing && at.Equal(b.probedAt)) {
		return nil
	}
	generation := b.generation
	return func() tea.Msg {
		d, err := b.probe.Probe(b.ctx)
		return replyMsg{generation, d, err}
	}
}

func (b *bench) press(key rune) tea.Cmd {
	_, cmd := b.Update(tea.KeyPressMsg{Code: key, Text: string(key)})
	return cmd
}

func (b *bench) text() string { return ansi.Strip(strings.Join(b.screen(), "\n")) }

func (b *bench) header() string { return strings.SplitN(b.text(), "\n", 2)[0] }

func (b *bench) want(parts ...string) {
	b.t.Helper()
	for _, p := range parts {
		if !strings.Contains(b.text(), p) {
			b.t.Errorf("missing %q in\n%s", p, b.text())
		}
	}
}

func (b *bench) notSecured(why string) {
	b.t.Helper()
	if strings.Contains(b.header(), "Gesichert") {
		b.t.Errorf("%s: shows secured", why)
	}
}

func TestDashboardConnectsAndDisconnects(t *testing.T) {
	b := newBench(t, vpnclient.Disconnected)
	b.want("Lädt …")
	if b.press('c') != nil {
		t.Error("acted before the state was known")
	}
	b.step()
	b.want("● Getrennt", "c Verbinden", "läuft ohne VPN")

	cmd := b.press('c')
	b.want("Verbindet …")
	if b.press('c') != nil {
		t.Error("second key press started another action")
	}
	b.Update(cmd())
	b.step()
	b.bytes = vpnclient.Counters{Down: 2_500_000, Up: 72_500}
	b.step()
	b.want("● Gesichert · 40 ms", "10.66.0.12", "2,5 MB/s", "72,5 KB/s", "seit 1 s", "c Trennen", "VPN bleibt an")

	b.Update(b.press('c')())
	b.step()
	b.want("● Getrennt")
	if got := strings.Count(b.text(), "Getrennt"); got != 3 { // header and two events
		t.Errorf("%d times disconnected\n%s", got, b.text())
	}
	if b.rates != (vpnclient.Rates{}) {
		t.Error("rate without a tunnel")
	}
}

func TestDashboardQuitLeavesTheVPN(t *testing.T) {
	b := newBench(t, vpnclient.Connected)
	b.step()
	if _, ok := b.press('q')().(tea.QuitMsg); !ok || b.vpn.state != vpnclient.Connected {
		t.Error("q must quit and leave the tunnel up")
	}
}

func TestDashboardIsSecuredOnlyWithProof(t *testing.T) {
	b := newBench(t, vpnclient.Connected)
	b.probe.fails = -1
	b.step()
	b.want("Prüft …")
	for range 10 {
		b.step()
	}
	b.want("● Server antwortet nicht")
	b.probe.fails = 0
	b.step()
	b.want("● Gesichert")

	b.probe.fails = -1
	for range 13 {
		b.step()
	}
	b.notSecured("silent server")
	b.probe.fails = 0
	b.step()

	b.probe.bypass = true
	b.step()
	b.notSecured("route past the tunnel")
	b.want("am Tunnel vorbei")
	b.probe.bypass = false
	b.Update(b.poll())
	b.notSecured("old answer after the route came back")
	b.step()

	b.clock = b.clock.Add(time.Hour) // the PC slept
	b.notSecured("after sleep")
	b.step()
	b.Update(replyMsg{b.generation, 0, vpnclient.ErrUnhealthy})
	b.notSecured("unhealthy server")
}

func TestLateAnswerOfAnOldTunnelProvesNothing(t *testing.T) {
	b := newBench(t, vpnclient.Connected)
	late := b.pollOnly()
	if late == nil {
		t.Fatal("server was not asked")
	}
	b.vpn.state = vpnclient.Disconnected
	b.pollOnly()
	b.vpn.state = vpnclient.Connected
	b.pollOnly()
	b.Update(late())
	b.notSecured("answer from before the reconnect")
}

func TestLateAnswerAfterTheRouteChangedProvesNothing(t *testing.T) {
	b := newBench(t, vpnclient.Connected)
	late := b.pollOnly()
	b.probe.bypass = true
	b.pollOnly()
	b.probe.bypass = false
	b.pollOnly()
	b.Update(late())
	b.notSecured("answer that may have bypassed the tunnel")
}

func TestDashboardShowsErrors(t *testing.T) {
	b := newBench(t, vpnclient.Connected)
	b.step()
	b.Update(pollMsg{err: errors.New("NetworkManager ist nicht erreichbar")})
	b.notSecured("no NetworkManager")
	b.want("● NetworkManager ist nicht erreichbar")
	if b.press('c') != nil {
		t.Error("acted without knowing the state")
	}
	b.step()
	b.want("● Gesichert")
	b.Update(actionMsg{errors.New("ging nicht")})
	b.want("ging nicht")

	b = newBench(t, vpnclient.Missing)
	b.step()
	b.want("Kein VPN-Profil", "threadgate import")
	if b.press('c') != nil {
		t.Error("tried to connect without a profile")
	}
}

func TestEveryScreenFitsTheTerminal(t *testing.T) {
	for _, state := range []vpnclient.TunnelState{vpnclient.Missing, vpnclient.Disconnected, vpnclient.Connected} {
		b := newBench(t, state)
		for i := range 5 {
			b.bytes.Down += uint64(i) * 1_000_000
			b.step()
		}
		b.record(strings.Repeat("sehr lang ", 40), toneBad)
		for _, s := range [][2]int{{1, 1}, {10, 5}, {40, 16}, {60, 60}, {79, 17}, {80, 16}, {200, 8}, {250, 70}} {
			b.Update(tea.WindowSizeMsg{Width: s[0], Height: s[1]})
			rows := b.screen()
			if len(rows) > s[1] || (s[0] >= minWidth && s[1] >= minHeight && len(rows) != s[1]) {
				t.Errorf("%v: %d rows", s, len(rows))
			}
			for i, r := range rows {
				if w := ansi.StringWidth(r); w != s[0] {
					t.Errorf("%v: row %d is %d wide: %q", s, i, w, ansi.Strip(r))
				}
			}
		}
	}
}

func TestGraphRow(t *testing.T) {
	values := []float64{0, 1, 50, 100}
	if got := graphRow(values, 100, 6, 0, 2); got != "   ▁██" {
		t.Errorf("lower row %q", got)
	}
	if got := graphRow(values, 100, 6, 1, 2); got != "     █" {
		t.Errorf("upper row %q", got)
	}
}

func TestFormats(t *testing.T) {
	for want, got := range map[string]string{
		"0 B": size(0), "999 B": size(999), "1,0 KB": size(999.6), "72,5 KB": size(72_500), "136 KB": size(136_000),
		"100 KB": size(99_960), "5,0 GB": size(5e9),
		"gerade eben": ago(-time.Hour), "vor 59 s": ago(59 * time.Second), "2 min": duration(125 * time.Second), "1 h 2 min": duration(3725 * time.Second),
	} {
		if got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// Prints one screen with invented values, to look at the design:
// SHOW=1 go test -run TestShowDemo -v ./cmd/threadgate
func TestShowDemo(t *testing.T) {
	if os.Getenv("SHOW") == "" {
		t.Skip("only for looking at it")
	}
	b := newBench(t, vpnclient.Disconnected)
	b.step()
	b.vpn.state = vpnclient.Connected
	for i := range 125 {
		x := float64(i)
		b.bytes.Down += uint64(400_000 * (1 + math.Sin(x/4)) * (1 + math.Sin(x/11)/3))
		b.bytes.Up += uint64(33_000 * (1 + math.Sin(x/7)))
		b.step()
	}
	fmt.Println(strings.Join(b.screen(), "\n"))
}
