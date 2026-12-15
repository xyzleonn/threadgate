package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestParseListen(t *testing.T) {
	ok := []string{"127.0.0.1:8787", "127.0.0.1:8787,10.66.0.1:8787", "[::1]:8787"}
	for _, s := range ok {
		if _, err := parseListen(s); err != nil {
			t.Errorf("%q: unexpected error %v", s, err)
		}
	}
	bad := []string{"0.0.0.0:8787", ":8787", "[::]:8787", "localhost:8787", "127.0.0.1"}
	for _, s := range bad {
		if _, err := parseListen(s); err == nil {
			t.Errorf("%q: expected an error", s)
		}
	}
}

func TestRunVersionAndUnknown(t *testing.T) {
	var out, errOut bytes.Buffer
	if err := run([]string{"version"}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != version {
		t.Errorf("version output %q", out.String())
	}
	if err := run([]string{"bogus"}, &out, &errOut); err == nil {
		t.Error("unknown command should fail")
	}
	if err := run(nil, &out, &errOut); err == nil {
		t.Error("no command should fail")
	}
}
