package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// ErrAdminExists is returned when an admin account already exists.
var ErrAdminExists = errors.New("admin already exists")

// AdminPasswordHash returns the stored hash or ErrNotFound.
func AdminPasswordHash(ctx context.Context, q DBTX) (string, error) {
	var h string
	err := q.QueryRowContext(ctx, `SELECT password_hash FROM admin WHERE id = 1`).Scan(&h)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return h, err
}

// CreateAdmin stores the first admin account.
func CreateAdmin(ctx context.Context, q DBTX, hash string, now time.Time) error {
	_, err := q.ExecContext(ctx,
		`INSERT INTO admin (id, password_hash, created_at, updated_at) VALUES (1, ?, ?, ?)`,
		hash, now.Unix(), now.Unix())
	if err != nil && strings.Contains(err.Error(), "constraint failed") {
		return ErrAdminExists
	}
	return err
}

// SetAdminPassword replaces the hash of the existing admin.
func SetAdminPassword(ctx context.Context, q DBTX, hash string, now time.Time) error {
	res, err := q.ExecContext(ctx,
		`UPDATE admin SET password_hash = ?, updated_at = ? WHERE id = 1`, hash, now.Unix())
	if err != nil {
		return err
	}
	return expectOne(res)
}

// Session is one row of the sessions table.
type Session struct {
	TokenHash  []byte
	CSRFToken  string
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
}

// InsertSession stores a new session.
func InsertSession(ctx context.Context, q DBTX, s Session) error {
	_, err := q.ExecContext(ctx, `INSERT INTO sessions
		(token_hash, csrf_token, created_at, last_seen_at, expires_at) VALUES (?, ?, ?, ?, ?)`,
		s.TokenHash, s.CSRFToken, s.CreatedAt.Unix(), s.LastSeenAt.Unix(), s.ExpiresAt.Unix())
	return err
}

// GetSession returns a session by token hash or ErrNotFound. Expiry is not
// checked here.
func GetSession(ctx context.Context, q DBTX, tokenHash []byte) (Session, error) {
	var (
		s                     Session
		created, seen, expiry int64
	)
	err := q.QueryRowContext(ctx, `SELECT token_hash, csrf_token, created_at, last_seen_at, expires_at
		FROM sessions WHERE token_hash = ?`, tokenHash).
		Scan(&s.TokenHash, &s.CSRFToken, &created, &seen, &expiry)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrNotFound
	}
	if err != nil {
		return Session{}, err
	}
	s.CreatedAt = time.Unix(created, 0).UTC()
	s.LastSeenAt = time.Unix(seen, 0).UTC()
	s.ExpiresAt = time.Unix(expiry, 0).UTC()
	return s, nil
}

// TouchSession updates last-seen and expiry.
func TouchSession(ctx context.Context, q DBTX, tokenHash []byte, seen, expires time.Time) error {
	_, err := q.ExecContext(ctx, `UPDATE sessions SET last_seen_at = ?, expires_at = ? WHERE token_hash = ?`,
		seen.Unix(), expires.Unix(), tokenHash)
	return err
}

// DeleteSession removes one session.
func DeleteSession(ctx context.Context, q DBTX, tokenHash []byte) error {
	_, err := q.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	return err
}

// DeleteSessionsExcept removes all sessions but keep (nil = all).
func DeleteSessionsExcept(ctx context.Context, q DBTX, keep []byte) error {
	if keep == nil {
		_, err := q.ExecContext(ctx, `DELETE FROM sessions`)
		return err
	}
	_, err := q.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash <> ?`, keep)
	return err
}

// DeleteExpiredSessions removes sessions that expired before now.
func DeleteExpiredSessions(ctx context.Context, q DBTX, now time.Time) error {
	_, err := q.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, now.Unix())
	return err
}
