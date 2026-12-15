package auth

import (
	"sync"
	"time"
)

// limiter counts failed logins per client and globally in a sliding
// window. Successful logins clear the client's history. It is in memory
// only: a restart resets it, which is acceptable for one admin.
type limiter struct {
	mu        sync.Mutex
	window    time.Duration
	perClient int
	global    int
	clients   map[string][]time.Time
	all       []time.Time
}

func newLimiter(window time.Duration, perClient, global int) *limiter {
	return &limiter{
		window:    window,
		perClient: perClient,
		global:    global,
		clients:   map[string][]time.Time{},
	}
}

// allow reports whether a login attempt may proceed. If not, it returns
// how long to wait.
func (l *limiter) allow(client string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.prune(now)
	if c := l.clients[client]; len(c) >= l.perClient {
		return false, c[0].Add(l.window).Sub(now)
	}
	if len(l.all) >= l.global {
		return false, l.all[0].Add(l.window).Sub(now)
	}
	return true, 0
}

func (l *limiter) fail(client string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.clients[client] = append(l.clients[client], now)
	l.all = append(l.all, now)
}

func (l *limiter) succeed(client string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.clients, client)
}

func (l *limiter) prune(now time.Time) {
	cutoff := now.Add(-l.window)
	keep := func(ts []time.Time) []time.Time {
		i := 0
		for i < len(ts) && !ts[i].After(cutoff) {
			i++
		}
		return ts[i:]
	}
	for k, ts := range l.clients {
		if ts = keep(ts); len(ts) == 0 {
			delete(l.clients, k)
		} else {
			l.clients[k] = ts
		}
	}
	l.all = keep(l.all)
}
