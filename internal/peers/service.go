// Package peers manages devices: validation, IP allocation, keys, client
// configs and keeping wg0 in line with the database.
package peers

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"schleuse/internal/store"
	"schleuse/internal/wg"
)

// Errors with a meaning for the user. The API maps them to messages.
var (
	ErrNotFound        = store.ErrNotFound
	ErrNameTaken       = store.ErrNameTaken
	ErrInvalidName     = errors.New("invalid device name")
	ErrInvalidKind     = errors.New("invalid device kind")
	ErrInvalidMode     = errors.New("invalid device mode")
	ErrNetworkFull     = errors.New("no free address left")
	ErrEndpointMissing = errors.New("server endpoint not configured")
	ErrWireGuardDown   = errors.New("wireguard interface not available")
)

// ActiveWindow: a device counts as active if its last handshake is at
// most this old. WireGuard has no real online state (master prompt §7).
const ActiveWindow = 3 * time.Minute

// Device status values.
const (
	StatusActive = "active"
	StatusIdle   = "idle"
	StatusNever  = "never"
	StatusPaused = "paused"
)

// RateSource provides live transfer rates in bytes per second.
type RateSource interface {
	Rates(key wg.Key) (rx, tx float64)
	ReplacePeer(id int64, replace func() error) error
}

// Service is the device manager. All mutations and reconciles are
// serialised by one mutex: with one admin that costs nothing and makes IP
// allocation trivially race-free inside the process. The UNIQUE constraint
// on devices.host is the backstop for anything outside it.
type Service struct {
	firstManualName string
	st              *store.Store
	wg              wg.Interface
	net             Network
	defaults        store.Settings
	now             func() time.Time
	log             *slog.Logger
	rates           RateSource

	mu sync.Mutex
}

// Options configures a Service.
type Options struct {
	Store    *store.Store
	WG       wg.Interface
	Network  Network
	Defaults store.Settings // used for settings never saved by the admin
	Now      func() time.Time
	Logger   *slog.Logger
	Rates    RateSource // optional
	// FirstManualName names the manual peer with the lowest address, the
	// emergency device from the server setup.
	FirstManualName string
}

// New returns a Service.
func New(o Options) *Service {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.FirstManualName == "" {
		o.FirstManualName = "Notfall-Gerät"
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	return &Service{
		st: o.Store, wg: o.WG, net: o.Network, defaults: o.Defaults,
		now: o.Now, log: o.Logger, rates: o.Rates, firstManualName: o.FirstManualName,
	}
}

// SetRates sets the live rate source (the stats collector), which itself
// needs the service's store, so it is wired after construction.
func (s *Service) SetRates(r RateSource) { s.rates = r }

// Network returns the address plan.
func (s *Service) Network() Network { return s.net }

// ---------------------------------------------------------------------------
// Views

// DeviceView is a device as the API shows it: database row merged with
// live data from wg0. Manual peers (emergency device) have Managed=false.
type DeviceView struct {
	ID              int64
	Managed         bool
	Name            string
	Kind            string
	Mode            string
	Status          string
	IPv4            netip.Addr
	IPv6            netip.Addr // invalid for manual peers without IPv6
	PublicKey       wg.Key
	LastHandshakeAt time.Time
	RxBytesTotal    int64
	TxBytesTotal    int64
	RxRate          float64
	TxRate          float64
	CreatedAt       time.Time
}

// Setup is handed out exactly once, when a device is created or reissued.
// It contains the device's private key and must never be stored or logged.
type Setup struct {
	Config   string
	Filename string
	QRSVG    string
}

// List returns all devices (managed and manual), managed ones first.
func (s *Service) List(ctx context.Context) ([]DeviceView, error) {
	list, _, _, err := s.ListWithDevice(ctx)
	return list, err
}

// ListWithDevice returns all devices along with the WireGuard device snapshot
// already queried to build them, so callers (e.g. status/SSE) do not query
// the kernel twice.
func (s *Service) ListWithDevice(ctx context.Context) ([]DeviceView, wg.Device, bool, error) {
	rows, err := store.ListDevices(ctx, s.st.DB)
	if err != nil {
		return nil, wg.Device{}, false, err
	}
	totals, err := store.TrafficTotals(ctx, s.st.DB)
	if err != nil {
		return nil, wg.Device{}, false, err
	}
	live := map[wg.Key]wg.Peer{}
	dev, wgErr := s.wg.Device(ctx)
	if wgErr == nil {
		for _, p := range dev.Peers {
			live[p.PublicKey] = p
		}
	}

	out := make([]DeviceView, 0, len(rows)+1)
	managedKeys := map[wg.Key]bool{}
	for _, r := range rows {
		v, key := s.view(r, totals[r.ID])
		managedKeys[key] = true
		if p, ok := live[key]; ok && !r.Paused {
			s.applyLive(&v, p)
		}
		out = append(out, v)
	}
	var manual []DeviceView
	for _, p := range dev.Peers {
		if managedKeys[p.PublicKey] || s.isOrphan(p) {
			continue
		}
		manual = append(manual, s.manualView(p))
	}
	// Numbered by address, so the names do not change with the order in
	// which the kernel lists the peers.
	slices.SortFunc(manual, func(a, b DeviceView) int { return a.IPv4.Compare(b.IPv4) })
	for i := range manual {
		manual[i].Name = s.firstManualName
		if i > 0 {
			manual[i].Name = fmt.Sprintf("Manuelles Gerät %d", i+1)
		}
	}
	return append(out, manual...), dev, wgErr == nil, nil
}

// Get returns one managed device.
func (s *Service) Get(ctx context.Context, id int64) (DeviceView, error) {
	r, err := store.GetDevice(ctx, s.st.DB, id)
	if err != nil {
		return DeviceView{}, err
	}
	totals, err := store.TrafficTotals(ctx, s.st.DB)
	if err != nil {
		return DeviceView{}, err
	}
	v, key := s.view(r, totals[r.ID])
	if dev, err := s.wg.Device(ctx); err == nil && !r.Paused {
		for _, p := range dev.Peers {
			if p.PublicKey == key {
				s.applyLive(&v, p)
			}
		}
	}
	return v, nil
}

func (s *Service) view(r store.Device, total store.Counters) (DeviceView, wg.Key) {
	key, _ := wg.ParseKey(r.PublicKey)
	a4, a6 := s.net.Addrs(r.Host)
	v := DeviceView{
		ID: r.ID, Managed: true, Name: r.Name, Kind: r.Kind, Mode: r.Mode,
		IPv4: a4, IPv6: a6, PublicKey: key, LastHandshakeAt: r.LastHandshakeAt,
		RxBytesTotal: total.Rx, TxBytesTotal: total.Tx, CreatedAt: r.CreatedAt,
	}
	v.Status = s.status(r.Paused, v.LastHandshakeAt)
	return v, key
}

func (s *Service) manualView(p wg.Peer) DeviceView {
	v := DeviceView{Managed: false, Kind: "other", PublicKey: p.PublicKey}
	for _, a := range p.AllowedIPs {
		switch {
		case a.Addr().Is4() && !v.IPv4.IsValid():
			v.IPv4 = a.Addr()
		case a.Addr().Is6() && !v.IPv6.IsValid():
			v.IPv6 = a.Addr()
		}
	}
	s.applyLive(&v, p)
	if v.Status == "" {
		v.Status = StatusNever
	}
	return v
}

func (s *Service) applyLive(v *DeviceView, p wg.Peer) {
	if p.LastHandshake.After(v.LastHandshakeAt) {
		v.LastHandshakeAt = p.LastHandshake
	}
	v.Status = s.status(false, v.LastHandshakeAt)
	if s.rates != nil {
		v.RxRate, v.TxRate = s.rates.Rates(p.PublicKey)
	}
}

func (s *Service) status(paused bool, hs time.Time) string {
	switch {
	case paused:
		return StatusPaused
	case hs.IsZero():
		return StatusNever
	case s.now().Sub(hs) <= ActiveWindow:
		return StatusActive
	default:
		return StatusIdle
	}
}

// ---------------------------------------------------------------------------
// Mutations

// CreateInput is what the admin enters in step 1 and 2 of the wizard.
type CreateInput struct {
	Name string
	Kind string
	Mode string
}

// Create adds a device: database row and wg0 peer, or neither.
func (s *Service) Create(ctx context.Context, in CreateInput) (DeviceView, Setup, error) {
	name, err := NormalizeName(in.Name)
	if err != nil {
		return DeviceView{}, Setup{}, err
	}
	if !kinds[in.Kind] {
		return DeviceView{}, Setup{}, ErrInvalidKind
	}
	if in.Mode != ModeFull && in.Mode != ModeVPNOnly {
		return DeviceView{}, Setup{}, ErrInvalidMode
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	settings, serverKey, err := s.prepareConfig(ctx)
	if err != nil {
		return DeviceView{}, Setup{}, err
	}
	priv, psk, err := newKeys()
	if err != nil {
		return DeviceView{}, Setup{}, err
	}

	var row store.Device
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		used, err := store.UsedHosts(ctx, tx)
		if err != nil {
			return err
		}
		host := 0
		for h := MinHost; h <= MaxHost; h++ {
			if !used[h] {
				host = h
				break
			}
		}
		if host == 0 {
			return ErrNetworkFull
		}
		row, err = store.InsertDevice(ctx, tx, store.Device{
			Name: name, Kind: in.Kind, Mode: in.Mode, Host: host,
			PublicKey: priv.PublicKey().String(), PresharedKey: psk.String(),
		}, s.now())
		if err != nil {
			return err
		}
		// wg0 last inside the transaction: if it fails, the row is rolled
		// back and nothing is left half-created.
		return s.upsert(ctx, priv.PublicKey(), psk, host)
	})
	if err != nil {
		return DeviceView{}, Setup{}, err
	}

	setup, err := s.setup(settings, serverKey, priv, psk, row.Host, row.Mode)
	if err != nil {
		// Device exists and works; only the QR failed. Report it, the
		// admin can reissue.
		s.log.Error("device created but setup rendering failed", "device", row.ID, "err", err)
	}
	s.log.Info("device created", "device", row.ID, "host", row.Host)
	v, _ := s.view(row, store.Counters{})
	return v, setup, err
}

// Update changes name and/or kind and/or the paused flag. nil = unchanged.
type Update struct {
	Name   *string
	Kind   *string
	Paused *bool
}

// Update applies u to a device. Pausing removes the peer from wg0 at once;
// resuming adds it again.
func (s *Service) Update(ctx context.Context, id int64, u Update) (DeviceView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		row, err := store.GetDevice(ctx, tx, id)
		if err != nil {
			return err
		}
		wasPaused := row.Paused
		if u.Name != nil {
			if row.Name, err = NormalizeName(*u.Name); err != nil {
				return err
			}
		}
		if u.Kind != nil {
			if !kinds[*u.Kind] {
				return ErrInvalidKind
			}
			row.Kind = *u.Kind
		}
		if u.Paused != nil {
			row.Paused = *u.Paused
		}
		if err := store.UpdateDevice(ctx, tx, row, s.now()); err != nil {
			return err
		}
		key, psk, err := rowKeys(row)
		if err != nil {
			return err
		}
		switch {
		case row.Paused && !wasPaused:
			return s.remove(ctx, key)
		case !row.Paused && wasPaused:
			return s.upsert(ctx, key, psk, row.Host)
		}
		return nil
	})
	if err != nil {
		return DeviceView{}, err
	}
	s.log.Info("device updated", "device", id)
	return s.Get(ctx, id)
}

// Delete removes a device from wg0 and the database.
func (s *Service) Delete(ctx context.Context, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		row, err := store.GetDevice(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := store.DeleteDevice(ctx, tx, id); err != nil {
			return err
		}
		key, _, err := rowKeys(row)
		if err != nil {
			return err
		}
		return s.remove(ctx, key)
	})
	if err == nil {
		s.log.Info("device deleted", "device", id)
	}
	return err
}

// Reissue gives a device new keys (same name, same IP). The old config
// stops working at once. mode "" keeps the current mode.
func (s *Service) Reissue(ctx context.Context, id int64, mode string) (DeviceView, Setup, error) {
	if mode != "" && mode != ModeFull && mode != ModeVPNOnly {
		return DeviceView{}, Setup{}, ErrInvalidMode
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	settings, serverKey, err := s.prepareConfig(ctx)
	if err != nil {
		return DeviceView{}, Setup{}, err
	}
	priv, psk, err := newKeys()
	if err != nil {
		return DeviceView{}, Setup{}, err
	}

	var row store.Device
	var oldKey wg.Key
	replace := func() error {
		return s.st.Tx(ctx, func(tx *sql.Tx) error {
			row, err = store.GetDevice(ctx, tx, id)
			if err != nil {
				return err
			}
			if oldKey, _, err = rowKeys(row); err != nil {
				return err
			}
			row.PublicKey, row.PresharedKey = priv.PublicKey().String(), psk.String()
			row.LastHandshakeAt = time.Time{}
			if mode != "" {
				row.Mode = mode
			}
			if err := store.UpdateDevice(ctx, tx, row, s.now()); err != nil {
				return err
			}
			if err := store.SaveCounterState(ctx, tx, row.ID, store.Counters{}, s.now()); err != nil {
				return err
			}
			if row.Paused {
				return nil // stays out of wg0 until resumed
			}
			return s.upsert(ctx, priv.PublicKey(), psk, row.Host)
		})
	}
	if s.rates != nil {
		err = s.rates.ReplacePeer(id, replace)
	} else {
		err = replace()
	}
	if err != nil {
		return DeviceView{}, Setup{}, err
	}
	// The new peer already took over the IPs. If removing the old one
	// fails, it has no AllowedIPs left and reconcile removes it as orphan.
	if err := s.remove(ctx, oldKey); err != nil {
		s.log.Warn("old peer not removed, reconcile will retry", "device", id, "err", err)
	}

	setup, err := s.setup(settings, serverKey, priv, psk, row.Host, row.Mode)
	s.log.Info("device reissued", "device", id)
	v, _ := s.view(row, store.Counters{})
	return v, setup, err
}

// ---------------------------------------------------------------------------
// Settings

// Settings returns the current settings.
func (s *Service) Settings(ctx context.Context) (store.Settings, error) {
	return store.LoadSettings(ctx, s.st.DB, s.defaults)
}

// SettingsPatch changes some settings. nil = unchanged.
type SettingsPatch struct {
	Endpoint *string
	DNS      *[]string
	MTU      *int
	Theme    *string
}

// SaveSettings validates and stores a patch. Changes only affect configs
// generated afterwards.
func (s *Service) SaveSettings(ctx context.Context, p SettingsPatch) (store.Settings, error) {
	var vals []struct {
		key string
		val any
	}
	add := func(k string, v any) {
		vals = append(vals, struct {
			key string
			val any
		}{k, v})
	}
	if p.Endpoint != nil {
		ep, err := NormalizeEndpoint(*p.Endpoint)
		if err != nil {
			return store.Settings{}, err
		}
		add("endpoint", ep)
	}
	if p.DNS != nil {
		dns, err := NormalizeDNS(*p.DNS)
		if err != nil {
			return store.Settings{}, err
		}
		add("dns", dns)
	}
	if p.MTU != nil {
		if m := *p.MTU; m != 0 && (m < 1280 || m > 1500) {
			return store.Settings{}, &FieldError{Field: "mtu", Msg: "MTU muss 0 (automatisch) oder 1280–1500 sein."}
		}
		add("mtu", *p.MTU)
	}
	if p.Theme != nil {
		if !slices.Contains([]string{"light", "dark", "system"}, *p.Theme) {
			return store.Settings{}, &FieldError{Field: "theme", Msg: "Design muss hell, dunkel oder System sein."}
		}
		add("theme", *p.Theme)
	}
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		for _, v := range vals {
			if err := store.SaveSetting(ctx, tx, v.key, v.val, s.now()); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return store.Settings{}, err
	}
	return s.Settings(ctx)
}

// ---------------------------------------------------------------------------
// Helpers

func (s *Service) prepareConfig(ctx context.Context) (store.Settings, wg.Key, error) {
	settings, err := s.Settings(ctx)
	if err != nil {
		return store.Settings{}, wg.Key{}, err
	}
	if settings.Endpoint == "" {
		return store.Settings{}, wg.Key{}, ErrEndpointMissing
	}
	dev, err := s.wg.Device(ctx)
	if err != nil {
		return store.Settings{}, wg.Key{}, fmt.Errorf("%w: %w", ErrWireGuardDown, err)
	}
	return settings, dev.PublicKey, nil
}

func (s *Service) setup(st store.Settings, serverKey, priv, psk wg.Key, host int, mode string) (Setup, error) {
	a4, a6 := s.net.Addrs(host)
	cfg := ClientConfig{
		PrivateKey: priv, PresharedKey: psk, ServerPublicKey: serverKey,
		Address4: a4, Address6: a6, DNS: st.DNS, MTU: st.MTU,
		Endpoint: st.Endpoint, Mode: mode, Network: s.net,
	}.Render()
	svg, err := QRSVG(cfg)
	return Setup{Config: cfg, Filename: "schleuse.conf", QRSVG: svg}, err
}

func (s *Service) upsert(ctx context.Context, key, psk wg.Key, host int) error {
	err := s.wg.UpsertPeer(ctx, wg.PeerConfig{
		PublicKey: key, PresharedKey: psk, AllowedIPs: s.net.PeerAllowedIPs(host),
	})
	if err != nil {
		return fmt.Errorf("%w: %w", ErrWireGuardDown, err)
	}
	return nil
}

func (s *Service) remove(ctx context.Context, key wg.Key) error {
	if err := s.wg.RemovePeer(ctx, key); err != nil {
		return fmt.Errorf("%w: %w", ErrWireGuardDown, err)
	}
	return nil
}

func newKeys() (priv, psk wg.Key, err error) {
	if priv, err = wg.GeneratePrivateKey(); err != nil {
		return
	}
	psk, err = wg.GeneratePresharedKey()
	return
}

func rowKeys(r store.Device) (pub, psk wg.Key, err error) {
	if pub, err = wg.ParseKey(r.PublicKey); err != nil {
		return
	}
	psk, err = wg.ParseKey(r.PresharedKey)
	return
}

// NormalizeName trims a device name and checks it: 1–40 characters, no
// control characters.
func NormalizeName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	n := len([]rune(name))
	if n < 1 || n > 40 {
		return "", ErrInvalidName
	}
	for _, r := range name {
		if unicode.IsControl(r) || r == unicode.ReplacementChar {
			return "", ErrInvalidName
		}
	}
	return name, nil
}
