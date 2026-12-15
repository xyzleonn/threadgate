package peers

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"time"

	"schleuse/internal/store"
	"schleuse/internal/wg"
)

// ReconcileResult counts what a reconcile changed.
type ReconcileResult struct {
	Added, Updated, Removed int
}

// Changed reports whether anything was changed.
func (r ReconcileResult) Changed() bool { return r.Added+r.Updated+r.Removed > 0 }

// Reconcile makes wg0 match the database (D-05):
//
//   - every non-paused device is on wg0 with the right AllowedIPs and PSK
//   - paused devices are not on wg0
//   - orphans are removed: peers not in the database that hold an address
//     from the managed range (.10–.254) or no address at all; they are
//     left over from a failed reissue or delete
//   - everything else (manual peers in .2–.9, e.g. the emergency device)
//     is never touched
//
// force re-applies every peer even if it looks right; used at startup,
// because the kernel does not tell us whether the PSK matches.
func (s *Service) Reconcile(ctx context.Context, force bool) (ReconcileResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var res ReconcileResult
	rows, err := store.ListDevices(ctx, s.st.DB)
	if err != nil {
		return res, err
	}
	dev, err := s.wg.Device(ctx)
	if err != nil {
		return res, errors.Join(ErrWireGuardDown, err)
	}

	type want struct {
		psk  wg.Key
		host int
	}
	desired := map[wg.Key]want{}
	paused := map[wg.Key]bool{}
	for _, r := range rows {
		key, psk, err := rowKeys(r)
		if err != nil {
			s.log.Error("device has a broken key in the database", "device", r.ID)
			continue
		}
		if r.Paused {
			paused[key] = true
		} else {
			desired[key] = want{psk: psk, host: r.Host}
		}
	}

	var errs []error
	seen := map[wg.Key]bool{}
	for _, p := range dev.Peers {
		if w, ok := desired[p.PublicKey]; ok {
			seen[p.PublicKey] = true
			wantIPs := s.net.PeerAllowedIPs(w.host)
			if force || !p.HasPresharedKey || !samePrefixes(p.AllowedIPs, wantIPs) {
				if err := s.upsert(ctx, p.PublicKey, w.psk, w.host); err != nil {
					errs = append(errs, err)
				} else {
					res.Updated++
				}
			}
			continue
		}
		if paused[p.PublicKey] || s.isOrphan(p) {
			if err := s.remove(ctx, p.PublicKey); err != nil {
				errs = append(errs, err)
			} else {
				res.Removed++
				if !paused[p.PublicKey] {
					s.log.Warn("removed orphaned peer from wg0", "key", shortKey(p.PublicKey))
				}
			}
		}
	}
	for key, w := range desired {
		if seen[key] {
			continue
		}
		if err := s.upsert(ctx, key, w.psk, w.host); err != nil {
			errs = append(errs, err)
		} else {
			res.Added++
		}
	}
	if res.Changed() {
		s.log.Info("reconciled wg0 with database", "added", res.Added, "updated", res.Updated, "removed", res.Removed)
	}
	return res, errors.Join(errs...)
}

// RunReconcile reconciles once with force, then every interval until ctx
// ends. Errors are logged, not fatal: existing tunnels keep working.
func (s *Service) RunReconcile(ctx context.Context, interval time.Duration) {
	if _, err := s.Reconcile(ctx, true); err != nil {
		s.log.Error("initial reconcile failed", "err", err)
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if _, err := s.Reconcile(ctx, false); err != nil && ctx.Err() == nil {
				s.log.Error("reconcile failed", "err", err)
			}
		}
	}
}

// isOrphan: a peer not in the database is ours (and stale) if it has no
// addresses at all or any IPv4 address in the managed host range.
func (s *Service) isOrphan(p wg.Peer) bool {
	if len(p.AllowedIPs) == 0 {
		return true
	}
	for _, a := range p.AllowedIPs {
		if a.Addr().Is4() && a.Bits() == 32 {
			if h, ok := s.net.HostOf(a.Addr()); ok && h >= MinHost {
				return true
			}
		}
	}
	return false
}

func samePrefixes(a, b []netip.Prefix) bool {
	if len(a) != len(b) {
		return false
	}
	for _, p := range b {
		if !slices.Contains(a, p) {
			return false
		}
	}
	return true
}

// shortKey is enough to recognise a public key in logs.
func shortKey(k wg.Key) string { return k.String()[:8] + "…" }
