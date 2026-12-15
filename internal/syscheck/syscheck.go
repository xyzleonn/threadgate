// Package syscheck checks the server parts Schleuse depends on but does
// not run itself: IP forwarding and the DNS resolver.
package syscheck

import (
	"context"
	"net"
	"os"
	"strings"
	"sync"
	"time"
)

// State of one check.
type State string

// Check states.
const (
	OK      State = "ok"
	Fail    State = "fail"
	Unknown State = "unknown" // not checkable here (e.g. macOS dev machine)
)

// Result is the outcome of all checks.
type Result struct {
	Forwarding State
	DNS        State
	CheckedAt  time.Time
}

// Checker runs the checks.
type Checker interface {
	Check(ctx context.Context) Result
}

// Static always returns the same result; used with the WireGuard mock.
type Static struct{ R Result }

// Check implements Checker.
func (s Static) Check(context.Context) Result { return s.R }

// Linux checks /proc and queries the resolver. Results are cached so the
// SSE stream does not hammer the resolver.
type Linux struct {
	DNSServer string // e.g. "10.66.0.1:53"
	ProcRoot  string // "/proc" normally; overridable for tests
	CacheFor  time.Duration
	Now       func() time.Time

	mu     sync.Mutex
	cached Result
}

// Check implements Checker.
func (l *Linux) Check(ctx context.Context) Result {
	now := time.Now
	if l.Now != nil {
		now = l.Now
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.cached.CheckedAt.IsZero() && now().Sub(l.cached.CheckedAt) < l.CacheFor {
		return l.cached
	}
	l.cached = Result{
		Forwarding: l.forwarding(),
		DNS:        l.dns(ctx),
		CheckedAt:  now(),
	}
	return l.cached
}

func (l *Linux) forwarding() State {
	root := l.ProcRoot
	if root == "" {
		root = "/proc"
	}
	for _, f := range []string{"sys/net/ipv4/ip_forward", "sys/net/ipv6/conf/all/forwarding"} {
		b, err := os.ReadFile(root + "/" + f) //nolint:gosec // fixed paths below a configured root
		if err != nil {
			return Unknown
		}
		if strings.TrimSpace(string(b)) != "1" {
			return Fail
		}
	}
	return OK
}

func (l *Linux) dns(ctx context.Context) State {
	if l.DNSServer == "" {
		return Unknown
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	r := &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, l.DNSServer)
		},
	}
	// A name that always exists; we only care whether resolving works.
	if _, err := r.LookupHost(ctx, "deb.debian.org"); err != nil {
		return Fail
	}
	return OK
}
