package main

import (
	"context"
	"math/rand/v2"
	"net/netip"
	"time"

	"schleuse/internal/wg"
)

// seedMock adds a fake emergency device (-demo), to see how unmanaged peers
// look in the panel.
func seedMock(ctx context.Context, m *wg.Mock) error {
	priv, err := wg.GeneratePrivateKey()
	if err != nil {
		return err
	}
	psk, err := wg.GeneratePresharedKey()
	if err != nil {
		return err
	}
	return m.UpsertPeer(ctx, wg.PeerConfig{
		PublicKey:    priv.PublicKey(),
		PresharedKey: psk,
		AllowedIPs: []netip.Prefix{
			netip.MustParsePrefix("10.66.0.2/32"),
		},
	})
}

// simulateTraffic makes every mock peer "talk" every two seconds, so live
// values move in the dev panel.
func simulateTraffic(ctx context.Context, m *wg.Mock) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			d, err := m.Device(ctx)
			if err != nil {
				return
			}
			for _, p := range d.Peers {
				// Not security relevant: fake traffic numbers.
				rx := rand.Int64N(40_000)        //nolint:gosec
				tx := rand.Int64N(400_000) + 1e3 //nolint:gosec
				m.SimulateTraffic(p.PublicKey, rx, tx)
			}
		}
	}
}
