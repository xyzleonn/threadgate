package api

import (
	"errors"
	"net/http"
	"time"

	"schleuse/internal/auth"
)

type sessionResponse struct {
	CSRFToken string    `json:"csrfToken"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Password string `json:"password"`
	}
	if err := decode(w, r, &in, false); err != nil {
		s.fail(w, r, err)
		return
	}
	sess, err := s.Auth.Login(r.Context(), in.Password, clientIP(r))
	if err != nil {
		if errors.Is(err, auth.ErrInvalidPassword) {
			s.Logger.Warn("failed login", "client", clientIP(r))
		}
		s.fail(w, r, err)
		return
	}
	s.Logger.Info("login", "client", clientIP(r))
	s.setCookie(w, r, sess)
	writeJSON(w, http.StatusOK, sessionResponse{CSRFToken: sess.CSRFToken, ExpiresAt: sess.ExpiresAt})
}

// session tells the panel whether it is logged in, and if not, whether
// an admin account exists at all.
func (s *server) session(w http.ResponseWriter, r *http.Request) {
	sess, err := s.currentSession(r)
	if err == nil {
		writeJSON(w, http.StatusOK, sessionResponse{CSRFToken: sess.CSRFToken, ExpiresAt: sess.ExpiresAt})
		return
	}
	if !errors.Is(err, auth.ErrNoSession) {
		s.fail(w, r, err)
		return
	}
	has, err := s.Auth.HasAdmin(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !has {
		s.fail(w, r, auth.ErrNoAdmin)
		return
	}
	writeError(w, http.StatusUnauthorized, "unauthorized", "Bitte melde dich an.")
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	if err := s.Auth.Logout(r.Context(), sessionFrom(r.Context())); err != nil {
		s.fail(w, r, err)
		return
	}
	s.clearCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) logoutAll(w http.ResponseWriter, r *http.Request) {
	if err := s.Auth.LogoutAll(r.Context()); err != nil {
		s.fail(w, r, err)
		return
	}
	s.Logger.Info("all sessions ended", "client", clientIP(r))
	s.clearCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) changePassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if err := decode(w, r, &in, false); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.Auth.ChangePassword(r.Context(), sessionFrom(r.Context()), in.Current, in.New); err != nil {
		s.fail(w, r, err)
		return
	}
	s.Logger.Info("admin password changed", "client", clientIP(r))
	w.WriteHeader(http.StatusNoContent)
}
