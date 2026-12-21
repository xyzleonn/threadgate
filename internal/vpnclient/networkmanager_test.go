package vpnclient

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"

	"schleuse/internal/peers"
)

type nmSettings = map[string]map[string]dbus.Variant

// fakeNM behaves like NetworkManager as far as we use it: activation and
// deactivation take a few reads until they are through.
type fakeNM struct {
	profile  nmSettings
	state    uint32 // 0: not active
	steps    int    // reads until the current transition ends
	fails    bool   // activation ends without a connection
	vanished bool   // an unrelated connection disappears while we read
	reject   error
	calls    []string
	sent     chan *dbus.Signal
}

const (
	fakeProfile = settingsPath + "/7"
	fakeActive  = nmPath + "/ActiveConnection/7"
	fakeOther   = nmPath + "/ActiveConnection/1"
)

func (f *fakeNM) close() error { return nil }

func (f *fakeNM) signals(_ context.Context, iface, member string) (<-chan *dbus.Signal, error) {
	if f.reject != nil {
		return nil, f.reject
	}
	if iface != activeIf || member != "StateChanged" {
		return nil, errors.New("unexpected signal " + iface + "." + member)
	}
	return f.sent, nil
}

func (f *fakeNM) call(ctx context.Context, path dbus.ObjectPath, method string, args ...any) ([]any, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	short := method[strings.LastIndex(method, ".")+1:]
	if short != "GetConnectionByUuid" {
		f.calls = append(f.calls, short)
	}
	if f.reject != nil && short != "GetConnectionByUuid" {
		return nil, f.reject
	}
	switch short {
	case "GetConnectionByUuid":
		if f.profile == nil || args[0] != ProfileUUID {
			return nil, dbus.Error{Name: settingsIf + ".InvalidConnection"}
		}
		return []any{fakeProfile}, nil
	case "AddConnection", "Update":
		f.profile = args[0].(nmSettings)
		return []any{fakeProfile}, nil
	case "ActivateConnection":
		if args[0] != fakeProfile {
			return nil, errors.New("wrong profile")
		}
		f.state, f.steps = nmActivating, 2
		return []any{fakeActive}, nil
	case "DeactivateConnection":
		if args[0] != fakeActive {
			return nil, errors.New("wrong connection")
		}
		f.state, f.steps = nmDeactivating, 2
		return nil, nil
	}
	return nil, errors.New("unexpected call " + method)
}

func (f *fakeNM) property(ctx context.Context, path dbus.ObjectPath, _, name string) (any, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	switch {
	case name == "ActiveConnections":
		if f.steps > 0 {
			f.steps--
		} else if f.state == nmActivating && !f.fails {
			f.state = nmActivated
		} else if f.state == nmActivating || f.state == nmDeactivating {
			f.state = 0
		}
		list := []dbus.ObjectPath{fakeOther}
		if f.state != 0 {
			list = append(list, fakeActive)
		}
		return list, nil
	case path == fakeOther && f.vanished:
		return nil, dbus.Error{Name: "org.freedesktop.DBus.Error.UnknownMethod"}
	case path == fakeOther && name == "Uuid":
		return "00000000-0000-0000-0000-000000000001", nil
	case path == fakeActive && name == "Uuid":
		return ProfileUUID, nil
	case path == fakeActive && name == "State":
		return f.state, nil
	}
	return nil, errors.New("unexpected property " + name)
}

func imported(t *testing.T) (*fakeNM, *NetworkManager) {
	t.Helper()
	f := &fakeNM{}
	m := &NetworkManager{bus: f}
	if err := m.Import(t.Context(), parsed(t), "leon", false); err != nil {
		t.Fatal(err)
	}
	f.calls = nil
	return f, m
}

func parsed(t *testing.T) Config {
	t.Helper()
	_, text := panelConfig(t, peers.ModeFull)
	c, err := ParseConfig(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestConnectAndDisconnect(t *testing.T) {
	f, m := imported(t)
	f.vanished = true
	state := func() TunnelState {
		tun, err := m.Tunnel(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return tun.State
	}
	if got := state(); got != Disconnected {
		t.Fatalf("after import: %d", got)
	}
	for range 2 { // the second time it is a no-op
		if err := m.Connect(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := state(); got != Connected {
			t.Fatalf("after connect: %d", got)
		}
	}
	for range 2 {
		if err := m.Disconnect(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := state(); got != Disconnected {
			t.Fatalf("after disconnect: %d", got)
		}
	}
	if got := strings.Join(f.calls, " "); got != "ActivateConnection DeactivateConnection" {
		t.Errorf("calls: %s", got)
	}
}

func TestConnectWaitsForARunningDisconnect(t *testing.T) {
	f, m := imported(t)
	f.state, f.steps = nmDeactivating, 2
	if err := m.Connect(t.Context()); err != nil {
		t.Fatal(err)
	}
	if f.state != nmActivated {
		t.Errorf("state %d", f.state)
	}
}

func TestFailedAndStuckActivation(t *testing.T) {
	f, m := imported(t)
	f.fails = true
	if err := m.Connect(t.Context()); !errors.Is(err, ErrActivation) {
		t.Errorf("err = %v", err)
	}
	f.steps, f.state = 1<<30, nmActivating
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if err := m.Connect(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("stuck: err = %v", err)
	}
}

func TestWithoutProfile(t *testing.T) {
	m := &NetworkManager{bus: &fakeNM{}}
	if tun, err := m.Tunnel(t.Context()); err != nil || tun.State != Missing {
		t.Errorf("%v, %v", tun, err)
	}
	if err := m.Connect(t.Context()); !errors.Is(err, ErrMissing) {
		t.Errorf("connect: %v", err)
	}
	if err := m.Disconnect(t.Context()); !errors.Is(err, ErrMissing) {
		t.Errorf("disconnect: %v", err)
	}
}

func TestImportNeverOverwritesSilently(t *testing.T) {
	f, m := imported(t)
	c := parsed(t)
	if err := m.Import(t.Context(), c, "leon", false); !errors.Is(err, ErrExists) {
		t.Errorf("err = %v", err)
	}
	f.state = nmActivated
	if err := m.Import(t.Context(), c, "leon", true); !errors.Is(err, ErrActive) {
		t.Errorf("active: err = %v", err)
	}
	if len(f.calls) != 0 {
		t.Errorf("calls: %v", f.calls)
	}
	f.state = 0
	if err := m.Import(t.Context(), c, "leon", true); err != nil || strings.Join(f.calls, " ") != "Update" {
		t.Errorf("replace: %v, %v", err, f.calls)
	}
}

func TestImportErrorHidesNetworkManagersMessage(t *testing.T) {
	c := parsed(t)
	key := c.PrivateKey.String()
	m := &NetworkManager{bus: &fakeNM{reject: dbus.Error{Name: "x.InvalidProperty", Body: []any{"bad key " + key}}}}
	err := m.Import(t.Context(), c, "leon", false)
	if err == nil || strings.Contains(err.Error(), key) || !strings.Contains(err.Error(), "x.InvalidProperty") {
		t.Error("import error is missing, shows the key, or lacks the reason")
	}
}

func TestProfileIsPrivateManualAndOwnsDNS(t *testing.T) {
	s := parsed(t).settings("leon")
	if s["connection"]["autoconnect"].Value() != false {
		t.Error("profile would connect on its own")
	}
	if got := s["connection"]["permissions"].Value().([]string); len(got) != 1 || got[0] != "user:leon:" {
		t.Errorf("permissions = %v", got)
	}
	for _, family := range []string{"ipv4", "ipv6"} {
		if got, _ := s[family]["dns-priority"].Value().(int32); got >= 0 {
			t.Errorf("%s: other DNS servers stay in use", family)
		}
		if got, _ := s[family]["dns-search"].Value().([]string); len(got) != 1 || got[0] != "~" {
			t.Errorf("%s: dns-search = %v", family, got)
		}
	}
	if got := s["ipv4"]["dns-data"].Value().([]string); len(got) != 1 || got[0] != "10.66.0.1" {
		t.Errorf("dns = %v", got)
	}
}

// The sequences were recorded from NetworkManager with a dummy interface.
func TestEndsNamesTheFirstReasonOnce(t *testing.T) {
	f := &fakeNM{sent: make(chan *dbus.Signal, 20)}
	send := func(path dbus.ObjectPath, body ...any) { f.sent <- &dbus.Signal{Path: path, Body: body} }
	for _, s := range [][2]uint32{{1, 0}, {2, 0}, {3, 2}, {4, 2}} { // the user disconnects
		send(fakeActive, s[0], s[1])
	}
	send(fakeActive, "nonsense")
	for _, s := range [][2]uint32{{2, 0}, {3, 0}, {4, 3}} { // the device goes away
		send(fakeOther, s[0], s[1])
	}
	send(fakeActive, uint32(4), uint32(3)) // ends without a transition
	close(f.sent)

	ends, err := (&NetworkManager{bus: f}).Ends(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var got []Ended
	for e := range ends {
		got = append(got, e)
	}
	want := []Ended{{ByUser: true, ID: string(fakeActive)}, {ID: string(fakeOther)}, {ID: string(fakeActive)}}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestEndsReportsAMissingBus(t *testing.T) {
	m := &NetworkManager{bus: &fakeNM{reject: errors.New("no bus")}}
	if _, err := m.Ends(t.Context()); err == nil {
		t.Error("no error")
	}
}
