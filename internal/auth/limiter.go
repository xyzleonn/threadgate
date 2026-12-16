package auth

import (
	"slices"
	"sync"
	"time"
)

// limiter counts password attempts per client and globally in a sliding
// window. An attempt is recorded before the password is checked, so that
// parallel requests cannot slip past the limit; a success takes it back.
// It is in memory only: a restart resets it, which is acceptable for one
// admin.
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

// take records an attempt and reports whether it may proceed. If not,
// nothing is recorded and it returns how long to wait.
func (l *limiter) take(client string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.prune(now)
	if c := l.clients[client]; len(c) >= l.perClient {
		return false, c[0].Add(l.window).Sub(now)
	}
	if len(l.all) >= l.global {
		return false, l.all[0].Add(l.window).Sub(now)
	}
	l.clients[client] = append(l.clients[client], now)
	l.all = append(l.all, now)
	return true, 0
}

// succeed clears the client's history and takes the successful attempt out
// of the global count.
func (l *limiter) succeed(client string, at time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.clients, client)
	if i := slices.IndexFunc(l.all, at.Equal); i >= 0 {
		l.all = slices.Delete(l.all, i, i+1)
	}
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
