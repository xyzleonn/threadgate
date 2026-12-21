package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"schleuse/internal/vpnclient"
)

func TestKillSwitchNeedsASecuredConnection(t *testing.T) {
	for name, c := range map[string]struct {
		state vpnclient.TunnelState
		probe fakeProbe
	}{
		"disconnected": {vpnclient.Disconnected, fakeProbe{}},
		"silent":       {vpnclient.Connected, fakeProbe{fails: -1}},
		"bypass":       {vpnclient.Connected, fakeProbe{bypass: true}},
	} {
		ks := &fakeSwitch{state: vpnclient.KillSwitchOff}
		if _, err := execWith(t, &fakeVPN{state: c.state}, &c.probe, ks, "killswitch", "on"); err == nil || len(ks.sets) != 0 {
			t.Errorf("%s: %v, %v", name, err, ks.sets)
		}
	}
	ks := &fakeSwitch{state: vpnclient.KillSwitchOff}
	out, err := execWith(t, &fakeVPN{state: vpnclient.Connected}, &fakeProbe{}, ks, "killswitch", "on")
	if err != nil || ks.state != vpnclient.KillSwitchOn || !strings.Contains(out, "Kill Switch: an") {
		t.Errorf("%q, %v", out, err)
	}
}

func TestKillSwitchIsTakenBackIfItCutsTheTunnel(t *testing.T) {
	probe := &fakeProbe{}
	ks := &fakeSwitch{state: vpnclient.KillSwitchOff, cuts: probe}
	_, err := execWith(t, &fakeVPN{state: vpnclient.Connected}, probe, ks, "killswitch", "on")
	if err == nil || !slices.Equal(ks.sets, []bool{true, false}) {
		t.Errorf("%v, %v", err, ks.sets)
	}
}

func TestKillSwitchIsTakenBackAfterAnInterrupt(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	probe := &fakeProbe{}
	ks := &fakeSwitch{state: vpnclient.KillSwitchOff, cuts: probe}
	ks.during = cancel // Ctrl+C at the worst moment
	err := enableKillSwitch(ctx, &fakeVPN{state: vpnclient.Connected}, probe, ks, 0)
	if err == nil || ks.state != vpnclient.KillSwitchOff {
		t.Errorf("%v, state %d", err, ks.state)
	}
}

func TestDisconnectingSwitchesItOff(t *testing.T) {
	for _, command := range []string{"down", "toggle"} {
		vpn := &fakeVPN{state: vpnclient.Connected}
		ks := &fakeSwitch{state: vpnclient.KillSwitchOn}
		ks.during = func() {
			if vpn.state != vpnclient.Disconnected {
				t.Errorf("%s: off while the tunnel was still up", command)
			}
		}
		if _, err := execWith(t, vpn, &fakeProbe{}, ks, command); err != nil || ks.state != vpnclient.KillSwitchOff {
			t.Errorf("%s: %v, state %d", command, err, ks.state)
		}
	}
	// The tunnel dropped earlier; down must still free the traffic.
	ks := &fakeSwitch{state: vpnclient.KillSwitchOn}
	if _, err := execWith(t, &fakeVPN{state: vpnclient.Disconnected}, &fakeProbe{}, ks, "down"); err != nil || ks.state != vpnclient.KillSwitchOff {
		t.Errorf("after a drop: %v, state %d", err, ks.state)
	}
	ks = &fakeSwitch{state: vpnclient.KillSwitchOn, err: errors.New("denied")}
	if out, err := execWith(t, &fakeVPN{state: vpnclient.Connected}, &fakeProbe{}, ks, "down"); err == nil || !strings.Contains(err.Error(), "gesperrt") {
		t.Errorf("failure hidden: %q, %v", out, err)
	}
}

func TestReconnectingKeepsItOn(t *testing.T) {
	ks := &fakeSwitch{state: vpnclient.KillSwitchOn}
	if _, err := execWith(t, &fakeVPN{state: vpnclient.Disconnected}, &fakeProbe{}, ks, "up"); err != nil || len(ks.sets) != 0 {
		t.Errorf("%v, %v", err, ks.sets)
	}
}

func TestKillSwitchCommandOutput(t *testing.T) {
	for state, want := range map[vpnclient.KillSwitchState]string{
		vpnclient.KillSwitchOn: "Kill Switch: an", vpnclient.KillSwitchOff: "Kill Switch: aus",
		vpnclient.KillSwitchMissing: "nicht installiert",
	} {
		if out, err := execWith(t, &fakeVPN{}, &fakeProbe{}, &fakeSwitch{state: state}, "killswitch", "status"); err != nil || !strings.Contains(out, want) {
			t.Errorf("%q, %v", out, err)
		}
	}
	if _, err := execWith(t, &fakeVPN{}, &fakeProbe{}, &fakeSwitch{}, "killswitch", "status"); err == nil {
		t.Error("unknown state shown as fine")
	}
	for _, args := range [][]string{{"killswitch"}, {"killswitch", "maybe"}, {"killswitch", "on", "now"}} {
		if _, err := exec(t, &fakeVPN{}, &fakeProbe{}, args...); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
	out, _ := execWith(t, &fakeVPN{state: vpnclient.Disconnected}, &fakeProbe{}, &fakeSwitch{state: vpnclient.KillSwitchOn}, "status")
	if !strings.Contains(out, "Internet blockiert") {
		t.Errorf("status hides the block: %q", out)
	}
}

func TestDashboardKillSwitch(t *testing.T) {
	b := newBench(t, vpnclient.Connected)
	b.step()
	if b.press('k') != nil {
		t.Error("switched something that is not installed")
	}
	b.want("nicht installiert")

	b.ks.state = vpnclient.KillSwitchOff
	b.step()
	b.want("k Kill Switch an")
	b.Update(b.press('k')())
	b.step()
	b.want("k Kill Switch aus", "│ Kill Switch an")

	b.vpn.state = vpnclient.Disconnected // the tunnel drops
	b.step()
	b.want("Getrennt · Internet blockiert", "Kill Switch hält")
	if strings.Contains(b.text(), "läuft ohne VPN") {
		t.Error("claims that traffic runs")
	}
	b.Update(b.press('k')())
	b.step()
	b.want("läuft ohne VPN")
	if b.press('k') != nil {
		t.Error("switched on without the VPN")
	}
	b.want("erst bei")
}

func TestDashboardDisconnectSwitchesItOff(t *testing.T) {
	b := newBench(t, vpnclient.Connected)
	b.ks.state = vpnclient.KillSwitchOn
	b.step()
	b.Update(b.press('c')())
	if b.ks.state != vpnclient.KillSwitchOff || b.vpn.state != vpnclient.Disconnected {
		t.Error("kill switch or tunnel still on")
	}
}
