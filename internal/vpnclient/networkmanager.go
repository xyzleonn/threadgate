package vpnclient

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	// ProfileUUID identifies our profile, so renaming it does no harm and a
	// foreign profile of the same name is never touched.
	ProfileUUID = "5d0c6c0e-7a52-4c0b-9a5e-6f1f0b7c8d21"
	// InterfaceName is the network interface of the tunnel.
	InterfaceName = "threadgate"
	profileName   = "Threadgate"

	nmName       = "org.freedesktop.NetworkManager"
	nmPath       = dbus.ObjectPath("/org/freedesktop/NetworkManager")
	settingsPath = nmPath + "/Settings"
	settingsIf   = nmName + ".Settings"
	connectionIf = settingsIf + ".Connection"
	activeIf     = nmName + ".Connection.Active"

	pollInterval = 100 * time.Millisecond
)

// NMActiveConnectionState values.
const (
	nmActivating   = 1
	nmActivated    = 2
	nmDeactivating = 3
	nmDeactivated  = 4

	nmReasonUser = 2 // NMActiveConnectionStateReason: ended on request
)

var (
	// ErrMissing means that no config was imported yet.
	ErrMissing = errors.New("kein VPN-Profil vorhanden, zuerst: threadgate import <datei>")
	// ErrExists means that an import would overwrite a profile.
	ErrExists = errors.New("es gibt schon ein VPN-Profil, ersetzen mit: threadgate import -replace <datei>")
	// ErrActive means that the profile is in use.
	ErrActive = errors.New("das VPN ist verbunden, zuerst trennen: threadgate down")
	// ErrActivation means that NetworkManager gave up on the tunnel.
	ErrActivation = errors.New("NetworkManager konnte den Tunnel nicht aufbauen")
)

// bus is the part of D-Bus we use. Tests replace it with a fake.
type bus interface {
	call(ctx context.Context, path dbus.ObjectPath, method string, args ...any) ([]any, error)
	property(ctx context.Context, path dbus.ObjectPath, iface, name string) (any, error)
	// signals delivers the bodies of a signal until ctx ends. The channel is
	// closed when the bus connection breaks.
	signals(ctx context.Context, iface, member string) (<-chan *dbus.Signal, error)
	close() error
}

// NetworkManager controls the tunnel profile over the system bus. No root
// needed: NetworkManager allows this for the user at the computer.
type NetworkManager struct{ bus bus }

// Tunnel is a snapshot of the tunnel.
type Tunnel struct {
	State     TunnelState
	Interface string // empty unless active
	ID        string // differs for every activation, empty unless active
}

// Ended says that a connection of NetworkManager went down.
type Ended struct {
	// ByUser is true if someone asked for it, in whatever program. Otherwise
	// the tunnel broke, for example because the PC went to sleep.
	ByUser bool
	ID     string // of the tunnel, see Tunnel.ID
}

// Open connects to the system bus.
func Open(ctx context.Context) (*NetworkManager, error) {
	conn, err := dbus.ConnectSystemBus(dbus.WithContext(ctx))
	if err != nil {
		return nil, fmt.Errorf("system-D-Bus nicht erreichbar: %w", err)
	}
	return &NetworkManager{bus: systemBus{conn, nmName}}, nil
}

// service returns the same bus connection, but to talk to another service.
func (m *NetworkManager) service(name string) bus {
	if b, ok := m.bus.(systemBus); ok {
		b.name = name
		return b
	}
	return m.bus
}

// Close releases the bus connection. The tunnel stays as it is.
func (m *NetworkManager) Close() error { return m.bus.close() }

// Import stores the config as a profile that only the given user may use and
// that never connects on its own.
func (m *NetworkManager) Import(ctx context.Context, c Config, user string, replace bool) error {
	path, err := m.profile(ctx)
	if err != nil && !errors.Is(err, ErrMissing) {
		return err
	}
	if err == nil {
		if !replace {
			return ErrExists
		}
		t, err := m.Tunnel(ctx)
		if err != nil {
			return err
		}
		if t.State != Disconnected {
			return ErrActive
		}
		_, err = m.bus.call(ctx, path, connectionIf+".Update", c.settings(user))
		return importError(err)
	}
	_, err = m.bus.call(ctx, settingsPath, settingsIf+".AddConnection", c.settings(user))
	return importError(err)
}

// importError drops NetworkManager's message: it may quote the settings, and
// those contain the private key.
func importError(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("NetworkManager hat das Profil abgelehnt (%s)", errorName(err))
}

// Tunnel returns the current state of the tunnel.
func (m *NetworkManager) Tunnel(ctx context.Context) (Tunnel, error) {
	if _, err := m.profile(ctx); err != nil {
		if errors.Is(err, ErrMissing) {
			return Tunnel{State: Missing}, nil
		}
		return Tunnel{}, err
	}
	v, err := m.bus.property(ctx, nmPath, nmName, "ActiveConnections")
	if err != nil {
		return Tunnel{}, unavailable(err)
	}
	paths, _ := v.([]dbus.ObjectPath)
	for _, p := range paths {
		uuid, err := m.bus.property(ctx, p, activeIf, "Uuid")
		if err != nil {
			if gone(err) {
				continue // ended since we got the list
			}
			return Tunnel{}, unavailable(err)
		}
		if uuid != ProfileUUID {
			continue
		}
		state, err := m.bus.property(ctx, p, activeIf, "State")
		if err != nil {
			if gone(err) {
				continue
			}
			return Tunnel{}, unavailable(err)
		}
		t := Tunnel{Interface: InterfaceName, ID: string(p)}
		switch state {
		case uint32(nmActivating):
			t.State = Connecting
		case uint32(nmActivated):
			t.State = Connected
		case uint32(nmDeactivating):
			t.State = Disconnecting
		default:
			continue
		}
		return t, nil
	}
	return Tunnel{State: Disconnected}, nil
}

// Connect brings the tunnel up and waits until NetworkManager has set it up.
// That does not mean yet that the server answers.
func (m *NetworkManager) Connect(ctx context.Context) error {
	t, err := m.Tunnel(ctx)
	if err != nil {
		return err
	}
	if t.State == Disconnecting {
		if err := m.waitDisconnected(ctx); err != nil {
			return err
		}
		t.State = Disconnected
	}
	switch t.State {
	case Missing:
		return ErrMissing
	case Connected:
		return nil
	case Disconnected:
		path, err := m.profile(ctx)
		if err != nil {
			return err
		}
		none := dbus.ObjectPath("/")
		if _, err := m.bus.call(ctx, nmPath, nmName+".ActivateConnection", path, none, none); err != nil {
			return fmt.Errorf("%w (%s)", ErrActivation, errorName(err))
		}
	}
	for {
		t, err := m.Tunnel(ctx)
		if err != nil {
			return err
		}
		switch t.State {
		case Connected:
			return nil
		case Connecting:
		default:
			return ErrActivation
		}
		if err := sleep(ctx, pollInterval); err != nil {
			return err
		}
	}
}

// Disconnect takes the tunnel down and waits until it is gone.
func (m *NetworkManager) Disconnect(ctx context.Context) error {
	t, err := m.Tunnel(ctx)
	if err != nil {
		return err
	}
	switch t.State {
	case Missing:
		return ErrMissing
	case Disconnected:
		return nil
	case Connecting, Connected:
		_, err := m.bus.call(ctx, nmPath, nmName+".DeactivateConnection", dbus.ObjectPath(t.ID))
		if err != nil && errorName(err) != nmName+".ConnectionNotActive" {
			return fmt.Errorf("NetworkManager konnte den Tunnel nicht trennen (%s)", errorName(err))
		}
	}
	return m.waitDisconnected(ctx)
}

// Ends reports every connection that goes down, once and with the first reason
// given: later signals about the same connection only name the follow-up.
func (m *NetworkManager) Ends(ctx context.Context) (<-chan Ended, error) {
	in, err := m.bus.signals(ctx, activeIf, "StateChanged")
	if err != nil {
		return nil, unavailable(err)
	}
	out := make(chan Ended)
	go func() {
		defer close(out)
		ending := map[dbus.ObjectPath]bool{}
		for s := range in {
			var state, reason uint32
			if dbus.Store(s.Body, &state, &reason) != nil || (state != nmDeactivating && state != nmDeactivated) {
				continue
			}
			known := ending[s.Path]
			if state == nmDeactivated {
				delete(ending, s.Path)
			} else {
				ending[s.Path] = true
			}
			if known {
				continue
			}
			select {
			case out <- Ended{ByUser: reason == nmReasonUser, ID: string(s.Path)}:
			case <-ctx.Done():
				return
			}
		}
	}()
	return out, nil
}

func (m *NetworkManager) waitDisconnected(ctx context.Context) error {
	for {
		t, err := m.Tunnel(ctx)
		if err != nil {
			return err
		}
		switch t.State {
		case Disconnected:
			return nil
		case Missing:
			return ErrMissing
		}
		if err := sleep(ctx, pollInterval); err != nil {
			return err
		}
	}
}

func (m *NetworkManager) profile(ctx context.Context) (dbus.ObjectPath, error) {
	out, err := m.bus.call(ctx, settingsPath, settingsIf+".GetConnectionByUuid", ProfileUUID)
	if err != nil {
		if errorName(err) == settingsIf+".InvalidConnection" {
			return "", ErrMissing
		}
		return "", unavailable(err)
	}
	if len(out) == 1 {
		if path, ok := out[0].(dbus.ObjectPath); ok {
			return path, nil
		}
	}
	return "", errors.New("unerwartete Antwort von NetworkManager")
}

// settings translates the config into a NetworkManager profile.
func (c Config) settings(user string) map[string]map[string]dbus.Variant {
	v := dbus.MakeVariant
	peer := map[string]dbus.Variant{
		"public-key":  v(c.PublicKey.String()),
		"endpoint":    v(c.Endpoint),
		"allowed-ips": v(stringsOf(c.AllowedIPs)),
	}
	if c.Keepalive > 0 {
		peer["persistent-keepalive"] = v(c.Keepalive)
	}
	if c.PresharedKey != nil {
		peer["preshared-key"] = v(c.PresharedKey.String())
		peer["preshared-key-flags"] = v(uint32(0)) // stored by NetworkManager, root only
	}
	wireguard := map[string]dbus.Variant{
		"private-key":       v(c.PrivateKey.String()),
		"private-key-flags": v(uint32(0)),
		"peers":             v([]map[string]dbus.Variant{peer}),
	}
	if c.MTU > 0 {
		wireguard["mtu"] = v(c.MTU)
	}
	return map[string]map[string]dbus.Variant{
		"connection": {
			"id":             v(profileName),
			"uuid":           v(ProfileUUID),
			"type":           v("wireguard"),
			"interface-name": v(InterfaceName),
			"autoconnect":    v(false),
			"permissions":    v([]string{"user:" + user + ":"}),
		},
		"wireguard": wireguard,
		"ipv4":      c.ipSettings(true),
		"ipv6":      c.ipSettings(false),
	}
}

func (c Config) ipSettings(v4 bool) map[string]dbus.Variant {
	addresses := []map[string]dbus.Variant{}
	for _, p := range c.Addresses {
		if p.Addr().Is4() == v4 {
			addresses = append(addresses, map[string]dbus.Variant{
				"address": dbus.MakeVariant(p.Addr().String()),
				"prefix":  dbus.MakeVariant(uint32(p.Bits())), // #nosec G115 -- 0 to 128
			})
		}
	}
	if len(addresses) == 0 {
		return map[string]dbus.Variant{"method": dbus.MakeVariant("disabled")}
	}
	s := map[string]dbus.Variant{
		"method":       dbus.MakeVariant("manual"),
		"address-data": dbus.MakeVariant(addresses),
	}
	if len(c.DNS) == 0 {
		return s
	}
	// A negative priority makes NetworkManager drop the DNS servers of all
	// other connections, "~" sends every domain here. Without both,
	// systemd-resolved would keep asking the router as well (T13).
	s["dns-priority"] = dbus.MakeVariant(int32(-50))
	s["dns-search"] = dbus.MakeVariant([]string{"~"})
	servers := []string{}
	for _, a := range c.DNS {
		if a.Is4() == v4 {
			servers = append(servers, a.String())
		}
	}
	s["dns-data"] = dbus.MakeVariant(servers)
	return s
}

func stringsOf[T fmt.Stringer](list []T) []string {
	out := make([]string, len(list))
	for i, x := range list {
		out[i] = x.String()
	}
	return out
}

func errorName(err error) string {
	var e dbus.Error
	if errors.As(err, &e) {
		return e.Name
	}
	return "keine Antwort"
}

// gone reports whether an object vanished between two calls.
func gone(err error) bool {
	switch errorName(err) {
	case "org.freedesktop.DBus.Error.UnknownObject", "org.freedesktop.DBus.Error.UnknownMethod",
		"org.freedesktop.DBus.Error.UnknownInterface":
		return true
	}
	return false
}

func unavailable(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return fmt.Errorf("NetworkManager ist nicht erreichbar (%s)", errorName(err))
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

type systemBus struct {
	conn *dbus.Conn
	name string // of the service behind the bus
}

func (b systemBus) call(ctx context.Context, path dbus.ObjectPath, method string, args ...any) ([]any, error) {
	c := b.conn.Object(b.name, path).CallWithContext(ctx, method, 0, args...)
	return c.Body, c.Err
}

func (b systemBus) property(ctx context.Context, path dbus.ObjectPath, iface, name string) (any, error) {
	var v dbus.Variant
	err := b.conn.Object(b.name, path).
		CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, iface, name).Store(&v)
	return v.Value(), err
}

func (b systemBus) signals(ctx context.Context, iface, member string) (<-chan *dbus.Signal, error) {
	err := b.conn.AddMatchSignalContext(ctx, dbus.WithMatchSender(b.name),
		dbus.WithMatchInterface(iface), dbus.WithMatchMember(member))
	if err != nil {
		return nil, err
	}
	ch := make(chan *dbus.Signal, 32)
	b.conn.Signal(ch)
	return ch, nil
}

func (b systemBus) close() error { return b.conn.Close() }
