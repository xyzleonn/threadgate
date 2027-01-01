package auth

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"schleuse/internal/store"
)

const goodPW = "korrekt-pferd-batterie"

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newService(t *testing.T) (*Service, *clock) {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	c := &clock{t: time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)}
	s := New(st, c.now)
	// Fast Argon2id parameters for service/rate-limit tests; TestHashAndVerify
	// covers the production defaults directly.
	s.hashFn = func(pw string) (string, error) { return hashPasswordWith(pw, 64, 1) }
	return s, c
}

func TestHashAndVerify(t *testing.T) {
	h, err := HashPassword(goodPW)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=32768,t=3,p=1$") {
		t.Error("unexpected hash format")
	}
	if strings.Contains(h, goodPW) {
		t.Fatal("hash contains the password")
	}
	if ok, err := VerifyPassword(h, goodPW); err != nil || !ok {
		t.Fatalf("correct password rejected: %v", err)
	}
	if ok, _ := VerifyPassword(h, goodPW+"x"); ok {
		t.Fatal("wrong password accepted")
	}
	h2, _ := HashPassword(goodPW)
	if h == h2 {
		t.Error("same salt used twice")
	}
	for _, bad := range []string{"", "$argon2i$v=19$m=1,t=1,p=1$a$b", "$argon2id$v=19$m=99999999,t=1,p=1$YQ$YQ"} {
		if _, err := VerifyPassword(bad, goodPW); err == nil {
			t.Errorf("malformed hash %q accepted", bad)
		}
	}
}

func TestPasswordPolicy(t *testing.T) {
	if CheckPasswordPolicy("kurz") == nil {
		t.Error("short password accepted")
	}
	if CheckPasswordPolicy(strings.Repeat("ä", 12)) != nil {
		t.Error("12 umlauts must count as 12 characters")
	}
	if CheckPasswordPolicy(strings.Repeat("a", MaxPasswordLen+1)) == nil {
		t.Error("overlong password accepted")
	}
}

func TestLoginFlow(t *testing.T) {
	ctx := context.Background()
	s, c := newService(t)

	if _, err := s.Login(ctx, goodPW, "1.2.3.4"); !errors.Is(err, ErrNoAdmin) {
		t.Fatalf("want ErrNoAdmin, got %v", err)
	}
	if err := s.CreateAdmin(ctx, goodPW); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateAdmin(ctx, goodPW); !errors.Is(err, store.ErrAdminExists) {
		t.Fatalf("second admin: want ErrAdminExists, got %v", err)
	}
	if _, err := s.Login(ctx, "falsch-falsch-falsch", "1.2.3.4"); !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("want ErrInvalidPassword, got %v", err)
	}

	sess, err := s.Login(ctx, goodPW, "1.2.3.4")
	if err != nil {
		t.Fatal(err)
	}
	if sess.Token == "" || sess.CSRFToken == "" || sess.Token == sess.CSRFToken {
		t.Fatal("tokens missing or equal")
	}

	got, err := s.Validate(ctx, sess.Token)
	if err != nil {
		t.Fatal(err)
	}
	if got.CSRFToken != sess.CSRFToken {
		t.Error("csrf token mismatch")
	}
	if _, err := s.Validate(ctx, sess.Token+"x"); !errors.Is(err, ErrNoSession) {
		t.Error("tampered token accepted")
	}

	// Idle timeout.
	c.advance(IdleTimeout + time.Second)
	if _, err := s.Validate(ctx, sess.Token); !errors.Is(err, ErrNoSession) {
		t.Fatal("idle session still valid")
	}
}

func TestAbsoluteTimeout(t *testing.T) {
	ctx := context.Background()
	s, c := newService(t)
	_ = s.CreateAdmin(ctx, goodPW)
	sess, _ := s.Login(ctx, goodPW, "a")
	// Stay active every 11 hours: idle never triggers, absolute must.
	for elapsed := time.Duration(0); elapsed < AbsoluteTimeout-11*time.Hour; elapsed += 11 * time.Hour {
		c.advance(11 * time.Hour)
		if _, err := s.Validate(ctx, sess.Token); err != nil {
			t.Fatalf("session died early after %s: %v", elapsed, err)
		}
	}
	c.advance(12 * time.Hour)
	if _, err := s.Validate(ctx, sess.Token); !errors.Is(err, ErrNoSession) {
		t.Fatal("session outlived the absolute timeout")
	}
}

func TestRateLimit(t *testing.T) {
	ctx := context.Background()
	s, c := newService(t)
	_ = s.CreateAdmin(ctx, goodPW)

	for range limitPerClient {
		_, _ = s.Login(ctx, "falsch-falsch-falsch", "evil")
	}
	_, err := s.Login(ctx, goodPW, "evil")
	var rl *RateLimitedError
	if !errors.As(err, &rl) {
		t.Fatalf("want rate limit, got %v", err)
	}
	if rl.RetryAfter <= 0 || rl.RetryAfter > limitWindow {
		t.Errorf("odd retry-after %s", rl.RetryAfter)
	}
	// Other clients are not blocked by one attacker.
	if _, err := s.Login(ctx, goodPW, "me"); err != nil {
		t.Fatalf("other client blocked: %v", err)
	}
	c.advance(limitWindow + time.Second)
	if _, err := s.Login(ctx, goodPW, "evil"); err != nil {
		t.Fatalf("limit did not expire: %v", err)
	}
}

func TestChangePasswordEndsOtherSessions(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t)
	_ = s.CreateAdmin(ctx, goodPW)
	a, _ := s.Login(ctx, goodPW, "a")
	b, _ := s.Login(ctx, goodPW, "b")
	cur, _ := s.Validate(ctx, a.Token)

	if err := s.ChangePassword(ctx, cur, "falsch-falsch-falsch", "neues-langes-passwort"); !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("wrong old password: %v", err)
	}
	if err := s.ChangePassword(ctx, cur, goodPW, "kurz"); !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("weak new password: %v", err)
	}
	if err := s.ChangePassword(ctx, cur, goodPW, "neues-langes-passwort"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Validate(ctx, a.Token); err != nil {
		t.Error("current session should survive")
	}
	if _, err := s.Validate(ctx, b.Token); !errors.Is(err, ErrNoSession) {
		t.Error("other session should be gone")
	}
	if _, err := s.Login(ctx, "neues-langes-passwort", "x"); err != nil {
		t.Error("new password does not work")
	}
}

func TestSetPasswordAndLogoutAll(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t)
	if err := s.SetPassword(ctx, goodPW); !errors.Is(err, ErrNoAdmin) {
		t.Fatalf("want ErrNoAdmin, got %v", err)
	}
	_ = s.CreateAdmin(ctx, goodPW)
	a, _ := s.Login(ctx, goodPW, "a")
	if err := s.SetPassword(ctx, "anderes-passwort-123"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Validate(ctx, a.Token); !errors.Is(err, ErrNoSession) {
		t.Error("CLI password reset must end all sessions")
	}
	b, _ := s.Login(ctx, "anderes-passwort-123", "a")
	_ = s.LogoutAll(ctx)
	if _, err := s.Validate(ctx, b.Token); !errors.Is(err, ErrNoSession) {
		t.Error("logout-all left a session")
	}
}

// Attempts that run at the same time must count against the limit too.
func TestRateLimitHoldsForParallelAttempts(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t)
	_ = s.CreateAdmin(ctx, goodPW)

	var checked atomic.Int32
	var wg sync.WaitGroup
	for range 3 * limitPerClient {
		wg.Go(func() {
			if _, err := s.Login(ctx, "falsch-falsch-falsch", "evil"); errors.Is(err, ErrInvalidPassword) {
				checked.Add(1)
			}
		})
	}
	wg.Wait()
	if n := checked.Load(); n > limitPerClient {
		t.Fatalf("%d passwords were checked, limit is %d", n, limitPerClient)
	}
}

// Changing the password must not be a way to guess it without limit.
func TestRateLimitOnPasswordChange(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t)
	_ = s.CreateAdmin(ctx, goodPW)

	var err error
	for range limitPerClient + 1 {
		err = s.ChangePassword(ctx, Session{}, "falsch-falsch-falsch", "ein-neues-passwort")
	}
	var rl *RateLimitedError
	if !errors.As(err, &rl) {
		t.Fatalf("want rate limit, got %v", err)
	}
}

// Successful logins must not use up the global budget.
func TestSuccessfulLoginsAreNotCounted(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t)
	_ = s.CreateAdmin(ctx, goodPW)

	for i := range limitGlobal + 1 {
		if _, err := s.Login(ctx, goodPW, "me"); err != nil {
			t.Fatalf("login %d: %v", i, err)
		}
	}
}

func TestConcurrentPasswordResetRejectsStaleWrite(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t)
	if err := s.CreateAdmin(ctx, goodPW); err != nil {
		t.Fatal(err)
	}
	verified, err := store.AdminPasswordHash(ctx, s.st.DB)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetPassword(ctx, goodPW+"2"); err != nil {
		t.Fatal(err)
	}
	err = s.withPassword(ctx, verified, func(*sql.Tx) error {
		t.Fatal("stale login reached protected write")
		return nil
	})
	if !errors.Is(err, ErrInvalidPassword) {
		t.Fatal("stale credential accepted")
	}
}
