package vpnclient

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestProbeAcceptsOnlyAHealthyServer(t *testing.T) {
	// A proxy answering for the server must not count as an answer.
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	for body, ok := range map[string]bool{
		`{"status":"ok","wireguard":"up"}`:         true,
		`{"status":"degraded","wireguard":"down"}`: false,
		`{"status":"ok","wireguard":"down"}`:       false,
		`{"status":"degraded","wireguard":"up"}`:   false,
		`{}`:                                       false, `invalid`: false,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/health" {
				t.Errorf("path %s", r.URL.Path)
			}
			_, _ = w.Write([]byte(body))
		}))
		p := &Prober{Addr: strings.TrimPrefix(srv.URL, "http://")}
		if _, err := p.Probe(t.Context()); (err == nil) != ok {
			t.Errorf("%s: err = %v", body, err)
		}
		srv.Close()
		if _, err := p.Probe(t.Context()); err == nil {
			t.Error("closed server counts as healthy")
		}
	}
}

func TestProbeDoesNotFollowRedirects(t *testing.T) {
	healthy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status":"ok","wireguard":"up"}`))
	}))
	defer healthy.Close()
	portal := httptest.NewServer(http.RedirectHandler(healthy.URL, http.StatusFound))
	defer portal.Close()
	if _, err := (&Prober{Addr: strings.TrimPrefix(portal.URL, "http://")}).Probe(t.Context()); err == nil {
		t.Error("followed a redirect to another server")
	}
}

func TestRouteMustUseTheTunnel(t *testing.T) {
	loopback, other := netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("10.66.0.12")
	p := &Prober{Addr: "127.0.0.1:8787"}
	p.InterfaceAddrs = func(string) ([]netip.Addr, error) { return []netip.Addr{other, loopback}, nil }
	if a, ok := p.LocalAddr(t.Context(), "x"); !ok || a != loopback {
		t.Errorf("route through the interface not recognised: %v", a)
	}
	p.InterfaceAddrs = func(string) ([]netip.Addr, error) { return []netip.Addr{other}, nil }
	if _, ok := p.LocalAddr(t.Context(), "x"); ok {
		t.Error("route past the interface counts as tunnel")
	}
	p.InterfaceAddrs = func(string) ([]netip.Addr, error) { return nil, errors.New("gone") }
	if _, ok := p.LocalAddr(t.Context(), "x"); ok {
		t.Error("missing interface counts as tunnel")
	}
}
