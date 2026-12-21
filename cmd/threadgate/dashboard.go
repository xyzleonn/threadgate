package main

import (
	"context"
	"errors"
	"net/netip"
	"time"

	tea "charm.land/bubbletea/v2"

	"schleuse/internal/vpnclient"
)

const (
	pollEvery   = time.Second
	pollTimeout = 5 * time.Second
	probeEvery  = 3 * time.Second
	maxHistory  = 600
	maxEvents   = 50
)

// dashboard is the state of the terminal dashboard. Bubble Tea calls Update
// and View from one goroutine; everything that may block runs in a command.
type dashboard struct {
	ctx      context.Context
	vpn      tunnel
	probe    prober
	counters func(iface string) (vpnclient.Counters, error)
	now      func() time.Time

	width, height int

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

	total    vpnclient.Counters
	totalAt  time.Time // zero: no reading of this tunnel yet
	rates    vpnclient.Rates
	down, up []float64 // one value per poll, newest last

	action string // running command, shown instead of the state
	phase  vpnclient.Phase
	known  bool // phase was recorded at least once
	events []event
}

type event struct {
	at   time.Time
	text string
	tone tone
}

type (
	tickMsg struct{}
	pollMsg struct {
		tunnel   vpnclient.Tunnel
		addr     netip.Addr
		routeOK  bool
		counters *vpnclient.Counters
		err      error
	}
	replyMsg struct {
		generation int
		latency    time.Duration
		err        error
	}
	actionMsg struct{ err error }
)

func newDashboard(ctx context.Context, vpn tunnel, probe prober) *dashboard {
	return &dashboard{ctx: ctx, vpn: vpn, probe: probe, counters: vpnclient.ReadCounters, now: wallClock}
}

// wallClock drops the monotonic reading: that clock stands still while the PC
// sleeps, and an answer from before would still count as fresh afterwards.
func wallClock() time.Time { return time.Now().Round(0) }

// runDashboard shows the dashboard until the user quits. The VPN stays as it is.
func runDashboard(ctx context.Context, vpn tunnel, probe prober) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	_, err := tea.NewProgram(newDashboard(ctx, vpn, probe), tea.WithContext(ctx)).Run()
	if errors.Is(err, tea.ErrInterrupted) || errors.Is(err, tea.ErrProgramKilled) && ctx.Err() != nil {
		return nil
	}
	return err
}

func (m *dashboard) Init() tea.Cmd { return m.poll }

func (m *dashboard) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "c":
			cmd = m.toggle()
		}
	case tickMsg:
		return m, m.poll
	case pollMsg:
		m.apply(msg)
		cmd = tea.Batch(m.startProbe(), tea.Tick(pollEvery, func(time.Time) tea.Msg { return tickMsg{} }))
	case replyMsg:
		m.reply(msg)
	case actionMsg:
		m.action = ""
		if msg.err != nil {
			m.record(msg.err.Error(), toneBad)
		}
	}
	m.recordPhase()
	return m, cmd
}

// poll reads everything that is available without waiting for the server.
func (m *dashboard) poll() tea.Msg {
	ctx, cancel := context.WithTimeout(m.ctx, pollTimeout)
	defer cancel()
	t, err := m.vpn.Tunnel(ctx)
	if err != nil {
		return pollMsg{err: timeoutError(err)}
	}
	msg := pollMsg{tunnel: t}
	if t.State == vpnclient.Connected {
		msg.addr, msg.routeOK = m.probe.LocalAddr(ctx, t.Interface)
		if c, err := m.counters(t.Interface); err == nil {
			msg.counters = &c
		}
	}
	return msg
}

func (m *dashboard) apply(msg pollMsg) {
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
	if !msg.routeOK {
		// Answers from before or on their way may have bypassed the tunnel.
		m.generation++
		m.probing, m.repliedAt = false, time.Time{}
	}

	m.rates = vpnclient.Rates{}
	if msg.counters != nil {
		if !m.totalAt.IsZero() {
			m.rates = msg.counters.Since(m.total, now.Sub(m.totalAt))
		}
		m.total, m.totalAt = *msg.counters, now
	}
	m.down = push(m.down, m.rates.Down)
	m.up = push(m.up, m.rates.Up)
}

func push(history []float64, v float64) []float64 {
	history = append(history, v)
	return history[max(0, len(history)-maxHistory):]
}

func (m *dashboard) startProbe() tea.Cmd {
	if m.tunnel.State != vpnclient.Connected || !m.routeOK || m.probing {
		return nil
	}
	now := m.now()
	if wait := now.Sub(m.probedAt); !m.repliedAt.IsZero() && wait >= 0 && wait < probeEvery {
		return nil
	}
	m.probing, m.probedAt = true, now
	generation := m.generation
	return func() tea.Msg {
		d, err := m.probe.Probe(m.ctx)
		return replyMsg{generation, d, err}
	}
}

func (m *dashboard) reply(msg replyMsg) {
	if msg.generation != m.generation {
		return
	}
	m.probing = false
	m.unhealthy = errors.Is(msg.err, vpnclient.ErrUnhealthy)
	if msg.err == nil && m.routeOK {
		m.repliedAt, m.latency = m.now(), msg.latency
	}
}

func (m *dashboard) toggle() tea.Cmd {
	if m.action != "" || !m.loaded || m.pollErr != nil {
		return nil
	}
	run := m.vpn.Connect
	switch m.tunnel.State {
	case vpnclient.Connected, vpnclient.Connecting:
		run, m.action = m.vpn.Disconnect, "Trennt …"
	case vpnclient.Disconnected:
		m.action = "Verbindet …"
	default:
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, commandTimeout)
		defer cancel()
		return actionMsg{timeoutError(run(ctx))}
	}
}

func (m *dashboard) currentPhase() vpnclient.Phase {
	now := m.now()
	return vpnclient.Observation{
		State: m.tunnel.State, Replied: !m.repliedAt.IsZero(), ReplyAge: now.Sub(m.repliedAt),
		UpFor: now.Sub(m.upSince), BadRoute: !m.routeOK, Unhealthy: m.unhealthy,
	}.Phase()
}

// recordPhase writes lasting changes into the event list. Passing states
// would only fill it up.
func (m *dashboard) recordPhase() {
	if !m.loaded || m.pollErr != nil {
		if m.pollErr != nil && m.known {
			m.record(m.pollErr.Error(), toneBad)
			m.known = false
		}
		return
	}
	p := m.currentPhase()
	switch p {
	case vpnclient.PhaseChecking, vpnclient.PhaseConnecting, vpnclient.PhaseDisconnecting:
		return
	}
	if m.known && p == m.phase {
		return
	}
	m.phase, m.known = p, true
	text, tone := phaseText(p)
	m.record(text, tone)
}

func (m *dashboard) record(text string, t tone) {
	m.events = append(m.events, event{m.now(), text, t})
	m.events = m.events[max(0, len(m.events)-maxEvents):]
}
