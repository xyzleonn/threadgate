package vpnclient

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

// fakeSystemd behaves like systemd for our one unit: a job takes a few reads.
type fakeSystemd struct {
	bus    // nil: anything unexpected panics
	load   string
	active string
	target string
	steps  int
	stuck  bool
	reject error
	calls  []string
}

const fakeUnit = systemdPath + "/unit/threadgate_2dkillswitch_2eservice"

func (f *fakeSystemd) call(ctx context.Context, path dbus.ObjectPath, method string, args ...any) ([]any, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if path != systemdPath || args[0] != KillSwitchUnit {
		return nil, errors.New("wrong object or unit")
	}
	short := method[strings.LastIndex(method, ".")+1:]
	if short == "LoadUnit" {
		return []any{dbus.ObjectPath(fakeUnit)}, nil
	}
	f.calls = append(f.calls, short)
	if f.reject != nil {
		return nil, f.reject
	}
	f.steps = 2
	switch short {
	case "StartUnit":
		f.active, f.target = "activating", "active"
	case "StopUnit":
		f.active, f.target = "deactivating", "inactive"
	}
	return []any{dbus.ObjectPath("/job/1")}, nil
}

func (f *fakeSystemd) property(ctx context.Context, path dbus.ObjectPath, _, name string) (any, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if path != fakeUnit {
		return nil, errors.New("wrong unit")
	}
	if name == "LoadState" {
		return f.load, nil
	}
	if f.steps > 0 && !f.stuck {
		if f.steps--; f.steps == 0 {
			f.active = f.target
		}
	}
	return f.active, nil
}

func TestKillSwitchState(t *testing.T) {
	for _, c := range []struct {
		load, active string
		want         KillSwitchState
	}{
		{"not-found", "inactive", KillSwitchMissing},
		{"loaded", "inactive", KillSwitchOff},
		{"loaded", "active", KillSwitchOn},
		{"loaded", "deactivating", KillSwitchOn},
		{"loaded", "activating", KillSwitchOff},
		{"loaded", "failed", KillSwitchUnknown},
		{"not-found", "active", KillSwitchOn}, // files removed while the rules are loaded
	} {
		got, err := (&KillSwitch{bus: &fakeSystemd{load: c.load, active: c.active}}).State(t.Context())
		if got != c.want || (err != nil) != (c.want == KillSwitchUnknown) {
			t.Errorf("%s/%s: %v, %v", c.load, c.active, got, err)
		}
	}
}

func TestKillSwitchSetWaitsForTheResult(t *testing.T) {
	f := &fakeSystemd{load: "loaded", active: "inactive"}
	k := &KillSwitch{bus: f}
	for _, on := range []bool{true, true, false, false} { // every second one is a no-op
		if err := k.Set(t.Context(), on); err != nil {
			t.Fatal(err)
		}
		if want := map[bool]string{true: "active", false: "inactive"}[on]; f.active != want {
			t.Fatalf("returned while %s", f.active)
		}
	}
	if got := strings.Join(f.calls, " "); got != "StartUnit StopUnit" {
		t.Errorf("calls: %s", got)
	}
}

func TestKillSwitchSetReportsFailure(t *testing.T) {
	missing := &KillSwitch{bus: &fakeSystemd{load: "not-found", active: "inactive"}}
	if err := missing.Set(t.Context(), true); !errors.Is(err, ErrKillSwitchMissing) {
		t.Errorf("missing: %v", err)
	}
	if err := missing.Set(t.Context(), false); err != nil {
		t.Errorf("switching off what is not there: %v", err)
	}
	denied := &KillSwitch{bus: &fakeSystemd{load: "loaded", active: "active", reject: dbus.Error{Name: "x.Denied"}}}
	if err := denied.Set(t.Context(), false); err == nil || !strings.Contains(err.Error(), "x.Denied") {
		t.Errorf("denied: %v", err)
	}
	stuck := &KillSwitch{bus: &fakeSystemd{load: "loaded", active: "active", stuck: true}}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if err := stuck.Set(ctx, false); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("stuck: %v", err)
	}
}
