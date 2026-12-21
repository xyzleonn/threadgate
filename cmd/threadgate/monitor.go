package main

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"schleuse/internal/vpnclient"
)

const (
	pollTimeout = 5 * time.Second
	probeEvery  = 3 * time.Second
)

// monitor follows the tunnel and decides whether the connection is proven.
// The dashboard and watch share it. Only poll and the function returned by
// startProbe may run in other goroutines; both leave the state alone.
type monitor struct {
	ctx        context.Context
	vpn        tunnel
	probe      prober
	ks         killSwitch
	probeEvery time.Duration
	counters   func(iface string) (vpnclient.Counters, error)
	now        func() time.Time

	loaded  bool // the first poll is through
	pollErr error
	tunnel  vpnclient.Tunnel
	addr    netip.Addr
	routeOK bool
	upSince time.Time // when we first saw this tunnel
	watched bool      // we saw it come up, so upSince is its real start

	// generation counts tunnels. An answer that was on its way when the
	// tunnel changed proves nothing about the new one.
	generation int
	probing    bool
	probedAt   time.Time
	repliedAt  time.Time // zero: no answer yet
	latency    time.Duration
	unhealthy  bool

	total   vpnclient.Counters
	totalAt time.Time // zero: no reading of this tunnel yet

	// killSwitch is the last known state: a failed reading does not mean off.
	killSwitch vpnclient.KillSwitchState
}

type pollMsg struct {
	tunnel   vpnclient.Tunnel
	addr     netip.Addr
	routeOK  bool
	counters *vpnclient.Counters
	err      error

	killSwitch vpnclient.KillSwitchState
}

type replyMsg struct {
	generation int
	latency    time.Duration
	err        error
}

func newMonitor(ctx context.Context, vpn tunnel, probe prober, ks killSwitch) *monitor {
	return &monitor{ctx: ctx, vpn: vpn, probe: probe, ks: ks, probeEvery: probeEvery,
		counters: vpnclient.ReadCounters, now: wallClock}
}

// wallClock drops the monotonic reading: that clock stands still while the PC
// sleeps, and an answer from before would still count as fresh afterwards.
func wallClock() time.Time { return time.Now().Round(0) }

// poll reads everything that is available without waiting for the server.
func (m *monitor) poll() pollMsg {
	ctx, cancel := context.WithTimeout(m.ctx, pollTimeout)
	defer cancel()
	ks, _ := m.ks.State(ctx)
	t, err := m.vpn.Tunnel(ctx)
	if err != nil {
		return pollMsg{err: timeoutError(err), killSwitch: ks}
	}
	msg := pollMsg{tunnel: t, killSwitch: ks}
	if t.State == vpnclient.Connected {
		msg.addr, msg.routeOK = m.probe.LocalAddr(ctx, t.Interface)
		if c, err := m.counters(t.Interface); err == nil {
			msg.counters = &c
		}
	}
	return msg
}

// apply takes over a poll and returns the traffic since the last one.
func (m *monitor) apply(msg pollMsg) vpnclient.Rates {
	now := m.now()
	if msg.err != nil || msg.tunnel != m.tunnel {
		m.generation++
		m.probing = false
		m.probedAt, m.repliedAt, m.totalAt = time.Time{}, time.Time{}, time.Time{}
		m.unhealthy = false
		m.upSince, m.watched = now, m.loaded && m.pollErr == nil && msg.err == nil
	}
	m.loaded, m.pollErr, m.tunnel = true, msg.err, msg.tunnel
	m.addr, m.routeOK = msg.addr, msg.routeOK
	if msg.killSwitch != vpnclient.KillSwitchUnknown {
		m.killSwitch = msg.killSwitch
	}
	if !msg.routeOK {
		// Answers from before or on their way may have bypassed the tunnel.
		m.generation++
		m.probing, m.repliedAt = false, time.Time{}
	}

	var rates vpnclient.Rates
	if msg.counters != nil {
		if !m.totalAt.IsZero() {
			rates = msg.counters.Since(m.total, now.Sub(m.totalAt))
		}
		m.total, m.totalAt = *msg.counters, now
	}
	return rates
}

// startProbe returns the question to the server if it is time for one.
func (m *monitor) startProbe() func() replyMsg {
	if m.tunnel.State != vpnclient.Connected || !m.routeOK || m.probing {
		return nil
	}
	now := m.now()
	if wait := now.Sub(m.probedAt); !m.repliedAt.IsZero() && wait >= 0 && wait < m.probeEvery {
		return nil
	}
	m.probing, m.probedAt = true, now
	generation := m.generation
	return func() replyMsg {
		d, err := m.probe.Probe(m.ctx)
		return replyMsg{generation, d, err}
	}
}

func (m *monitor) reply(msg replyMsg) {
	if msg.generation != m.generation {
		return
	}
	m.probing = false
	m.unhealthy = errors.Is(msg.err, vpnclient.ErrUnhealthy)
	if msg.err == nil && m.routeOK {
		m.repliedAt, m.latency = m.now(), msg.latency
	}
}

func (m *monitor) currentPhase() vpnclient.Phase {
	now := m.now()
	return vpnclient.Observation{
		State: m.tunnel.State, Replied: !m.repliedAt.IsZero(), ReplyAge: now.Sub(m.repliedAt),
		UpFor: now.Sub(m.upSince), BadRoute: !m.routeOK, Unhealthy: m.unhealthy,
	}.Phase()
}
