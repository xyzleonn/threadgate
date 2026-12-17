// Package api serves the HTTP API, the SSE stream and the embedded panel.
// See docs/api.md for the contract.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"path"
	"strings"
	"sync/atomic"
	"time"

	"schleuse/internal/auth"
	"schleuse/internal/blocker"
	"schleuse/internal/peers"
	"schleuse/internal/stats"
	"schleuse/internal/store"
	"schleuse/internal/syscheck"
	"schleuse/internal/wg"
)

// Config holds the server dependencies.
type Config struct {
	Version      string
	Interface    string // WireGuard interface name, for status only
	WG           wg.Interface
	Store        *store.Store
	Auth         *auth.Service
	Peers        *peers.Service
	Stats        *stats.Collector
	Checks       syscheck.Checker
	Blocker      *blocker.Store // nil: reported as not installed
	AllowedHosts []string       // exact Host header values, e.g. "127.0.0.1:8787"
	Static       fs.FS          // built frontend; nil disables static serving
	Logger       *slog.Logger
	Location     *time.Location // for daily traffic buckets
	Now          func() time.Time
	SSEInterval  time.Duration
}

type server struct {
	Config
	allowed    map[string]bool
	sseStreams atomic.Int32
}

const (
	sessionCookie = "schleuse_session"
	csrfHeader    = "X-CSRF-Token"
	maxBodyBytes  = 64 << 10
	maxSSEStreams = 8
)

// New returns the root handler.
func New(cfg Config) http.Handler {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Location == nil {
		cfg.Location = time.Local
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.SSEInterval == 0 {
		cfg.SSEInterval = 2 * time.Second
	}
	if cfg.Checks == nil {
		cfg.Checks = syscheck.Static{R: syscheck.Result{Forwarding: syscheck.Unknown, DNS: syscheck.Unknown}}
	}
	if cfg.Blocker == nil {
		cfg.Blocker = blocker.New("", "", "")
	}
	s := &server{Config: cfg, allowed: map[string]bool{}}
	for _, h := range cfg.AllowedHosts {
		s.allowed[strings.ToLower(h)] = true
	}

	mux := http.NewServeMux()
	// Public.
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.HandleFunc("GET /api/auth/session", s.session)

	// Logged in.
	authed := func(pattern string, h http.HandlerFunc) {
		mux.Handle(pattern, s.requireSession(h))
	}
	authed("POST /api/auth/logout", s.logout)
	authed("POST /api/auth/logout-all", s.logoutAll)
	authed("PUT /api/auth/password", s.changePassword)
	authed("GET /api/status", s.status)
	authed("GET /api/events", s.events)
	authed("GET /api/devices", s.listDevices)
	authed("POST /api/devices", s.createDevice)
	authed("GET /api/devices/{id}", s.getDevice)
	authed("PATCH /api/devices/{id}", s.updateDevice)
	authed("DELETE /api/devices/{id}", s.deleteDevice)
	authed("POST /api/devices/{id}/reissue", s.reissueDevice)
	authed("GET /api/stats/traffic", s.traffic)
	authed("GET /api/settings", s.getSettings)
	authed("PATCH /api/settings", s.patchSettings)
	authed("GET /api/backup", s.backup)
	authed("GET /api/blocker", s.getBlocker)
	authed("PUT /api/blocker", s.putBlocker)
	authed("POST /api/blocker/refresh", s.refreshBlocker)
	authed("POST /api/blocker/pause", s.pauseBlocker)
	authed("GET /api/blocker/check", s.checkBlocker)

	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "Diesen API-Endpunkt gibt es nicht.")
	})
	if cfg.Static != nil {
		mux.Handle("/", spa(cfg.Static))
	}
	return securityHeaders(s.checkHost(mux))
}

// ---------------------------------------------------------------------------
// JSON helpers

type apiError struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	var e apiError
	e.Error.Code, e.Error.Message = code, message
	writeJSON(w, status, e)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// errBadRequest carries a ready-made message for the client.
type errBadRequest struct{ code, msg string }

func (e *errBadRequest) Error() string { return e.code }

// decode reads a JSON body into v. It requires Content-Type
// application/json, which a cross-site form cannot send without a CORS
// preflight. optional allows an empty body.
func decode(w http.ResponseWriter, r *http.Request, v any, optional bool) error {
	if r.ContentLength == 0 && optional {
		return nil
	}
	ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if ct != "application/json" {
		return &errBadRequest{"unsupported_media_type", "Anfragen brauchen Content-Type: application/json."}
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		if errors.Is(err, io.EOF) && optional {
			return nil
		}
		return &errBadRequest{"invalid_json", "Die Anfrage ist kein gültiges JSON für diesen Endpunkt."}
	}
	if dec.More() {
		return &errBadRequest{"invalid_json", "Nach dem JSON-Objekt folgen weitere Daten."}
	}
	return nil
}

// fail maps domain errors to HTTP responses with German messages.
func (s *server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var (
		br *errBadRequest
		rl *auth.RateLimitedError
		fe *peers.FieldError
	)
	switch {
	case errors.Is(err, context.Canceled) && r.Context().Err() != nil:
		return // the browser went away; nobody is left to answer
	case errors.As(err, &br):
		writeError(w, http.StatusBadRequest, br.code, br.msg)
	case errors.As(err, &rl):
		secs := int(rl.RetryAfter.Seconds()) + 1
		w.Header().Set("Retry-After", fmt.Sprint(secs))
		writeError(w, http.StatusTooManyRequests, "rate_limited",
			fmt.Sprintf("Zu viele Fehlversuche. Versuch es in %d Minuten wieder.", (secs+59)/60))
	case errors.As(err, &fe):
		writeError(w, http.StatusBadRequest, "invalid_"+fe.Field, fe.Msg)
	case errors.Is(err, auth.ErrInvalidPassword):
		writeError(w, http.StatusUnauthorized, "invalid_password", "Das Passwort stimmt nicht.")
	case errors.Is(err, auth.ErrNoAdmin):
		writeError(w, http.StatusConflict, "no_admin",
			"Es gibt noch kein Admin-Konto. Leg es auf dem Server mit „schleuse admin init“ an.")
	case errors.Is(err, auth.ErrWeakPassword):
		writeError(w, http.StatusBadRequest, "weak_password",
			fmt.Sprintf("Das neue Passwort braucht %d bis %d Zeichen.", auth.MinPasswordLen, auth.MaxPasswordLen))
	case errors.Is(err, peers.ErrNotFound):
		writeError(w, http.StatusNotFound, "device_not_found", "Dieses Gerät gibt es nicht (mehr).")
	case errors.Is(err, peers.ErrNameTaken):
		writeError(w, http.StatusConflict, "device_name_taken", "Es gibt schon ein Gerät mit diesem Namen.")
	case errors.Is(err, peers.ErrInvalidName):
		writeError(w, http.StatusBadRequest, "invalid_name", "Der Name braucht 1 bis 40 Zeichen.")
	case errors.Is(err, peers.ErrInvalidKind):
		writeError(w, http.StatusBadRequest, "invalid_kind", "Unbekannter Gerätetyp.")
	case errors.Is(err, peers.ErrInvalidMode):
		writeError(w, http.StatusBadRequest, "invalid_mode", "Unbekannter Modus.")
	case errors.Is(err, peers.ErrNetworkFull):
		writeError(w, http.StatusConflict, "network_full",
			"Alle Adressen im VPN sind vergeben. Lösch ein Gerät, das du nicht mehr brauchst.")
	case errors.Is(err, peers.ErrEndpointMissing):
		writeError(w, http.StatusConflict, "endpoint_missing",
			"Trag zuerst in den Einstellungen die Server-Adresse ein.")
	case errors.Is(err, peers.ErrWireGuardDown):
		s.Logger.Error("wireguard error", "path", r.URL.Path, "err", err)
		writeError(w, http.StatusServiceUnavailable, "wireguard_down",
			"WireGuard antwortet nicht. Prüf auf dem Server „systemctl status wg-quick@wg0“.")
	case errors.Is(err, blocker.ErrNotInstalled):
		writeError(w, http.StatusConflict, "blocker_missing",
			"Der Blocker ist auf dem Server nicht eingerichtet.")
	case errors.Is(err, blocker.ErrInvalidDomain):
		writeError(w, http.StatusBadRequest, "invalid_domain", "Das ist keine Domain, z. B. beispiel.de.")
	case errors.Is(err, blocker.ErrTooMany):
		writeError(w, http.StatusBadRequest, "too_many_exceptions",
			fmt.Sprintf("Mehr als %d Ausnahmen gehen nicht.", blocker.MaxExceptions))
	case errors.Is(err, blocker.ErrPauseLength):
		writeError(w, http.StatusBadRequest, "invalid_pause", "Diese Pausenlänge gibt es nicht.")
	case errors.Is(err, blocker.ErrUnknownList):
		writeError(w, http.StatusBadRequest, "invalid_list", "Diese Liste gibt es nicht.")
	case errors.Is(err, stats.ErrBadRange):
		writeError(w, http.StatusBadRequest, "invalid_range", "Zeitraum muss 24h, 7d oder 30d sein.")
	default:
		s.Logger.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		writeError(w, http.StatusInternalServerError, "internal",
			"Da ist etwas schiefgelaufen. Details stehen im Server-Log.")
	}
}

// ---------------------------------------------------------------------------
// Static files

// spa serves files from fsys and falls back to index.html (or the
// placeholder) for client-side routes.
func spa(fsys fs.FS) http.Handler {
	files := http.FileServerFS(fsys)
	index := "index.html"
	if _, err := fs.Stat(fsys, index); err != nil {
		index = "placeholder.html"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name != "" && name != index {
			if st, err := fs.Stat(fsys, name); err == nil && !st.IsDir() {
				if strings.HasPrefix(name, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, fsys, index)
	})
}
