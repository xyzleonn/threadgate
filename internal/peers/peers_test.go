package peers

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"schleuse/internal/stats"
	"schleuse/internal/store"
	"schleuse/internal/wg"
)

var errBoom = errors.New("netlink exploded")

type env struct {
	svc  *Service
	mock *wg.Mock
	st   *store.Store
	logs *bytes.Buffer
	now  *time.Time
}

func newEnv(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	m, err := wg.NewMock("wg0", 51820, clock)
	if err != nil {
		t.Fatal(err)
	}
	n, err := ParseNetwork("10.66.0.0/24", "fdd2:8840:f04b::/64")
	if err != nil {
		t.Fatal(err)
	}
	logs := &bytes.Buffer{}
	svc := New(Options{
		Store: st, WG: m, Network: n, Now: clock,
		Logger:   slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
		Defaults: store.Settings{Endpoint: "203.0.113.10:51820", DNS: []string{"10.66.0.1"}, Theme: "system"},
	})
	return &env{svc: svc, mock: m, st: st, logs: logs, now: &now}
}

func (e *env) create(t *testing.T, name string) (DeviceView, Setup) {
	t.Helper()
	v, s, err := e.svc.Create(context.Background(), CreateInput{Name: name, Kind: "phone", Mode: ModeFull})
	if err != nil {
		t.Fatalf("create %q: %v", name, err)
	}
	return v, s
}

func (e *env) wgPeers(t *testing.T) map[wg.Key]wg.Peer {
	t.Helper()
	d, err := e.mock.Device(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out := map[wg.Key]wg.Peer{}
	for _, p := range d.Peers {
		out[p.PublicKey] = p
	}
	return out
}

func (e *env) dbCount(t *testing.T) int {
	t.Helper()
	var n int
	if err := e.st.DB.QueryRow(`SELECT count(*) FROM devices`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func emergencyPeer(t *testing.T) wg.PeerConfig {
	t.Helper()
	priv, _ := wg.GeneratePrivateKey()
	psk, _ := wg.GeneratePresharedKey()
	return wg.PeerConfig{
		PublicKey: priv.PublicKey(), PresharedKey: psk,
		AllowedIPs: []netip.Prefix{netip.MustParsePrefix("10.66.0.2/32")},
	}
}

// ---------------------------------------------------------------------------

func TestNetwork(t *testing.T) {
	n, _ := ParseNetwork("10.66.0.0/24", "fdd2:8840:f04b::/64")
	a4, a6 := n.Addrs(10)
	if a4.String() != "10.66.0.10" || a6.String() != "fdd2:8840:f04b::a" {
		t.Errorf("Addrs(10) = %s, %s", a4, a6)
	}
	if h, ok := n.HostOf(netip.MustParseAddr("10.66.0.254")); !ok || h != 254 {
		t.Errorf("HostOf = %d, %v", h, ok)
	}
	if _, ok := n.HostOf(netip.MustParseAddr("10.67.0.5")); ok {
		t.Error("address outside the network accepted")
	}
	for _, bad := range [][2]string{
		{"10.66.0.0/16", "fdd2:8840:f04b::/64"},
		{"10.66.0.0/24", "fdd2:8840:f04b::/48"},
		{"fdd2::/64", "fdd2:8840:f04b::/64"},
	} {
		if _, err := ParseNetwork(bad[0], bad[1]); err == nil {
			t.Errorf("ParseNetwork(%v) accepted", bad)
		}
	}
}

func TestCreateWritesDBAndWG(t *testing.T) {
	e := newEnv(t)
	v, setup := e.create(t, "  iPhone   von Leon ")

	if v.Name != "iPhone von Leon" {
		t.Errorf("name not normalised: %q", v.Name)
	}
	if v.IPv4.String() != "10.66.0.10" || v.Status != StatusNever {
		t.Errorf("unexpected view %+v", v)
	}
	p, ok := e.wgPeers(t)[v.PublicKey]
	if !ok {
		t.Fatal("peer not on wg0")
	}
	if !p.HasPresharedKey || len(p.AllowedIPs) != 2 {
		t.Errorf("wg peer incomplete: %+v", p)
	}
	if !strings.Contains(setup.Config, "PrivateKey = ") || !strings.HasPrefix(setup.QRSVG, "<svg") {
		t.Error("setup incomplete")
	}

	// The private key from the config must not be anywhere in the DB.
	priv := configValue(setup.Config, "PrivateKey")
	var hits int
	_ = e.st.DB.QueryRow(`SELECT count(*) FROM devices WHERE public_key = ? OR preshared_key = ?`, priv, priv).Scan(&hits)
	if hits != 0 {
		t.Fatal("private key stored in the database")
	}
}

func TestCreateValidation(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	cases := []struct {
		in   CreateInput
		want error
	}{
		{CreateInput{Name: "", Kind: "phone", Mode: ModeFull}, ErrInvalidName},
		{CreateInput{Name: strings.Repeat("x", 41), Kind: "phone", Mode: ModeFull}, ErrInvalidName},
		{CreateInput{Name: "a\x00b", Kind: "phone", Mode: ModeFull}, ErrInvalidName},
		{CreateInput{Name: "ok", Kind: "toaster", Mode: ModeFull}, ErrInvalidKind},
		{CreateInput{Name: "ok", Kind: "phone", Mode: "half"}, ErrInvalidMode},
	}
	for _, c := range cases {
		if _, _, err := e.svc.Create(ctx, c.in); !errors.Is(err, c.want) {
			t.Errorf("%+v: want %v, got %v", c.in, c.want, err)
		}
	}
	e.create(t, "iPad")
	if _, _, err := e.svc.Create(ctx, CreateInput{Name: "IPAD", Kind: "tablet", Mode: ModeFull}); !errors.Is(err, ErrNameTaken) {
		t.Errorf("duplicate name: %v", err)
	}
	if e.dbCount(t) != 1 || len(e.wgPeers(t)) != 1 {
		t.Error("failed creates left something behind")
	}
}

func TestCreateFailsCleanlyWhenWireGuardFails(t *testing.T) {
	e := newEnv(t)
	e.mock.FailNext(errBoom)
	_, _, err := e.svc.Create(context.Background(), CreateInput{Name: "iPhone", Kind: "phone", Mode: ModeFull})
	if !errors.Is(err, ErrWireGuardDown) || !errors.Is(err, errBoom) {
		t.Fatalf("want wrapped wg error, got %v", err)
	}
	if e.dbCount(t) != 0 {
		t.Fatal("half-created device left in the database")
	}
	if len(e.wgPeers(t)) != 0 {
		t.Fatal("peer left on wg0")
	}
	// The next try works and gets the first address.
	v, _ := e.create(t, "iPhone")
	if v.IPv4.String() != "10.66.0.10" {
		t.Errorf("address leaked by failed create: %s", v.IPv4)
	}
}

func TestCreateWithoutEndpoint(t *testing.T) {
	e := newEnv(t)
	e.svc.defaults.Endpoint = ""
	_, _, err := e.svc.Create(context.Background(), CreateInput{Name: "x", Kind: "phone", Mode: ModeFull})
	if !errors.Is(err, ErrEndpointMissing) {
		t.Fatalf("want ErrEndpointMissing, got %v", err)
	}
}

func TestConcurrentCreatesGetUniqueAddresses(t *testing.T) {
	e := newEnv(t)
	const n = 40
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := range n {
		wg.Go(func() {
			_, _, err := e.svc.Create(context.Background(), CreateInput{
				Name: "Gerät " + string(rune('A'+i%26)) + strings.Repeat("!", i/26), Kind: "other", Mode: ModeFull,
			})
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	list, _ := e.svc.List(context.Background())
	seen := map[netip.Addr]bool{}
	for _, d := range list {
		if seen[d.IPv4] {
			t.Fatalf("address %s assigned twice", d.IPv4)
		}
		seen[d.IPv4] = true
	}
	if len(seen) != n || len(e.wgPeers(t)) != n {
		t.Fatalf("want %d devices, got %d in list, %d on wg0", n, len(seen), len(e.wgPeers(t)))
	}
}

func TestNetworkFullAndAddressReuse(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	var first DeviceView
	for i := MinHost; i <= MaxHost; i++ {
		v, _ := e.create(t, "d"+netip.AddrFrom4([4]byte{0, 0, 0, byte(i)}).String())
		if i == MinHost {
			first = v
		}
	}
	if _, _, err := e.svc.Create(ctx, CreateInput{Name: "zu viel", Kind: "phone", Mode: ModeFull}); !errors.Is(err, ErrNetworkFull) {
		t.Fatalf("want ErrNetworkFull, got %v", err)
	}
	if err := e.svc.Delete(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	v, _ := e.create(t, "Nachrücker")
	if v.IPv4 != first.IPv4 {
		t.Errorf("freed address not reused: got %s want %s", v.IPv4, first.IPv4)
	}
}

func TestPauseResumeDelete(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	v, _ := e.create(t, "MacBook")
	yes, no := true, false

	if _, err := e.svc.Update(ctx, v.ID, Update{Paused: &yes}); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.wgPeers(t)[v.PublicKey]; ok {
		t.Fatal("paused device still on wg0")
	}
	got, _ := e.svc.Get(ctx, v.ID)
	if got.Status != StatusPaused {
		t.Errorf("status %q", got.Status)
	}

	if _, err := e.svc.Update(ctx, v.ID, Update{Paused: &no}); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.wgPeers(t)[v.PublicKey]; !ok {
		t.Fatal("resumed device not on wg0")
	}

	// A failing wg0 must not leave DB and wg0 disagreeing.
	e.mock.FailNext(errBoom)
	if _, err := e.svc.Update(ctx, v.ID, Update{Paused: &yes}); err == nil {
		t.Fatal("pause should fail when wg fails")
	}
	got, _ = e.svc.Get(ctx, v.ID)
	if got.Status == StatusPaused {
		t.Fatal("DB says paused although wg0 still has the peer")
	}

	e.mock.FailNext(errBoom)
	if err := e.svc.Delete(ctx, v.ID); err == nil {
		t.Fatal("delete should fail when wg fails")
	}
	if e.dbCount(t) != 1 {
		t.Fatal("device deleted from DB although still on wg0")
	}
	if err := e.svc.Delete(ctx, v.ID); err != nil {
		t.Fatal(err)
	}
	if e.dbCount(t) != 0 || len(e.wgPeers(t)) != 0 {
		t.Fatal("delete incomplete")
	}
	if err := e.svc.Delete(ctx, v.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete: %v", err)
	}
}

func TestRenameAndKind(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	a, _ := e.create(t, "A")
	e.create(t, "B")
	name, kind := "B", "laptop"
	if _, err := e.svc.Update(ctx, a.ID, Update{Name: &name}); !errors.Is(err, ErrNameTaken) {
		t.Errorf("rename to taken name: %v", err)
	}
	name = "Arbeits-Laptop"
	got, err := e.svc.Update(ctx, a.ID, Update{Name: &name, Kind: &kind})
	if err != nil || got.Name != name || got.Kind != kind {
		t.Fatalf("rename failed: %+v %v", got, err)
	}
}

func TestReissue(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	v, oldSetup := e.create(t, "iPhone")
	e.mock.SimulateTraffic(v.PublicKey, 10, 10)

	nv, setup, err := e.svc.Reissue(ctx, v.ID, ModeVPNOnly)
	if err != nil {
		t.Fatal(err)
	}
	if nv.PublicKey == v.PublicKey || nv.IPv4 != v.IPv4 || nv.Mode != ModeVPNOnly {
		t.Fatalf("reissue wrong: old %+v new %+v", v, nv)
	}
	peers := e.wgPeers(t)
	if _, ok := peers[v.PublicKey]; ok {
		t.Error("old key still on wg0")
	}
	if _, ok := peers[nv.PublicKey]; !ok {
		t.Error("new key not on wg0")
	}
	if setup.Config == oldSetup.Config || !strings.Contains(setup.Config, "AllowedIPs = 10.66.0.0/24, fdd2:8840:f04b::/64") {
		t.Error("new config wrong:")
	}
}

func TestReissueOldPeerRemovalFailsThenReconcileCleansUp(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	v, _ := e.create(t, "iPhone")
	// First call (upsert new) succeeds, second (remove old) fails.
	e.mock.FailNext(nil, errBoom)
	nv, _, err := e.svc.Reissue(ctx, v.ID, "")
	if err != nil {
		t.Fatalf("reissue must succeed even if the old peer stays: %v", err)
	}
	old, ok := e.wgPeers(t)[v.PublicKey]
	if !ok || len(old.AllowedIPs) != 0 {
		t.Fatalf("old peer should linger without IPs: %+v", old)
	}
	res, err := e.svc.Reconcile(ctx, false)
	if err != nil || res.Removed != 1 {
		t.Fatalf("reconcile: %+v %v", res, err)
	}
	if _, ok := e.wgPeers(t)[nv.PublicKey]; !ok {
		t.Fatal("reconcile removed the new peer")
	}
}

func TestReconcileAfterInterfaceRestart(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	emergency := emergencyPeer(t)
	_ = e.mock.UpsertPeer(ctx, emergency)
	a, _ := e.create(t, "A")
	b, _ := e.create(t, "B")
	yes := true
	_, _ = e.svc.Update(ctx, b.ID, Update{Paused: &yes})

	// systemctl restart wg-quick@wg0: only wg0.conf peers survive.
	e.mock.Restart(emergency)
	res, err := e.svc.Reconcile(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Added != 1 {
		t.Errorf("want 1 added, got %+v", res)
	}
	peers := e.wgPeers(t)
	if _, ok := peers[a.PublicKey]; !ok {
		t.Error("active device not restored")
	}
	if _, ok := peers[b.PublicKey]; ok {
		t.Error("paused device restored")
	}
	if _, ok := peers[emergency.PublicKey]; !ok {
		t.Fatal("emergency device touched")
	}

	// Nothing to do on the second run.
	res, _ = e.svc.Reconcile(ctx, false)
	if res.Changed() {
		t.Errorf("second reconcile changed things: %+v", res)
	}
	// Force re-applies but must still leave the emergency device alone.
	res, _ = e.svc.Reconcile(ctx, true)
	if res.Updated != 1 || res.Removed != 0 {
		t.Errorf("forced reconcile: %+v", res)
	}
}

func TestReconcileRemovesPausedAndOrphans(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	emergency := emergencyPeer(t)
	_ = e.mock.UpsertPeer(ctx, emergency)
	v, _ := e.create(t, "A")
	yes := true
	_, _ = e.svc.Update(ctx, v.ID, Update{Paused: &yes})

	// Someone re-adds the paused device by hand, plus an unknown peer in
	// the managed range (left over from a crash).
	psk, _ := wg.GeneratePresharedKey()
	_ = e.mock.UpsertPeer(ctx, wg.PeerConfig{PublicKey: v.PublicKey, PresharedKey: psk,
		AllowedIPs: []netip.Prefix{netip.MustParsePrefix("10.66.0.10/32")}})
	orphanKey, _ := wg.GeneratePrivateKey()
	_ = e.mock.UpsertPeer(ctx, wg.PeerConfig{PublicKey: orphanKey.PublicKey(),
		AllowedIPs: []netip.Prefix{netip.MustParsePrefix("10.66.0.77/32")}})

	res, err := e.svc.Reconcile(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Removed != 2 {
		t.Errorf("want 2 removed, got %+v", res)
	}
	peers := e.wgPeers(t)
	if len(peers) != 1 {
		t.Fatalf("want only the emergency device left, got %d peers", len(peers))
	}
	if _, ok := peers[emergency.PublicKey]; !ok {
		t.Fatal("emergency device removed")
	}
}

func TestReconcileFixesWrongAllowedIPs(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	v, _ := e.create(t, "A")
	psk, _ := wg.GeneratePresharedKey()
	_ = e.mock.UpsertPeer(ctx, wg.PeerConfig{PublicKey: v.PublicKey, PresharedKey: psk,
		AllowedIPs: []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")}})
	res, _ := e.svc.Reconcile(ctx, false)
	if res.Updated != 1 {
		t.Fatalf("want 1 updated, got %+v", res)
	}
	p := e.wgPeers(t)[v.PublicKey]
	if !samePrefixes(p.AllowedIPs, e.svc.net.PeerAllowedIPs(10)) {
		t.Errorf("allowed IPs not fixed: %v", p.AllowedIPs)
	}
}

func TestListIncludesManualPeersAndStatus(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_ = e.mock.UpsertPeer(ctx, emergencyPeer(t))
	a, _ := e.create(t, "A")
	e.mock.SimulateTraffic(a.PublicKey, 1, 1) // handshake "now"

	list, err := e.svc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || !list[0].Managed || list[1].Managed {
		t.Fatalf("unexpected list %+v", list)
	}
	if list[0].Status != StatusActive {
		t.Errorf("fresh handshake should be active, got %q", list[0].Status)
	}
	if list[1].Name != "Notfall-Gerät" || list[1].IPv4.String() != "10.66.0.2" {
		t.Errorf("manual peer view %+v", list[1])
	}

	*e.now = e.now.Add(ActiveWindow + time.Second)
	list, _ = e.svc.List(ctx)
	if list[0].Status != StatusIdle {
		t.Errorf("old handshake should be idle, got %q", list[0].Status)
	}
}

func TestManualPeersAreNamedByAddress(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	phone := emergencyPeer(t)
	phone.AllowedIPs = []netip.Prefix{netip.MustParsePrefix("10.66.0.3/32")}
	// Added first, so the kernel order differs from the address order.
	_ = e.mock.UpsertPeer(ctx, phone)
	_ = e.mock.UpsertPeer(ctx, emergencyPeer(t))

	list, err := e.svc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Name != "Notfall-Gerät" || list[0].IPv4.String() != "10.66.0.2" ||
		list[1].Name != "Manuelles Gerät 2" {
		t.Errorf("manual peers %+v", list)
	}
}

func TestFirstManualPeerCanBeNamed(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.svc = New(Options{Store: e.st, WG: e.mock, Network: e.svc.Network(), FirstManualName: "MacBook Air"})
	_ = e.mock.UpsertPeer(ctx, emergencyPeer(t))

	list, err := e.svc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Name != "MacBook Air" {
		t.Errorf("manual peers %+v", list)
	}
}

func TestSecretsNeverLogged(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	v, setup := e.create(t, "iPhone")
	_, setup2, _ := e.svc.Reissue(ctx, v.ID, "")
	e.mock.FailNext(nil, errBoom)
	_, _, _ = e.svc.Reissue(ctx, v.ID, "")
	_, _ = e.svc.Reconcile(ctx, true)
	_ = e.svc.Delete(ctx, v.ID)

	logs := e.logs.String()
	for _, s := range []Setup{setup, setup2} {
		for _, field := range []string{"PrivateKey", "PresharedKey"} {
			if secret := configValue(s.Config, field); strings.Contains(logs, secret) {
				t.Fatalf("%s leaked into logs", field)
			}
		}
	}
	if logs == "" {
		t.Fatal("expected some log output to check")
	}
}

func TestSettingsValidation(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	str := func(s string) *string { return &s }
	intp := func(i int) *int { return &i }
	dns := func(s ...string) *[]string { return &s }

	for _, bad := range []SettingsPatch{
		{Endpoint: str("nur-host")},
		{Endpoint: str("0.0.0.0:51820")},
		{Endpoint: str("vpn.example.org:70000")},
		{Endpoint: str("-bad-.example:51820")},
		{DNS: dns()},
		{DNS: dns("1.1.1.1", "8.8.8.8", "9.9.9.9", "1.0.0.1")},
		{DNS: dns("dns.google")},
		{MTU: intp(9000)},
		{Theme: str("neon")},
	} {
		var fe *FieldError
		if _, err := e.svc.SaveSettings(ctx, bad); !errors.As(err, &fe) {
			t.Errorf("%+v accepted (err=%v)", bad, err)
		}
	}

	got, err := e.svc.SaveSettings(ctx, SettingsPatch{
		Endpoint: str(" VPN.Example.org:51820 "), DNS: dns("10.66.0.1", "fdd2:8840:f04b::1"),
		MTU: intp(1380), Theme: str("dark"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Endpoint != "vpn.example.org:51820" || got.MTU != 1380 || got.Theme != "dark" || len(got.DNS) != 2 {
		t.Errorf("settings not saved: %+v", got)
	}
	_, setup := e.create(t, "x")
	if !strings.Contains(setup.Config, "MTU = 1380") || !strings.Contains(setup.Config, "Endpoint = vpn.example.org:51820") {
		t.Error("settings not used in config:")
	}
	ipv6, _ := e.svc.SaveSettings(ctx, SettingsPatch{Endpoint: str("[2001:db8::1]:51820")})
	if ipv6.Endpoint != "[2001:db8::1]:51820" {
		t.Errorf("ipv6 endpoint: %q", ipv6.Endpoint)
	}
}

// configValue extracts "Key = value" from a wg-quick config.
func configValue(cfg, key string) string {
	for line := range strings.SplitSeq(cfg, "\n") {
		if k, v, ok := strings.Cut(line, " = "); ok && k == key {
			return v
		}
	}
	return "\x00missing"
}

func TestReissueResetsPersistedAndPendingHandshake(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	c := stats.New(e.st, e.mock, func() time.Time { return *e.now }, nil)
	e.svc.SetRates(c)
	v, _ := e.create(t, "Mac")
	sample := func(k wg.Key, n int64) {
		e.mock.SimulateTraffic(k, n, n)
		if err := c.Sample(ctx); err != nil {
			t.Fatal(err)
		}
	}
	flush := func() {
		if err := c.Flush(ctx); err != nil {
			t.Fatal(err)
		}
	}
	sample(v.PublicKey, 100)
	flush()
	sample(v.PublicKey, 20)
	next, _, err := e.svc.Reissue(ctx, v.ID, ModeFull)
	if err != nil || next.Status != StatusNever || !next.LastHandshakeAt.IsZero() {
		t.Fatal("new peer inherited handshake")
	}
	flush()
	got, err := e.svc.Get(ctx, v.ID)
	if err != nil || got.Status != StatusNever || !got.LastHandshakeAt.IsZero() {
		t.Fatal("flush restored previous handshake")
	}
	sample(next.PublicKey, 200)
	flush()
	totals, err := store.TrafficTotals(ctx, e.st.DB)
	if err != nil || totals[v.ID].Rx != 320 {
		t.Fatal("counter baseline survived replacement or pending traffic was lost")
	}
}
