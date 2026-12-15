package store

import (
	"context"
	"time"
)

// Counters is a pair of cumulative kernel counters.
type Counters struct {
	Rx, Tx int64
}

// CounterStates returns the last stored kernel counters per device.
func CounterStates(ctx context.Context, q DBTX) (map[int64]Counters, error) {
	rows, err := q.QueryContext(ctx, `SELECT device_id, rx_bytes, tx_bytes FROM counter_state`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[int64]Counters{}
	for rows.Next() {
		var id int64
		var c Counters
		if err := rows.Scan(&id, &c.Rx, &c.Tx); err != nil {
			return nil, err
		}
		out[id] = c
	}
	return out, rows.Err()
}

// SaveCounterState stores the last seen counters of a device. It does
// nothing if the device was deleted in the meantime.
func SaveCounterState(ctx context.Context, q DBTX, deviceID int64, c Counters, now time.Time) error {
	_, err := q.ExecContext(ctx, `INSERT INTO counter_state (device_id, rx_bytes, tx_bytes, updated_at)
		SELECT ?, ?, ?, ? WHERE EXISTS (SELECT 1 FROM devices WHERE id = ?)
		ON CONFLICT (device_id) DO UPDATE SET
			rx_bytes = excluded.rx_bytes, tx_bytes = excluded.tx_bytes, updated_at = excluded.updated_at`,
		deviceID, c.Rx, c.Tx, now.Unix(), deviceID)
	return err
}

// AddTraffic adds bytes to a device's hour bucket. No-op for deleted devices.
func AddTraffic(ctx context.Context, q DBTX, deviceID int64, hourStart time.Time, c Counters) error {
	_, err := q.ExecContext(ctx, `INSERT INTO traffic_hourly (device_id, hour_start, rx_bytes, tx_bytes)
		SELECT ?, ?, ?, ? WHERE EXISTS (SELECT 1 FROM devices WHERE id = ?)
		ON CONFLICT (device_id, hour_start) DO UPDATE SET
			rx_bytes = rx_bytes + excluded.rx_bytes, tx_bytes = tx_bytes + excluded.tx_bytes`,
		deviceID, hourStart.Unix(), c.Rx, c.Tx, deviceID)
	return err
}

// SetLastHandshake moves a device's last handshake forward (never back).
func SetLastHandshake(ctx context.Context, q DBTX, deviceID int64, t time.Time) error {
	_, err := q.ExecContext(ctx, `UPDATE devices
		SET last_handshake_at = max(coalesce(last_handshake_at, 0), ?) WHERE id = ?`,
		t.Unix(), deviceID)
	return err
}

// PruneTraffic deletes hour buckets that start before cutoff.
func PruneTraffic(ctx context.Context, q DBTX, cutoff time.Time) error {
	_, err := q.ExecContext(ctx, `DELETE FROM traffic_hourly WHERE hour_start < ?`, cutoff.Unix())
	return err
}

// TrafficTotals returns all-time (31 days) byte sums per device.
func TrafficTotals(ctx context.Context, q DBTX) (map[int64]Counters, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT device_id, sum(rx_bytes), sum(tx_bytes) FROM traffic_hourly GROUP BY device_id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[int64]Counters{}
	for rows.Next() {
		var id int64
		var c Counters
		if err := rows.Scan(&id, &c.Rx, &c.Tx); err != nil {
			return nil, err
		}
		out[id] = c
	}
	return out, rows.Err()
}

// HourlyTraffic returns per-hour sums in [from, to). deviceID 0 = all.
func HourlyTraffic(ctx context.Context, q DBTX, from, to time.Time, deviceID int64) (map[int64]Counters, error) {
	rows, err := q.QueryContext(ctx, `SELECT hour_start, sum(rx_bytes), sum(tx_bytes)
		FROM traffic_hourly
		WHERE hour_start >= ? AND hour_start < ? AND (? = 0 OR device_id = ?)
		GROUP BY hour_start`, from.Unix(), to.Unix(), deviceID, deviceID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[int64]Counters{}
	for rows.Next() {
		var h int64
		var c Counters
		if err := rows.Scan(&h, &c.Rx, &c.Tx); err != nil {
			return nil, err
		}
		out[h] = c
	}
	return out, rows.Err()
}
