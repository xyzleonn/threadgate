package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Sentinel errors returned by the query helpers.
var (
	ErrNotFound  = errors.New("not found")
	ErrNameTaken = errors.New("device name taken")
	ErrHostTaken = errors.New("device host taken")
	ErrKeyTaken  = errors.New("device public key taken")
)

// DBTX is satisfied by *sql.DB and *sql.Tx, so helpers work in and out of
// transactions.
type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Tx runs fn in a write transaction (BEGIN IMMEDIATE). fn must only use the
// given tx: the pool has a single connection, so touching s.DB inside fn
// would deadlock.
func (s *Store) Tx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// Device is one row of the devices table.
type Device struct {
	ID              int64
	Name            string
	Kind            string
	Mode            string
	Host            int
	PublicKey       string
	PresharedKey    string
	Paused          bool
	LastHandshakeAt time.Time // zero if never
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

const deviceColumns = `id, name, kind, mode, host, public_key, preshared_key, paused,
	last_handshake_at, created_at, updated_at`

func scanDevice(row interface{ Scan(...any) error }) (Device, error) {
	var (
		d                Device
		hs               sql.NullInt64
		created, updated int64
	)
	err := row.Scan(&d.ID, &d.Name, &d.Kind, &d.Mode, &d.Host, &d.PublicKey, &d.PresharedKey,
		&d.Paused, &hs, &created, &updated)
	if err != nil {
		return Device{}, err
	}
	if hs.Valid {
		d.LastHandshakeAt = time.Unix(hs.Int64, 0).UTC()
	}
	d.CreatedAt = time.Unix(created, 0).UTC()
	d.UpdatedAt = time.Unix(updated, 0).UTC()
	return d, nil
}

// ListDevices returns all devices ordered by host.
func ListDevices(ctx context.Context, q DBTX) ([]Device, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+deviceColumns+` FROM devices ORDER BY host`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Device
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// GetDevice returns one device or ErrNotFound.
func GetDevice(ctx context.Context, q DBTX, id int64) (Device, error) {
	d, err := scanDevice(q.QueryRowContext(ctx, `SELECT `+deviceColumns+` FROM devices WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Device{}, ErrNotFound
	}
	return d, err
}

// UsedHosts returns the set of host numbers already assigned.
func UsedHosts(ctx context.Context, q DBTX) (map[int]bool, error) {
	rows, err := q.QueryContext(ctx, `SELECT host FROM devices`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	used := map[int]bool{}
	for rows.Next() {
		var h int
		if err := rows.Scan(&h); err != nil {
			return nil, err
		}
		used[h] = true
	}
	return used, rows.Err()
}

// InsertDevice inserts d and returns it with ID and timestamps set.
func InsertDevice(ctx context.Context, q DBTX, d Device, now time.Time) (Device, error) {
	ts := now.Unix()
	res, err := q.ExecContext(ctx, `INSERT INTO devices
		(name, kind, mode, host, public_key, preshared_key, paused, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		d.Name, d.Kind, d.Mode, d.Host, d.PublicKey, d.PresharedKey, d.Paused, ts, ts)
	if err != nil {
		return Device{}, mapConstraint(err)
	}
	d.ID, err = res.LastInsertId()
	if err != nil {
		return Device{}, err
	}
	d.CreatedAt = time.Unix(ts, 0).UTC()
	d.UpdatedAt = d.CreatedAt
	return d, nil
}

// UpdateDevice writes the mutable fields of d (name, kind, mode, keys,
// paused). A new public key invalidates the last handshake.
func UpdateDevice(ctx context.Context, q DBTX, d Device, now time.Time) error {
	res, err := q.ExecContext(ctx, `UPDATE devices SET
		last_handshake_at = CASE WHEN public_key = ? THEN last_handshake_at ELSE NULL END,
		name = ?, kind = ?, mode = ?, public_key = ?, preshared_key = ?, paused = ?, updated_at = ?
		WHERE id = ?`,
		d.PublicKey, d.Name, d.Kind, d.Mode, d.PublicKey, d.PresharedKey, d.Paused, now.Unix(), d.ID)
	if err != nil {
		return mapConstraint(err)
	}
	return expectOne(res)
}

// DeleteDevice deletes a device; traffic rows go with it (ON DELETE CASCADE).
func DeleteDevice(ctx context.Context, q DBTX, id int64) error {
	res, err := q.ExecContext(ctx, `DELETE FROM devices WHERE id = ?`, id)
	if err != nil {
		return err
	}
	return expectOne(res)
}

func expectOne(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// mapConstraint turns SQLite UNIQUE violations into sentinel errors.
// The driver reports them as "UNIQUE constraint failed: table.column".
func mapConstraint(err error) error {
	msg := err.Error()
	if !strings.Contains(msg, "UNIQUE constraint failed") {
		return err
	}
	switch {
	case strings.Contains(msg, "devices.name"):
		return ErrNameTaken
	case strings.Contains(msg, "devices.host"):
		return ErrHostTaken
	case strings.Contains(msg, "devices.public_key"):
		return ErrKeyTaken
	}
	return err
}
