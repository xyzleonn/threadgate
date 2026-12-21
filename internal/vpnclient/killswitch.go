package vpnclient

import (
	"context"
	"errors"
	"fmt"

	"github.com/godbus/dbus/v5"
)

const (
	// KillSwitchUnit loads and removes the firewall rules. They are installed
	// by desktop/killswitch/install.sh; a polkit rule lets the user switch it.
	KillSwitchUnit = "threadgate-killswitch.service"

	systemdName = "org.freedesktop.systemd1"
	systemdPath = dbus.ObjectPath("/org/freedesktop/systemd1")
	managerIf   = systemdName + ".Manager"
	unitIf      = systemdName + ".Unit"
)

var (
	// ErrKillSwitchMissing means that the unit is not installed.
	ErrKillSwitchMissing = errors.New("der Kill Switch ist nicht installiert, siehe desktop/README.md")
	errKillSwitchFailed  = errors.New("der Zustand des Kill Switch ist unklar, ein Neustart des PCs schaltet ihn aus")
)

// KillSwitchState says whether traffic outside the tunnel is blocked.
type KillSwitchState int

// The states of the kill switch.
const (
	KillSwitchUnknown KillSwitchState = iota
	KillSwitchMissing
	KillSwitchOff
	KillSwitchOn
)

// KillSwitch controls the firewall rules through systemd.
type KillSwitch struct{ bus bus }

// KillSwitch returns the kill switch, reached over the same bus connection.
func (m *NetworkManager) KillSwitch() *KillSwitch {
	b := m.bus
	if s, ok := b.(systemBus); ok {
		s.name = systemdName
		b = s
	}
	return &KillSwitch{bus: b}
}

// State returns whether the kill switch is on.
func (k *KillSwitch) State(ctx context.Context) (KillSwitchState, error) {
	reply, err := k.bus.call(ctx, systemdPath, managerIf+".LoadUnit", KillSwitchUnit)
	if err != nil {
		return KillSwitchUnknown, systemdError(err)
	}
	var unit dbus.ObjectPath
	if err := dbus.Store(reply, &unit); err != nil {
		return KillSwitchUnknown, systemdError(err)
	}
	active, err := k.bus.property(ctx, unit, unitIf, "ActiveState")
	if err != nil {
		return KillSwitchUnknown, systemdError(err)
	}
	switch active {
	case "active", "reloading", "deactivating":
		return KillSwitchOn, nil
	case "failed":
		return KillSwitchUnknown, errKillSwitchFailed
	}
	load, err := k.bus.property(ctx, unit, unitIf, "LoadState")
	if err != nil {
		return KillSwitchUnknown, systemdError(err)
	}
	if load != "loaded" {
		return KillSwitchMissing, nil
	}
	return KillSwitchOff, nil
}

// Set switches the kill switch and waits until that is done.
func (k *KillSwitch) Set(ctx context.Context, on bool) error {
	want, method := KillSwitchOff, ".StopUnit"
	if on {
		want, method = KillSwitchOn, ".StartUnit"
	}
	s, err := k.State(ctx)
	switch {
	case err != nil && !errors.Is(err, errKillSwitchFailed):
		return err
	case s == want:
		return nil
	case s == KillSwitchMissing && on:
		return ErrKillSwitchMissing
	case s == KillSwitchMissing:
		return nil
	}
	if _, err := k.bus.call(ctx, systemdPath, managerIf+method, KillSwitchUnit, "replace"); err != nil {
		return systemdError(err)
	}
	for {
		s, err := k.State(ctx)
		if err != nil {
			return err
		}
		if s == want {
			return nil
		}
		if err := sleep(ctx, pollInterval); err != nil {
			return err
		}
	}
}

func systemdError(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return fmt.Errorf("systemd konnte den Kill Switch nicht steuern (%s)", errorName(err))
}
