package stats

import (
	"context"
	"math"
	"net/netip"
	"path/filepath"
	"testing"
	"time"

	"schleuse/internal/store"
	"schleuse/internal/wg"
)

type env struct {
	c    *Collector
	m    *wg.Mock
	st   *store.Store
	now  *time.Time
	dev  store.Device
	key  wg.Key
	path string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "t.db")
	st, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	m, _ := wg.NewMock("wg0", 51820, clock)

	priv, _ := wg.GeneratePrivateKey()
	psk, _ := wg.GeneratePresharedKey()
	d, err := store.InsertDevice(ctx, st.DB, store.Device{
		Name: "iPhone", Kind: "phone", Mode: "full", Host: 10,
		PublicKey: priv.PublicKey().String(), PresharedKey: psk.String(),
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	_ = m.UpsertPeer(ctx, wg.PeerConfig{PublicKey: priv.PublicKey(), PresharedKey: psk,
		AllowedIPs: []netip.Prefix{netip.MustParsePrefix("10.66.0.10/32")}})
	return &env{c: New(st, m, clock, nil), m: m, st: st, now: &now, dev: d, key: priv.PublicKey(), path: path}
}

func (e *env) tick(t *testing.T, d time.Duration, rx, tx int64) {
	t.Helper()
	*e.now = e.now.Add(d)
	e.m.SimulateTraffic(e.key, rx, tx)
	if err := e.c.Sample(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func (e *env) totals(t *testing.T) store.Counters {
	t.Helper()
	tot, err := store.TrafficTotals(context.Background(), e.st.DB)
	if err != nil {
		t.Fatal(err)
	}
	return tot[e.dev.ID]
}

func TestDelta(t *testing.T) {
	if delta(150, 100) != 50 || delta(100, 100) != 0 || delta(30, 100) != 30 {
		t.Fatal("delta rule broken")
	}
}

func TestRatesAndPersistedTotals(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.tick(t, 0, 1000, 2000) // first sample: baseline 0 → counts all
	e.tick(t, 2*time.Second, 400, 800)

	rx, tx := e.c.Rates(e.key)
	if math.Abs(rx-200) > 0.01 || math.Abs(tx-400) > 0.01 {
		t.Errorf("rates rx=%v tx=%v, want 200/400", rx, tx)
	}
	if err := e.c.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	if got := e.totals(t); got.Rx != 1400 || got.Tx != 2800 {
		t.Errorf("totals %+v, want 1400/2800", got)
	}
	d, _ := store.GetDevice(ctx, e.st.DB, e.dev.ID)
	if !d.LastHandshakeAt.Equal(e.now.Truncate(time.Second)) {
		t.Errorf("handshake not persisted: %v", d.LastHandshakeAt)
	}
	// Flushing again must not double count.
	_ = e.c.Flush(ctx)
	if got := e.totals(t); got.Rx != 1400 {
		t.Errorf("double counted: %+v", got)
	}
}

func TestInterfaceRestartResetsCounters(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.tick(t, 0, 5000, 5000)
	_ = e.c.Flush(ctx)

	// wg0 restarted: peer re-added (as reconcile would), counters at zero.
	e.m.Restart(wg.PeerConfig{PublicKey: e.key, AllowedIPs: []netip.Prefix{netip.MustParsePrefix("10.66.0.10/32")}})
	e.tick(t, 2*time.Second, 300, 100)
	_ = e.c.Flush(ctx)

	if got := e.totals(t); got.Rx != 5300 || got.Tx != 5100 {
		t.Errorf("totals after reset %+v, want 5300/5100", got)
	}
	rx, _ := e.c.Rates(e.key)
	if rx < 0 {
		t.Error("negative rate after reset")
	}
}

func TestCollectorRestartUsesStoredBaseline(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.tick(t, 0, 1000, 1000)
	_ = e.c.Flush(ctx)

	// Schleuse restarts, wg0 keeps running and counting.
	e.c = New(e.st, e.m, func() time.Time { return *e.now }, nil)
	e.tick(t, time.Minute, 500, 0)
	_ = e.c.Flush(ctx)

	if got := e.totals(t); got.Rx != 1500 {
		t.Errorf("after process restart rx=%d, want 1500 (no double count, no loss)", got.Rx)
	}
}

func TestManualPeersGetRatesButNoHistory(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	priv, _ := wg.GeneratePrivateKey()
	manual := priv.PublicKey()
	_ = e.m.UpsertPeer(ctx, wg.PeerConfig{PublicKey: manual, AllowedIPs: []netip.Prefix{netip.MustParsePrefix("10.66.0.2/32")}})
	e.m.SimulateTraffic(manual, 100, 100)
	_ = e.c.Sample(ctx)
	*e.now = e.now.Add(time.Second)
	e.m.SimulateTraffic(manual, 100, 100)
	_ = e.c.Sample(ctx)
	if rx, _ := e.c.Rates(manual); rx != 100 {
		t.Errorf("manual peer rate %v, want 100", rx)
	}
	_ = e.c.Flush(ctx)
	var n int
	_ = e.st.DB.QueryRow(`SELECT count(*) FROM traffic_hourly`).Scan(&n)
	if n != 0 {
		t.Errorf("manual peer traffic was stored (%d rows)", n)
	}
}

func TestDeletedDeviceDoesNotBreakFlush(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.tick(t, 0, 100, 100)
	if err := store.DeleteDevice(ctx, e.st.DB, e.dev.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.c.Flush(ctx); err != nil {
		t.Fatalf("flush after delete: %v", err)
	}
}

func TestPrune(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	old := e.now.Add(-40 * 24 * time.Hour).Truncate(time.Hour)
	_ = store.AddTraffic(ctx, e.st.DB, e.dev.ID, old, store.Counters{Rx: 1})
	_ = e.c.Flush(ctx)
	var n int
	_ = e.st.DB.QueryRow(`SELECT count(*) FROM traffic_hourly`).Scan(&n)
	if n != 0 {
		t.Errorf("old rows not pruned: %d", n)
	}

	// Within the same hour, an idle flush skips pruning (and writing).
	_ = store.AddTraffic(ctx, e.st.DB, e.dev.ID, old, store.Counters{Rx: 1})
	*e.now = e.now.Add(10 * time.Second)
	if err := e.c.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	_ = e.st.DB.QueryRow(`SELECT count(*) FROM traffic_hourly`).Scan(&n)
	if n != 1 {
		t.Errorf("idle flush pruned before hourly interval: %d", n)
	}

	// After an hour, pruning runs again.
	*e.now = e.now.Add(time.Hour)
	if err := e.c.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	_ = e.st.DB.QueryRow(`SELECT count(*) FROM traffic_hourly`).Scan(&n)
	if n != 0 {
		t.Errorf("old rows not pruned after an hour: %d", n)
	}
}

func TestTrafficSeries(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip("no tzdata")
	}
	// now = 2026-12-15 12:00 UTC = 13:00 Berlin.
	add := func(at time.Time, rx int64) {
		if err := store.AddTraffic(ctx, e.st.DB, e.dev.ID, at.Truncate(time.Hour), store.Counters{Rx: rx}); err != nil {
			t.Fatal(err)
		}
	}
	add(*e.now, 10)                                         // current hour
	add(e.now.Add(-23*time.Hour), 20)                       // oldest hour in 24h
	add(e.now.Add(-24*time.Hour), 999)                      // just outside 24h
	add(time.Date(2026, 12, 14, 23, 30, 0, 0, time.UTC), 5) // 00:30 Berlin on the 15th

	s, err := Traffic(ctx, e.st.DB, Range24h, 0, *e.now, berlin)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Points) != 24 || s.Bucket != "hour" {
		t.Fatalf("24h: %d points, bucket %s", len(s.Points), s.Bucket)
	}
	if s.Points[23].Rx != 10 || s.Points[0].Rx != 20 {
		t.Errorf("24h edges: first=%d last=%d", s.Points[0].Rx, s.Points[23].Rx)
	}
	var sum int64
	for _, p := range s.Points {
		sum += p.Rx
	}
	if sum != 35 {
		t.Errorf("24h sum %d, want 35 (999 is outside)", sum)
	}

	s, _ = Traffic(ctx, e.st.DB, Range7d, 0, *e.now, berlin)
	if len(s.Points) != 7 || s.Bucket != "day" {
		t.Fatalf("7d: %d points", len(s.Points))
	}
	today := s.Points[6]
	if today.T.Day() != 15 || today.Rx != 15 { // 10 + 5 (00:30 Berlin)
		t.Errorf("today %v rx=%d, want 15th with 15", today.T, today.Rx)
	}

	s, _ = Traffic(ctx, e.st.DB, Range30d, e.dev.ID+1, *e.now, berlin)
	if len(s.Points) != 30 {
		t.Fatalf("30d: %d points", len(s.Points))
	}
	for _, p := range s.Points {
		if p.Rx != 0 {
			t.Fatal("filter by other device returned data")
		}
	}
	if _, err := Traffic(ctx, e.st.DB, "1y", 0, *e.now, berlin); err == nil {
		t.Error("unknown range accepted")
	}
}
