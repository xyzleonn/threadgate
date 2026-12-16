package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealth(t *testing.T) {
	for _, c := range []struct {
		body string
		code int
		ok   bool
	}{
		{`{"status":"ok","version":"1","wireguard":"up"}`, 200, true},
		{`{"status":"ok","version":"1","wireguard":"down"}`, 200, false},
		{`nope`, 200, false},
		{`{}`, 500, false},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(c.code)
			_, _ = io.WriteString(w, c.body)
		}))
		err := healthCmd([]string{"-url", srv.URL}, io.Discard, io.Discard)
		srv.Close()
		if (err == nil) != c.ok {
			t.Errorf("%s (%d): err = %v", c.body, c.code, err)
		}
	}
}
