package syscheck

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeProc(t *testing.T, root, v4, v6 string) {
	t.Helper()
	for path, v := range map[string]string{
		"sys/net/ipv4/ip_forward":          v4,
		"sys/net/ipv6/conf/all/forwarding": v6,
	} {
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(v+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestForwarding(t *testing.T) {
	root := t.TempDir()
	l := &Linux{ProcRoot: root}
	if got := l.forwarding(); got != Unknown {
		t.Errorf("missing files: %s", got)
	}
	writeProc(t, root, "1", "0")
	if got := l.forwarding(); got != Fail {
		t.Errorf("ipv6 off: %s", got)
	}
	writeProc(t, root, "1", "1")
	if got := l.forwarding(); got != OK {
		t.Errorf("both on: %s", got)
	}
}

func TestCacheAndUnconfiguredDNS(t *testing.T) {
	root := t.TempDir()
	writeProc(t, root, "1", "1")
	now := time.Unix(0, 0)
	l := &Linux{ProcRoot: root, CacheFor: 30 * time.Second, Now: func() time.Time { return now }}
	r := l.Check(context.Background())
	if r.DNS != Unknown || r.Forwarding != OK {
		t.Fatalf("unexpected %+v", r)
	}
	writeProc(t, root, "0", "0")
	if l.Check(context.Background()).Forwarding != OK {
		t.Error("cache not used")
	}
	now = now.Add(31 * time.Second)
	if l.Check(context.Background()).Forwarding != Fail {
		t.Error("cache not refreshed")
	}
}
