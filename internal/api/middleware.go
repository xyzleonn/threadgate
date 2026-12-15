package api

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"

	"schleuse/internal/auth"
)

type ctxKey int

const sessionKey ctxKey = 1

func sessionFrom(ctx context.Context) auth.Session {
	s, _ := ctx.Value(sessionKey).(auth.Session)
	return s
}

// securityHeaders sets headers that are correct for every response.
func securityHeaders(next http.Handler) http.Handler {
	const csp = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; " +
		"connect-src 'self'; font-src 'self'; object-src 'none'; base-uri 'none'; " +
		"form-action 'self'; frame-ancestors 'none'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
}

// checkHost rejects requests whose Host header is not ours. This stops
// DNS rebinding: a foreign domain pointed at 127.0.0.1 still carries its
// own name in the Host header (T4). An empty allowlist disables the check
// (tests only).
func (s *server) checkHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(s.allowed) > 0 && !s.allowed[strings.ToLower(r.Host)] {
			writeError(w, http.StatusMisdirectedRequest, "wrong_host",
				"Das Panel ist nur über seine eigene Adresse erreichbar.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireSession checks the cookie and, for state-changing methods, the
// CSRF header (T3).
func (s *server) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess, err := s.currentSession(r)
		if err != nil {
			if !errors.Is(err, auth.ErrNoSession) {
				s.fail(w, r, err)
				return
			}
			s.clearCookie(w, r)
			writeError(w, http.StatusUnauthorized, "unauthorized", "Bitte melde dich an.")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			got := r.Header.Get(csrfHeader)
			if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(sess.CSRFToken)) != 1 {
				writeError(w, http.StatusForbidden, "csrf",
					"Sicherheitsprüfung fehlgeschlagen. Lade die Seite neu und versuch es noch mal.")
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessionKey, sess)))
	})
}

func (s *server) currentSession(r *http.Request) (auth.Session, error) {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return auth.Session{}, auth.ErrNoSession
	}
	return s.Auth.Validate(r.Context(), c.Value)
}

// setCookie: HttpOnly and SameSite=Strict always. Secure only when the
// request came over TLS; inside the tunnel the panel is plain HTTP and the
// browser would drop a Secure cookie on http://10.66.0.1 (D-07).
func (s *server) setCookie(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	//nolint:gosec // G124: Secure is deliberately tied to TLS, see D-07
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    sess.Token,
		Path:     "/",
		MaxAge:   int(auth.AbsoluteTimeout.Seconds()),
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteStrictMode,
	})
}

func (s *server) clearCookie(w http.ResponseWriter, r *http.Request) {
	//nolint:gosec // G124: see setCookie
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode,
	})
}

// clientIP is the TCP peer address without port. There is no reverse
// proxy, so headers like X-Forwarded-For are ignored on purpose.
func clientIP(r *http.Request) string {
	addr := r.RemoteAddr
	if i := strings.LastIndexByte(addr, ':'); i > 0 {
		addr = addr[:i]
	}
	return strings.Trim(addr, "[]")
}
