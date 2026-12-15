package wg

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"
)

func newTestMock(t *testing.T) (*Mock, *time.Time) {
	t.Helper()
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	m, err := NewMock("wg0", 51820, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	return m, &now
}

func peerConfig(t *testing.T, ip string) PeerConfig {
	t.Helper()
	priv, err := GeneratePrivateKey()
	if err != nil {
		t.Fatal(err)
	}
	psk, err := GeneratePresharedKey()
	if err != nil {
		t.Fatal(err)
	}
	return PeerConfig{
		PublicKey:    priv.PublicKey(),
		PresharedKey: psk,
		AllowedIPs:   []netip.Prefix{netip.MustParsePrefix(ip)},
	}
}

func TestMockUpsertRemove(t *testing.T) {
	ctx := context.Background()
	m, _ := newTestMock(t)
	a := peerConfig(t, "10.66.0.10/32")
	b := peerConfig(t, "10.66.0.11/32")

	for _, p := range []PeerConfig{a, b} {
		if err := m.UpsertPeer(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	d, err := m.Device(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Peers) != 2 {
		t.Fatalf("want 2 peers, got %d", len(d.Peers))
	}
	if !d.Peers[0].HasPresharedKey {
		t.Error("preshared key flag not set")
	}

	if err := m.RemovePeer(ctx, a.PublicKey); err != nil {
		t.Fatal(err)
	}
	if err := m.RemovePeer(ctx, a.PublicKey); err != nil {
		t.Fatalf("removing a missing peer must not fail: %v", err)
	}
	d, _ = m.Device(ctx)
	if len(d.Peers) != 1 || d.Peers[0].PublicKey != b.PublicKey {
		t.Fatalf("unexpected peers after remove: %+v", d.Peers)
	}
}

func TestMockUpsertKeepsCounters(t *testing.T) {
	ctx := context.Background()
	m, now := newTestMock(t)
	p := peerConfig(t, "10.66.0.10/32")
	_ = m.UpsertPeer(ctx, p)
	m.SimulateTraffic(p.PublicKey, 100, 200)

	p.AllowedIPs = []netip.Prefix{netip.MustParsePrefix("10.66.0.12/32")}
	if err := m.UpsertPeer(ctx, p); err != nil {
		t.Fatal(err)
	}
	d, _ := m.Device(ctx)
	got := d.Peers[0]
	if got.ReceiveBytes != 100 || got.TransmitBytes != 200 {
		t.Errorf("counters lost on update: rx=%d tx=%d", got.ReceiveBytes, got.TransmitBytes)
	}
	if !got.LastHandshake.Equal(*now) {
		t.Errorf("handshake = %v, want %v", got.LastHandshake, *now)
	}
	if got.AllowedIPs[0].String() != "10.66.0.12/32" {
		t.Errorf("allowed IPs not replaced: %v", got.AllowedIPs)
	}
}

func TestMockDeviceIsACopy(t *testing.T) {
	ctx := context.Background()
	m, _ := newTestMock(t)
	_ = m.UpsertPeer(ctx, peerConfig(t, "10.66.0.10/32"))
	d, _ := m.Device(ctx)
	d.Peers[0].AllowedIPs[0] = netip.MustParsePrefix("0.0.0.0/0")
	d2, _ := m.Device(ctx)
	if d2.Peers[0].AllowedIPs[0].String() != "10.66.0.10/32" {
		t.Fatal("caller could modify mock state through the snapshot")
	}
}

func TestMockRestartResetsCounters(t *testing.T) {
	ctx := context.Background()
	m, _ := newTestMock(t)
	emergency := peerConfig(t, "10.66.0.2/32")
	managed := peerConfig(t, "10.66.0.10/32")
	_ = m.UpsertPeer(ctx, emergency)
	_ = m.UpsertPeer(ctx, managed)
	m.SimulateTraffic(emergency.PublicKey, 5, 5)

	m.Restart(emergency)
	d, _ := m.Device(ctx)
	if len(d.Peers) != 1 || d.Peers[0].PublicKey != emergency.PublicKey {
		t.Fatalf("restart should keep only the static peer, got %+v", d.Peers)
	}
	if d.Peers[0].ReceiveBytes != 0 || !d.Peers[0].LastHandshake.IsZero() {
		t.Error("restart must reset counters and handshake")
	}
}

func TestMockClosed(t *testing.T) {
	m, _ := newTestMock(t)
	_ = m.Close()
	if _, err := m.Device(context.Background()); !errors.Is(err, ErrDeviceNotFound) {
		t.Fatalf("want ErrDeviceNotFound, got %v", err)
	}
}

func TestPrefixRoundTrip(t *testing.T) {
	in := []netip.Prefix{
		netip.MustParsePrefix("10.66.0.10/32"),
		netip.MustParsePrefix("fd12:3456:789a:1::10/128"),
		netip.MustParsePrefix("0.0.0.0/0"),
		netip.MustParsePrefix("::/0"),
	}
	out := toPrefixes(toIPNets(in))
	if len(out) != len(in) {
		t.Fatalf("len %d != %d", len(out), len(in))
	}
	for i := range in {
		if out[i] != in[i] {
			t.Errorf("%d: got %v want %v", i, out[i], in[i])
		}
	}
}
