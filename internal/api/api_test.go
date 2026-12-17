package api

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"schleuse/internal/auth"
	"schleuse/internal/blocker"
	"schleuse/internal/peers"
	"schleuse/internal/stats"
	"schleuse/internal/store"
	"schleuse/internal/syscheck"
	"schleuse/internal/wg"
)

const adminPW = "ein-sehr-langes-passwort"

type harness struct {
	t    *testing.T
	srv  *httptest.Server
	c    *http.Client
	csrf string
	mock *wg.Mock
	st   *store.Store
	logs *bytes.Buffer

	blockerRequest string
	blockerStatus  string
	blockerConf    string
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	m, _ := wg.NewMock("wg0", 51820, nil)
	n, _ := peers.ParseNetwork("10.66.0.0/24", "fdd2:8840:f04b::/64")
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewTextHandler(logs, nil))
	a := auth.New(st, nil)
	p := peers.New(peers.Options{
		Store: st, WG: m, Network: n, Logger: logger,
		Defaults: store.Settings{Endpoint: "203.0.113.10:51820", DNS: []string{"10.66.0.1"}, Theme: "system"},
	})
	col := stats.New(st, m, nil, logger)
	p.SetRates(col)

	h := &harness{t: t, mock: m, st: st, logs: logs}
	dir := t.TempDir()
	h.blockerRequest = filepath.Join(dir, "blocklist.request")
	h.blockerStatus = filepath.Join(dir, "status")
	h.blockerConf = filepath.Join(dir, "blocklist.conf")
	// The server must exist before we know its address (for the host
	// allowlist), so start it unstarted and set the handler afterwards.
	h.srv = httptest.NewUnstartedServer(nil)
	h.srv.Start()
	t.Cleanup(h.srv.Close)
	u, _ := url.Parse(h.srv.URL)
	h.srv.Config.Handler = New(Config{
		Version: "test", Interface: "wg0", WG: m, Store: st, Auth: a, Peers: p, Stats: col,
		Checks:       syscheck.Static{R: syscheck.Result{Forwarding: syscheck.OK, DNS: syscheck.OK}},
		AllowedHosts: []string{u.Host},
		Static: fstest.MapFS{
			"index.html":      {Data: []byte("<!doctype html><title>app</title>")},
			"assets/app-1.js": {Data: []byte("console.log(1)")},
		},
		Logger:      logger,
		Blocker:     blocker.New(h.blockerRequest, h.blockerStatus, h.blockerConf),
		Location:    time.UTC,
		SSEInterval: 50 * time.Millisecond,
	})
	jar, _ := cookiejar.New(nil)
	h.c = &http.Client{Jar: jar, Timeout: 10 * time.Second}
	return h
}

func (h *harness) do(method, path string, body any, hdr ...string) (*http.Response, []byte) {
	h.t.Helper()
	var r io.Reader
	if body != nil {
		if s, ok := body.(string); ok {
			r = strings.NewReader(s)
		} else {
			b, _ := json.Marshal(body)
			r = bytes.NewReader(b)
		}
	}
	req, _ := http.NewRequest(method, h.srv.URL+path, r)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if h.csrf != "" {
		req.Header.Set(csrfHeader, h.csrf)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		if hdr[i] == "Host" {
			req.Host = hdr[i+1]
		} else {
			req.Header.Set(hdr[i], hdr[i+1])
		}
	}
	resp, err := h.c.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp, b
}

func (h *harness) expect(method, path string, body any, want int) []byte {
	h.t.Helper()
	resp, b := h.do(method, path, body)
	if resp.StatusCode != want {
		h.t.Fatalf("%s %s: status %d, want %d", method, path, resp.StatusCode, want)
	}
	return b
}

func errCode(b []byte) string {
	var e apiError
	_ = json.Unmarshal(b, &e)
	return e.Error.Code
}

func (h *harness) login() {
	h.t.Helper()
	if has, _ := auth.New(h.st, nil).HasAdmin(context.Background()); !has {
		if err := auth.New(h.st, nil).CreateAdmin(context.Background(), adminPW); err != nil {
			h.t.Fatal(err)
		}
	}
	b := h.expect("POST", "/api/auth/login", map[string]string{"password": adminPW}, 200)
	var s sessionResponse
	_ = json.Unmarshal(b, &s)
	if s.CSRFToken == "" {
		h.t.Fatal("no csrf token")
	}
	h.csrf = s.CSRFToken
}

// ---------------------------------------------------------------------------

func TestHealthIsPublic(t *testing.T) {
	h := newHarness(t)
	b := h.expect("GET", "/api/health", nil, 200)
	var body healthResponse
	_ = json.Unmarshal(b, &body)
	if body.Status != "ok" || body.WireGuard != "up" {
		t.Errorf("unexpected %+v", body)
	}
	_ = h.mock.Close()
	b = h.expect("GET", "/api/health", nil, 200)
	_ = json.Unmarshal(b, &body)
	if body.Status != "degraded" {
		t.Errorf("want degraded, got %+v", body)
	}
}

func TestSessionStates(t *testing.T) {
	h := newHarness(t)
	if b := h.expect("GET", "/api/auth/session", nil, 409); errCode(b) != "no_admin" {
		t.Error("no admin yet: unexpected response")
	}
	_ = auth.New(h.st, nil).CreateAdmin(context.Background(), adminPW)
	if b := h.expect("GET", "/api/auth/session", nil, 401); errCode(b) != "unauthorized" {
		t.Error("logged out: unexpected response")
	}
	h.login()
	h.expect("GET", "/api/auth/session", nil, 200)
}

func TestLoginCookieFlags(t *testing.T) {
	h := newHarness(t)
	_ = auth.New(h.st, nil).CreateAdmin(context.Background(), adminPW)
	resp, b := h.do("POST", "/api/auth/login", map[string]string{"password": adminPW})
	if resp.StatusCode != 200 {
		t.Fatalf("login: %d", resp.StatusCode)
	}
	sc := resp.Header.Get("Set-Cookie")
	for _, want := range []string{"schleuse_session=", "HttpOnly", "SameSite=Strict", "Path=/"} {
		if !strings.Contains(sc, want) {
			t.Errorf("cookie lacks %s", want)
		}
	}
	if strings.Contains(sc, "Secure") {
		t.Error("Secure must not be set over plain HTTP (D-07)")
	}
	if strings.Contains(string(b), strings.SplitN(strings.TrimPrefix(sc, "schleuse_session="), ";", 2)[0]) {
		t.Error("session token leaked into the JSON body")
	}
}

func TestLoginErrors(t *testing.T) {
	h := newHarness(t)
	_ = auth.New(h.st, nil).CreateAdmin(context.Background(), adminPW)

	if b := h.expect("POST", "/api/auth/login", map[string]string{"password": "falsch-falsch-falsch"}, 401); errCode(b) != "invalid_password" {
		t.Error("wrong pw: unexpected response")
	}
	// Form posts (cross-site CSRF vector) are rejected.
	resp, b := h.do("POST", "/api/auth/login", "password="+adminPW, "Content-Type", "application/x-www-form-urlencoded")
	if resp.StatusCode != 400 || errCode(b) != "unsupported_media_type" {
		t.Errorf("form login: %d", resp.StatusCode)
	}
	if b := h.expect("POST", "/api/auth/login", `{"password":"x","admin":true}`, 400); errCode(b) != "invalid_json" {
		t.Error("unknown field: unexpected response")
	}
	for range 4 {
		h.do("POST", "/api/auth/login", map[string]string{"password": "falsch-falsch-falsch"})
	}
	resp, _ = h.do("POST", "/api/auth/login", map[string]string{"password": adminPW})
	if resp.StatusCode != 429 || resp.Header.Get("Retry-After") == "" {
		t.Errorf("rate limit: %d", resp.StatusCode)
	}
}

func TestProtectedEndpointsNeedSession(t *testing.T) {
	h := newHarness(t)
	for _, ep := range [][2]string{
		{"GET", "/api/devices"}, {"POST", "/api/devices"}, {"GET", "/api/status"},
		{"GET", "/api/events"}, {"GET", "/api/settings"}, {"GET", "/api/backup"},
		{"DELETE", "/api/devices/1"}, {"POST", "/api/auth/logout-all"},
	} {
		resp, _ := h.do(ep[0], ep[1], nil)
		if resp.StatusCode != 401 {
			t.Errorf("%s %s without session: %d", ep[0], ep[1], resp.StatusCode)
		}
	}
}

func TestCSRFRequired(t *testing.T) {
	h := newHarness(t)
	h.login()
	csrf := h.csrf
	h.csrf = ""
	resp, b := h.do("POST", "/api/devices", map[string]string{"name": "x", "kind": "phone", "mode": "full"})
	if resp.StatusCode != 403 || errCode(b) != "csrf" {
		t.Fatalf("missing csrf: %d", resp.StatusCode)
	}
	h.csrf = "falsch"
	if resp, _ := h.do("POST", "/api/devices", map[string]string{"name": "x", "kind": "phone", "mode": "full"}); resp.StatusCode != 403 {
		t.Fatalf("wrong csrf: %d", resp.StatusCode)
	}
	h.csrf = ""
	h.expect("GET", "/api/devices", nil, 200) // GET needs no token
	h.csrf = csrf
	h.expect("POST", "/api/devices", map[string]string{"name": "x", "kind": "phone", "mode": "full"}, 201)
}

func TestHostCheck(t *testing.T) {
	h := newHarness(t)
	resp, b := h.do("GET", "/api/health", nil, "Host", "evil.example:8787")
	if resp.StatusCode != http.StatusMisdirectedRequest || errCode(b) != "wrong_host" {
		t.Fatalf("foreign host: %d", resp.StatusCode)
	}
	resp, _ = h.do("GET", "/", nil, "Host", "evil.example")
	if resp.StatusCode != http.StatusMisdirectedRequest {
		t.Fatal("static files must be protected too")
	}
}

func TestDeviceLifecycle(t *testing.T) {
	h := newHarness(t)
	h.login()

	resp, b := h.do("POST", "/api/devices", map[string]string{"name": "iPhone", "kind": "phone", "mode": "full"})
	if resp.StatusCode != 201 {
		t.Fatalf("create: %d", resp.StatusCode)
	}
	if resp.Header.Get("Cache-Control") != "no-store" {
		t.Error("setup response must not be cached")
	}
	var created deviceWithSetup
	_ = json.Unmarshal(b, &created)
	if created.Device.ID == nil || created.Device.IPv4 != "10.66.0.10" || created.Device.Status != "never" {
		t.Fatalf("created device %+v", created.Device)
	}
	if !strings.Contains(created.Setup.Config, "[Interface]") || !strings.HasPrefix(created.Setup.QRSVG, "<svg") ||
		created.Setup.Filename != "schleuse.conf" {
		t.Fatal("setup incomplete")
	}
	id := *created.Device.ID
	path := "/api/devices/" + jsonNum(id)

	// The private key is only in this one response.
	priv := lineValue(created.Setup.Config, "PrivateKey")
	for _, p := range []string{"/api/devices", path} {
		if _, b := h.do("GET", p, nil); strings.Contains(string(b), priv) {
			t.Fatalf("private key visible again via %s", p)
		}
	}

	if b := h.expect("POST", "/api/devices", map[string]string{"name": "iphone", "kind": "phone", "mode": "full"}, 409); errCode(b) != "device_name_taken" {
		t.Error("duplicate: unexpected response")
	}
	if b := h.expect("POST", "/api/devices", map[string]string{"name": "", "kind": "phone", "mode": "full"}, 400); errCode(b) != "invalid_name" {
		t.Error("empty name: unexpected response")
	}

	b = h.expect("PATCH", path, map[string]any{"name": "Leons iPhone", "paused": true}, 200)
	var dev deviceJSON
	_ = json.Unmarshal(b, &dev)
	if dev.Name != "Leons iPhone" || dev.Status != "paused" {
		t.Errorf("patch: %+v", dev)
	}

	b = h.expect("POST", path+"/reissue", map[string]string{"mode": "vpn_only"}, 200)
	var re deviceWithSetup
	_ = json.Unmarshal(b, &re)
	if re.Device.PublicKey == created.Device.PublicKey || *re.Device.Mode != "vpn_only" {
		t.Errorf("reissue: %+v", re.Device)
	}
	h.expect("POST", path+"/reissue", nil, 200) // body is optional

	h.expect("DELETE", path, nil, 204)
	if b := h.expect("GET", path, nil, 404); errCode(b) != "device_not_found" {
		t.Error("after delete: unexpected response")
	}
	h.expect("GET", "/api/devices/abc", nil, 404)
}

func TestWireGuardDownIsAClearError(t *testing.T) {
	h := newHarness(t)
	h.login()
	h.mock.FailNext(io.ErrUnexpectedEOF)
	b := h.expect("POST", "/api/devices", map[string]string{"name": "x", "kind": "phone", "mode": "full"}, 503)
	if errCode(b) != "wireguard_down" {
		t.Errorf("code %s", errCode(b))
	}
	var n int
	_ = h.st.DB.QueryRow(`SELECT count(*) FROM devices`).Scan(&n)
	if n != 0 {
		t.Fatal("half-created device after wg failure")
	}
}

func TestStatusTrafficSettings(t *testing.T) {
	h := newHarness(t)
	h.login()
	h.expect("POST", "/api/devices", map[string]string{"name": "A", "kind": "phone", "mode": "full"}, 201)

	b := h.expect("GET", "/api/status", nil, 200)
	var st statusJSON
	_ = json.Unmarshal(b, &st)
	if !st.WireGuard.Up || st.Devices.Total != 1 || st.Checks.DNS != "ok" || !st.EndpointConfigured {
		t.Errorf("status %+v", st)
	}

	b = h.expect("GET", "/api/stats/traffic?range=7d", nil, 200)
	var tr struct {
		Bucket string      `json:"bucket"`
		Points []pointJSON `json:"points"`
	}
	_ = json.Unmarshal(b, &tr)
	if tr.Bucket != "day" || len(tr.Points) != 7 {
		t.Errorf("traffic %+v", tr)
	}
	h.expect("GET", "/api/stats/traffic?range=1y", nil, 400)
	h.expect("GET", "/api/stats/traffic?device=999", nil, 404)

	b = h.expect("PATCH", "/api/settings", map[string]any{"endpoint": "vpn.example.org:51820", "theme": "dark"}, 200)
	var s settingsJSON
	_ = json.Unmarshal(b, &s)
	if s.Endpoint != "vpn.example.org:51820" || s.Theme != "dark" || s.Network.IPv6 != "fdd2:8840:f04b::/64" {
		t.Errorf("settings %+v", s)
	}
	if b := h.expect("PATCH", "/api/settings", map[string]any{"mtu": 50}, 400); errCode(b) != "invalid_mtu" {
		t.Error("bad mtu: unexpected response")
	}
}

func TestPasswordChangeAndLogoutAll(t *testing.T) {
	h := newHarness(t)
	h.login()
	if b := h.expect("PUT", "/api/auth/password", map[string]string{"current": adminPW, "new": "kurz"}, 400); errCode(b) != "weak_password" {
		t.Error("weak: unexpected response")
	}
	h.expect("PUT", "/api/auth/password", map[string]string{"current": adminPW, "new": "noch-ein-langes-passwort"}, 204)
	h.expect("GET", "/api/devices", nil, 200) // own session survives
	h.expect("POST", "/api/auth/logout-all", nil, 204)
	h.expect("GET", "/api/devices", nil, 401)
}

func TestBackupDownload(t *testing.T) {
	h := newHarness(t)
	h.login()
	h.expect("POST", "/api/devices", map[string]string{"name": "A", "kind": "phone", "mode": "full"}, 201)
	resp, b := h.do("GET", "/api/backup", nil)
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("unexpected backup response: %d", resp.StatusCode)
	}
	if !bytes.HasPrefix(b, []byte("SQLite format 3\x00")) {
		t.Fatal("not a SQLite file")
	}
	path := filepath.Join(t.TempDir(), "b.db")
	_ = os.WriteFile(path, b, 0o600)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM devices`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("backup content: n=%d err=%v", n, err)
	}
}

func TestEventsStream(t *testing.T) {
	h := newHarness(t)
	h.login()
	h.expect("POST", "/api/devices", map[string]string{"name": "A", "kind": "phone", "mode": "full"}, 201)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", h.srv.URL+"/api/events", nil)
	resp, err := h.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("content type %q", resp.Header.Get("Content-Type"))
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	snapshots := 0
	for sc.Scan() && snapshots < 2 {
		line := sc.Text()
		if data, ok := strings.CutPrefix(line, "data: "); ok && data != "{}" {
			var snap snapshotJSON
			if err := json.Unmarshal([]byte(data), &snap); err != nil {
				t.Fatalf("bad snapshot: %v", err)
			}
			if len(snap.Devices) != 1 || snap.Status.Devices.Total != 1 {
				t.Fatalf("snapshot content %+v", snap)
			}
			snapshots++
		}
	}
	if snapshots < 2 {
		t.Fatalf("got %d snapshots, err %v", snapshots, sc.Err())
	}

	// Logging out everywhere ends the stream.
	h.expect("POST", "/api/auth/logout-all", nil, 204)
	sawLogout := false
	for sc.Scan() {
		if sc.Text() == "event: logout" {
			sawLogout = true
			break
		}
	}
	if !sawLogout {
		t.Fatal("stream not closed after logout")
	}
}

func TestStaticAndHeaders(t *testing.T) {
	h := newHarness(t)
	resp, b := h.do("GET", "/geraete/5", nil)
	if resp.StatusCode != 200 || !strings.Contains(string(b), "<title>app</title>") {
		t.Fatalf("client route: %d", resp.StatusCode)
	}
	if !strings.Contains(resp.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Error("CSP missing")
	}
	resp, _ = h.do("GET", "/assets/app-1.js", nil)
	if !strings.Contains(resp.Header.Get("Cache-Control"), "immutable") {
		t.Error("assets not cached")
	}
	resp, b = h.do("GET", "/api/nope", nil)
	if resp.StatusCode != 404 || errCode(b) != "not_found" {
		t.Errorf("unknown api route: %d", resp.StatusCode)
	}
}

func TestNoSecretsInLogs(t *testing.T) {
	h := newHarness(t)
	h.login()
	_, b := h.do("POST", "/api/devices", map[string]string{"name": "A", "kind": "phone", "mode": "full"})
	var c deviceWithSetup
	_ = json.Unmarshal(b, &c)
	h.do("POST", "/api/auth/login", map[string]string{"password": "falsch-falsch-falsch"})
	h.mock.FailNext(io.ErrUnexpectedEOF)
	h.do("POST", "/api/devices", map[string]string{"name": "B", "kind": "phone", "mode": "full"})

	logs := h.logs.String()
	for name, secret := range map[string]string{
		"private key":    lineValue(c.Setup.Config, "PrivateKey"),
		"preshared key":  lineValue(c.Setup.Config, "PresharedKey"),
		"admin password": adminPW,
		"wrong password": "falsch-falsch-falsch",
		"csrf token":     h.csrf,
	} {
		if strings.Contains(logs, secret) {
			t.Errorf("%s found in logs", name)
		}
	}
}

func jsonNum(n int64) string { b, _ := json.Marshal(n); return string(b) }

func lineValue(cfg, key string) string {
	for line := range strings.SplitSeq(cfg, "\n") {
		if k, v, ok := strings.Cut(line, " = "); ok && k == key {
			return v
		}
	}
	return "\x00missing"
}
