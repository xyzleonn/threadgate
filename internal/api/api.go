// Package api serves the HTTP API, the SSE stream and the embedded panel.
//
// Phase 0 only has the health endpoint and static file serving. The full
// API is specified in docs/api.md and follows in phase 2.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"

	"schleuse/internal/wg"
)

// Config holds the server dependencies.
type Config struct {
	Version string
	WG      wg.Interface
	Static  fs.FS // built frontend; nil disables static serving
	Logger  *slog.Logger
}

// New returns the root handler.
func New(cfg Config) http.Handler {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", cfg.health)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "Diesen API-Endpunkt gibt es nicht.")
	})
	if cfg.Static != nil {
		mux.Handle("/", spa(cfg.Static))
	}
	return securityHeaders(mux)
}

type healthResponse struct {
	Status    string `json:"status"` // "ok" or "degraded"
	Version   string `json:"version"`
	WireGuard string `json:"wireguard"` // "up" or "down"
}

func (c Config) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	resp := healthResponse{Status: "ok", Version: c.Version, WireGuard: "up"}
	if _, err := c.WG.Device(ctx); err != nil {
		resp.Status, resp.WireGuard = "degraded", "down"
		if !errors.Is(err, wg.ErrDeviceNotFound) {
			c.Logger.Warn("health: wireguard query failed", "err", err)
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// apiError is the error shape of every endpoint (see docs/api.md).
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

// securityHeaders sets headers that are correct for every response.
// Host-header checks, CSRF and sessions follow in phase 2.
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
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
}
