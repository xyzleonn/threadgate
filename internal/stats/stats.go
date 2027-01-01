// Package stats turns cumulative WireGuard counters into live rates and
// hourly traffic per device (D-06).
package stats

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"sync"
	"time"

	"schleuse/internal/store"
	"schleuse/internal/wg"
)

// Retention of hourly traffic rows.
const Retention = 31 * 24 * time.Hour

// Collector samples wg0 every few seconds, keeps live rates in memory and
// writes aggregated deltas to SQLite periodically.
type Collector struct {
	st  *store.Store
	wg  wg.Interface
	now func() time.Time
	log *slog.Logger

	cycle sync.Mutex // exclude samples and flushes during a peer replacement
	mu    sync.Mutex
	// per public key, for live rates (also manual peers)
	last  map[wg.Key]sample
	rates map[wg.Key]rate
	// per device, for persisted deltas
	baseline      map[int64]store.Counters
	dirtyBaseline map[int64]bool
	loaded        bool
	pending       map[int64]map[int64]store.Counters // device → hour start → bytes
	handshake     map[int64]time.Time
	lastPrune     time.Time
}

type sample struct {
	at     time.Time
	rx, tx int64
}

type rate struct{ rx, tx float64 }

// New returns a collector. now may be nil.
func New(st *store.Store, w wg.Interface, now func() time.Time, log *slog.Logger) *Collector {
	if now == nil {
		now = time.Now
	}
	if log == nil {
		log = slog.Default()
	}
	return &Collector{
		st: st, wg: w, now: now, log: log,
		last:          map[wg.Key]sample{},
		rates:         map[wg.Key]rate{},
		dirtyBaseline: map[int64]bool{},
		pending:       map[int64]map[int64]store.Counters{},
		handshake:     map[int64]time.Time{},
	}
}

// Rates returns the live transfer rates of a peer in bytes per second:
// rx = received by the server (the device's upload), tx = its download.
func (c *Collector) Rates(key wg.Key) (rx, tx float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r := c.rates[key]
	return r.rx, r.tx
}

// TotalRates sums the live rates of all peers.
func (c *Collector) TotalRates() (rx, tx float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, r := range c.rates {
		rx += r.rx
		tx += r.tx
	}
	return rx, tx
}

// delta returns how many bytes were added since prev. If the counter went
// down, the peer or the interface was re-created and counting restarted
// at zero, so everything counted so far is new.
func delta(cur, prev int64) int64 {
	if cur >= prev {
		return cur - prev
	}
	return cur
}

// Sample reads wg0 once and updates rates and pending deltas.
func (c *Collector) Sample(ctx context.Context) error {
	c.cycle.Lock()
	defer c.cycle.Unlock()
	dev, err := c.wg.Device(ctx)
	if err != nil {
		c.mu.Lock()
		clear(c.rates) // no data is better than stale data
		c.mu.Unlock()
		return err
	}
	devices, err := store.ListDevices(ctx, c.st.DB)
	if err != nil {
		return err
	}
	byKey := map[wg.Key]int64{}
	for _, d := range devices {
		if k, err := wg.ParseKey(d.PublicKey); err == nil {
			byKey[k] = d.ID
		}
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.loaded {
		base, err := store.CounterStates(ctx, c.st.DB)
		if err != nil {
			return err
		}
		c.baseline, c.loaded = base, true
	}

	now := c.now()
	hour := now.Truncate(time.Hour).Unix()
	present := map[wg.Key]bool{}
	for _, p := range dev.Peers {
		present[p.PublicKey] = true

		// Live rate from the previous sample of this key.
		if prev, ok := c.last[p.PublicKey]; ok {
			if dt := now.Sub(prev.at).Seconds(); dt > 0 {
				c.rates[p.PublicKey] = rate{
					rx: float64(delta(p.ReceiveBytes, prev.rx)) / dt,
					tx: float64(delta(p.TransmitBytes, prev.tx)) / dt,
				}
			}
		}
		c.last[p.PublicKey] = sample{at: now, rx: p.ReceiveBytes, tx: p.TransmitBytes}

		// Persisted traffic, managed devices only. The baseline is per
		// device, so a reissue (new key, counters from zero) is handled
		// by the reset rule in delta().
		id, ok := byKey[p.PublicKey]
		if !ok {
			continue
		}
		base, existed := c.baseline[id]
		nextBase := store.Counters{Rx: p.ReceiveBytes, Tx: p.TransmitBytes}
		d := store.Counters{Rx: delta(p.ReceiveBytes, base.Rx), Tx: delta(p.TransmitBytes, base.Tx)}
		if !existed || nextBase != base {
			c.baseline[id] = nextBase
			c.dirtyBaseline[id] = true
		}
		if d.Rx > 0 || d.Tx > 0 {
			if c.pending[id] == nil {
				c.pending[id] = map[int64]store.Counters{}
			}
			cur := c.pending[id][hour]
			c.pending[id][hour] = store.Counters{Rx: cur.Rx + d.Rx, Tx: cur.Tx + d.Tx}
		}
		if p.LastHandshake.After(c.handshake[id]) {
			c.handshake[id] = p.LastHandshake
		}
	}
	for k := range c.last {
		if !present[k] {
			delete(c.last, k)
			delete(c.rates, k)
		}
	}
	return nil
}

// Flush writes pending traffic, counter baselines and handshakes to the
// database and prunes old rows periodically. When nothing changed and no
// prune is due, it avoids opening a write transaction. On error, pending
// data is kept for the next try.
func (c *Collector) Flush(ctx context.Context) error {
	c.cycle.Lock()
	defer c.cycle.Unlock()
	now := c.now()

	c.mu.Lock()
	pruneDue := c.lastPrune.IsZero() || now.Sub(c.lastPrune) >= time.Hour
	if len(c.pending) == 0 && len(c.handshake) == 0 && len(c.dirtyBaseline) == 0 && !pruneDue {
		c.mu.Unlock()
		return nil
	}
	pending, handshake := c.pending, c.handshake
	baseline := make(map[int64]store.Counters, len(c.dirtyBaseline))
	for id := range c.dirtyBaseline {
		if v, ok := c.baseline[id]; ok {
			baseline[id] = v
		}
	}
	c.pending = map[int64]map[int64]store.Counters{}
	c.handshake = map[int64]time.Time{}
	c.dirtyBaseline = map[int64]bool{}
	c.mu.Unlock()

	err := c.st.Tx(ctx, func(tx *sql.Tx) error {
		for id, hours := range pending {
			for h, v := range hours {
				if err := store.AddTraffic(ctx, tx, id, time.Unix(h, 0), v); err != nil {
					return err
				}
			}
		}
		for id, b := range baseline {
			if err := store.SaveCounterState(ctx, tx, id, b, now); err != nil {
				return err
			}
		}
		for id, t := range handshake {
			if err := store.SetLastHandshake(ctx, tx, id, t); err != nil {
				return err
			}
		}
		if pruneDue {
			return store.PruneTraffic(ctx, tx, now.Add(-Retention))
		}
		return nil
	})
	if err != nil {
		c.mu.Lock()
		c.mergeBack(pending, handshake, baseline)
		c.mu.Unlock()
		return err
	}
	if pruneDue {
		c.mu.Lock()
		c.lastPrune = now
		c.mu.Unlock()
	}
	return nil
}

func (c *Collector) mergeBack(pending map[int64]map[int64]store.Counters, hs map[int64]time.Time, baseline map[int64]store.Counters) {
	for id, hours := range pending {
		if c.pending[id] == nil {
			c.pending[id] = map[int64]store.Counters{}
		}
		for h, v := range hours {
			cur := c.pending[id][h]
			c.pending[id][h] = store.Counters{Rx: cur.Rx + v.Rx, Tx: cur.Tx + v.Tx}
		}
	}
	for id, t := range hs {
		if t.After(c.handshake[id]) {
			c.handshake[id] = t
		}
	}
	for id := range baseline {
		if _, ok := c.baseline[id]; ok {
			c.dirtyBaseline[id] = true
		}
	}
}

// ReplacePeer keeps pending traffic, but the new peer starts with its
// own counters and no handshake. A failed replacement leaves both intact.
func (c *Collector) ReplacePeer(id int64, replace func() error) error {
	c.cycle.Lock()
	defer c.cycle.Unlock()
	if err := replace(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.baseline, id)
	delete(c.dirtyBaseline, id)
	delete(c.handshake, id)
	return nil
}

// Forget drops the in-memory baseline of a device. Call it after deleting
// a device so its id can be reused safely.
func (c *Collector) Forget(id int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.baseline, id)
	delete(c.dirtyBaseline, id)
	delete(c.pending, id)
	delete(c.handshake, id)
}

// Run samples every sampleEvery and flushes every flushEvery until ctx
// ends, then flushes one last time.
func (c *Collector) Run(ctx context.Context, sampleEvery, flushEvery time.Duration) {
	st := time.NewTicker(sampleEvery)
	ft := time.NewTicker(flushEvery)
	defer st.Stop()
	defer ft.Stop()
	for {
		select {
		case <-ctx.Done():
			final, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			if err := c.Flush(final); err != nil {
				c.log.Error("final traffic flush failed", "err", err)
			}
			cancel()
			return
		case <-st.C:
			if err := c.Sample(ctx); err != nil && ctx.Err() == nil && !errors.Is(err, wg.ErrDeviceNotFound) {
				c.log.Warn("traffic sample failed", "err", err)
			}
		case <-ft.C:
			if err := c.Flush(ctx); err != nil && ctx.Err() == nil {
				c.log.Error("traffic flush failed", "err", err)
			}
		}
	}
}
