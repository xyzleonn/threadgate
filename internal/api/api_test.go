package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"schleuse/internal/wg"
)

func newHandler(t *testing.T) (http.Handler, *wg.Mock) {
	t.Helper()
	m, err := wg.NewMock("wg0", 51820, nil)
	if err != nil {
		t.Fatal(err)
	}
	static := fstest.MapFS{
		"index.html":       {Data: []byte("<!doctype html><title>app</title>")},
		"assets/app-1.js":  {Data: []byte("console.log(1)")},
		"placeholder.html": {Data: []byte("placeholder")},
	}
	return New(Config{Version: "test", WG: m, Static: static}), m
}

func get(t *testing.T, h http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestHealth(t *testing.T) {
	h, m := newHandler(t)

	rec := get(t, h, "/api/health")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var body healthResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "ok" || body.WireGuard != "up" || body.Version != "test" {
		t.Errorf("unexpected body %+v", body)
	}

	_ = m.Close()
	rec = get(t, h, "/api/health")
	_ = json.NewDecoder(rec.Body).Decode(&body)
	if body.Status != "degraded" || body.WireGuard != "down" {
		t.Errorf("want degraded when wg is down, got %+v", body)
	}
}

func TestUnknownAPIRouteIsJSON404(t *testing.T) {
	h, _ := newHandler(t)
	rec := get(t, h, "/api/nope")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d", rec.Code)
	}
	if !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
		t.Error("API 404 must be JSON, not the SPA")
	}
}

func TestSPAFallbackAndAssets(t *testing.T) {
	h, _ := newHandler(t)

	rec := get(t, h, "/geraete/5")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<title>app</title>") {
		t.Fatalf("client route should serve index.html, got %d %q", rec.Code, rec.Body.String())
	}

	rec = get(t, h, "/assets/app-1.js")
	if !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Error("hashed assets should be cached immutably")
	}

	rec = get(t, h, "/../../etc/passwd")
	if strings.Contains(rec.Body.String(), "root:") {
		t.Fatal("path traversal")
	}
}

func TestSecurityHeaders(t *testing.T) {
	h, _ := newHandler(t)
	rec := get(t, h, "/")
	for _, name := range []string{"Content-Security-Policy", "X-Content-Type-Options", "Referrer-Policy", "X-Frame-Options"} {
		if rec.Header().Get(name) == "" {
			t.Errorf("missing %s", name)
		}
	}
	if !strings.Contains(rec.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Error("CSP must forbid framing")
	}
}
