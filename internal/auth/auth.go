// Package auth handles the admin account, login and browser sessions.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"schleuse/internal/store"
)

// Session lifetimes (see docs/data-model.md).
const (
	IdleTimeout     = 12 * time.Hour
	AbsoluteTimeout = 7 * 24 * time.Hour
	touchInterval   = time.Minute // don't write last_seen on every request
)

// Login rate limits.
const (
	limitWindow    = 15 * time.Minute
	limitPerClient = 5
	limitGlobal    = 30
	// passwordChange is the limiter key for changing the password; it is
	// not an IP address, so it cannot collide with a client.
	passwordChange = "password-change"
)

// Errors returned to the API layer.
var (
	ErrNoAdmin         = errors.New("no admin account")
	ErrInvalidPassword = errors.New("invalid password")
	ErrNoSession       = errors.New("no valid session")
)

// RateLimitedError says how long to wait before the next login attempt.
type RateLimitedError struct{ RetryAfter time.Duration }

func (e *RateLimitedError) Error() string {
	return fmt.Sprintf("too many login attempts, retry after %s", e.RetryAfter)
}

// Session is what the API needs to know about a logged-in browser.
type Session struct {
	Token     string // only set right after login; never stored
	TokenHash []byte
	CSRFToken string
	ExpiresAt time.Time
}

// Service implements login and sessions on top of the store.
type Service struct {
	st      *store.Store
	now     func() time.Time
	limit   *limiter
	hashing chan struct{} // caps parallel Argon2 runs (memory!)
	hashFn  func(string) (string, error)
}

// New returns an auth service. now may be nil.
func New(st *store.Store, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{
		st:      st,
		now:     now,
		limit:   newLimiter(limitWindow, limitPerClient, limitGlobal),
		hashing: make(chan struct{}, 2),
		hashFn:  HashPassword,
	}
}

func (s *Service) hash(ctx context.Context, pw string) (string, error) {
	if err := s.acquire(ctx); err != nil {
		return "", err
	}
	defer s.release()
	return s.hashFn(pw)
}

func (s *Service) verify(ctx context.Context, encoded, pw string) (bool, error) {
	if err := s.acquire(ctx); err != nil {
		return false, err
	}
	defer s.release()
	return VerifyPassword(encoded, pw)
}

func (s *Service) acquire(ctx context.Context) error {
	select {
	case s.hashing <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Service) release() { <-s.hashing }

// HasAdmin reports whether the admin account exists.
func (s *Service) HasAdmin(ctx context.Context) (bool, error) {
	_, err := store.AdminPasswordHash(ctx, s.st.DB)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// CreateAdmin creates the one admin account. Fails with
// store.ErrAdminExists if there already is one.
func (s *Service) CreateAdmin(ctx context.Context, pw string) error {
	if err := CheckPasswordPolicy(pw); err != nil {
		return err
	}
	h, err := s.hash(ctx, pw)
	if err != nil {
		return err
	}
	return store.CreateAdmin(ctx, s.st.DB, h, s.now())
}

// SetPassword replaces the admin password without checking the old one
// (CLI, run as root on the server) and ends every session.
func (s *Service) SetPassword(ctx context.Context, pw string) error {
	if err := CheckPasswordPolicy(pw); err != nil {
		return err
	}
	h, err := s.hash(ctx, pw)
	if err != nil {
		return err
	}
	return s.st.Tx(ctx, func(tx *sql.Tx) error {
		if err := store.SetAdminPassword(ctx, tx, h, s.now()); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return ErrNoAdmin
			}
			return err
		}
		return store.DeleteSessionsExcept(ctx, tx, nil)
	})
}

// Argon2 runs outside the write transaction. Confirm that the verified
// password is still current under the same lock as the protected write.
func (s *Service) withPassword(ctx context.Context, verified string, write func(*sql.Tx) error) error {
	return s.st.Tx(ctx, func(tx *sql.Tx) error {
		current, err := store.AdminPasswordHash(ctx, tx)
		if err != nil {
			return err
		}
		if current != verified {
			return ErrInvalidPassword
		}
		return write(tx)
	})
}

// ChangePassword checks the current password, sets the new one and ends
// every other session.
func (s *Service) ChangePassword(ctx context.Context, current Session, oldPw, newPw string) error {
	encoded, err := store.AdminPasswordHash(ctx, s.st.DB)
	if err != nil {
		return err
	}
	// The old password is guessable with a stolen session, so limit it too.
	now := s.now()
	if ok, wait := s.limit.take(passwordChange, now); !ok {
		return &RateLimitedError{RetryAfter: wait.Round(time.Second)}
	}
	ok, err := s.verify(ctx, encoded, oldPw)
	if err != nil {
		return err
	}
	if !ok {
		return ErrInvalidPassword
	}
	s.limit.succeed(passwordChange, now)
	if err := CheckPasswordPolicy(newPw); err != nil {
		return err
	}
	h, err := s.hash(ctx, newPw)
	if err != nil {
		return err
	}
	return s.withPassword(ctx, encoded, func(tx *sql.Tx) error {
		if err := store.SetAdminPassword(ctx, tx, h, s.now()); err != nil {
			return err
		}
		return store.DeleteSessionsExcept(ctx, tx, current.TokenHash)
	})
}

// Login checks the password and creates a session. client identifies the
// caller for rate limiting (the remote IP).
func (s *Service) Login(ctx context.Context, pw, client string) (Session, error) {
	now := s.now()
	if ok, wait := s.limit.take(client, now); !ok {
		return Session{}, &RateLimitedError{RetryAfter: wait.Round(time.Second)}
	}
	encoded, err := store.AdminPasswordHash(ctx, s.st.DB)
	if errors.Is(err, store.ErrNotFound) {
		return Session{}, ErrNoAdmin
	}
	if err != nil {
		return Session{}, err
	}
	ok, err := s.verify(ctx, encoded, pw)
	if err != nil {
		return Session{}, err
	}
	if !ok {
		return Session{}, ErrInvalidPassword
	}
	s.limit.succeed(client, now)

	token, err := randomToken()
	if err != nil {
		return Session{}, err
	}
	csrf, err := randomToken()
	if err != nil {
		return Session{}, err
	}
	sess := Session{
		Token:     token,
		TokenHash: hashToken(token),
		CSRFToken: csrf,
		ExpiresAt: now.Add(IdleTimeout),
	}
	err = s.withPassword(ctx, encoded, func(tx *sql.Tx) error {
		return store.InsertSession(ctx, tx, store.Session{
			TokenHash:  sess.TokenHash,
			CSRFToken:  csrf,
			CreatedAt:  now,
			LastSeenAt: now,
			ExpiresAt:  sess.ExpiresAt,
		})
	})
	if err != nil {
		return Session{}, err
	}
	return sess, nil
}

// Validate looks up the session for a cookie token and extends it.
func (s *Service) Validate(ctx context.Context, token string) (Session, error) {
	if token == "" || len(token) > 128 {
		return Session{}, ErrNoSession
	}
	h := hashToken(token)
	row, err := store.GetSession(ctx, s.st.DB, h)
	if errors.Is(err, store.ErrNotFound) {
		return Session{}, ErrNoSession
	}
	if err != nil {
		return Session{}, err
	}
	now := s.now()
	if !now.Before(row.ExpiresAt) {
		_ = store.DeleteSession(ctx, s.st.DB, h)
		return Session{}, ErrNoSession
	}
	expires := row.ExpiresAt
	if now.Sub(row.LastSeenAt) >= touchInterval {
		expires = now.Add(IdleTimeout)
		if limit := row.CreatedAt.Add(AbsoluteTimeout); expires.After(limit) {
			expires = limit
		}
		if err := store.TouchSession(ctx, s.st.DB, h, now, expires); err != nil {
			return Session{}, err
		}
	}
	return Session{TokenHash: h, CSRFToken: row.CSRFToken, ExpiresAt: expires}, nil
}

// Logout ends one session.
func (s *Service) Logout(ctx context.Context, sess Session) error {
	return store.DeleteSession(ctx, s.st.DB, sess.TokenHash)
}

// LogoutAll ends every session.
func (s *Service) LogoutAll(ctx context.Context) error {
	return store.DeleteSessionsExcept(ctx, s.st.DB, nil)
}

// Prune deletes expired sessions.
func (s *Service) Prune(ctx context.Context) error {
	return store.DeleteExpiredSessions(ctx, s.st.DB, s.now())
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}
