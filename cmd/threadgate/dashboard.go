package main

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"schleuse/internal/vpnclient"
)

const (
	pollEvery  = time.Second
	maxHistory = 600
	maxEvents  = 50
)

// dashboard is the state of the terminal dashboard. Bubble Tea calls Update
// and View from one goroutine; everything that may block runs in a command.
type dashboard struct {
	*monitor
	leaks         leakChecker
	width, height int

	rates    vpnclient.Rates
	down, up []float64 // one value per poll, newest last

	action string // running command, shown instead of the state
	phase  vpnclient.Phase
	known  bool                      // phase was recorded at least once
	guard  vpnclient.KillSwitchState // last recorded
	events []event
}

type event struct {
	at   time.Time
	text string
	tone tone
}

type (
	tickMsg   struct{}
	actionMsg struct{ err error }
)

func newDashboard(ctx context.Context, vpn tunnel, probe prober, ks killSwitch, leaks leakChecker) *dashboard {
	return &dashboard{monitor: newMonitor(ctx, vpn, probe, ks), leaks: leaks}
}

// runDashboard shows the dashboard until the user quits. The VPN stays as it is.
func runDashboard(ctx context.Context, vpn tunnel, probe prober, ks killSwitch, leaks leakChecker) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	_, err := tea.NewProgram(newDashboard(ctx, vpn, probe, ks, leaks), tea.WithContext(ctx)).Run()
	if errors.Is(err, tea.ErrInterrupted) || errors.Is(err, tea.ErrProgramKilled) && ctx.Err() != nil {
		return nil
	}
	return err
}

func (m *dashboard) Init() tea.Cmd { return m.pollCmd }

func (m *dashboard) pollCmd() tea.Msg { return m.poll() }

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
		case "k":
			cmd = m.toggleKillSwitch()
		case "l":
			cmd = m.checkLeaks()
		}
	case tickMsg:
		return m, m.pollCmd
	case pollMsg:
		m.rates = m.apply(msg)
		m.down = push(m.down, m.rates.Down)
		m.up = push(m.up, m.rates.Up)
		var ask tea.Cmd
		if probe := m.startProbe(); probe != nil {
			ask = func() tea.Msg { return probe() }
		}
		cmd = tea.Batch(ask, tea.Tick(pollEvery, func(time.Time) tea.Msg { return tickMsg{} }))
	case replyMsg:
		m.reply(msg)
	case leakMsg:
		m.recordLeaks(msg)
	case actionMsg:
		m.action = ""
		if msg.err != nil {
			m.record(msg.err.Error(), toneBad)
		}
	}
	m.recordPhase()
	m.recordKillSwitch()
	return m, cmd
}

func push(history []float64, v float64) []float64 {
	history = append(history, v)
	return history[max(0, len(history)-maxHistory):]
}

func (m *dashboard) toggle() tea.Cmd {
	if m.action != "" || !m.loaded || m.pollErr != nil {
		return nil
	}
	run := m.vpn.Connect
	switch m.tunnel.State {
	case vpnclient.Connected, vpnclient.Connecting:
		run = func(ctx context.Context) error { return disconnect(ctx, m.vpn, m.ks) }
		m.action = "Trennt …"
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

func (m *dashboard) toggleKillSwitch() tea.Cmd {
	if m.action != "" || !m.loaded {
		return nil
	}
	switch {
	case m.killSwitch == vpnclient.KillSwitchOn:
		m.action = "Kill Switch geht aus …"
		return func() tea.Msg { return actionMsg{releaseKillSwitch(m.ctx, m.ks)} }
	case m.killSwitch == vpnclient.KillSwitchMissing:
		m.record("Kill Switch ist nicht installiert", toneWarn)
	case m.killSwitch == vpnclient.KillSwitchUnknown:
		m.record("Zustand des Kill Switch unbekannt", toneBad)
	case m.pollErr != nil || m.currentPhase() != vpnclient.PhaseSecured:
		m.record("Kill Switch geht erst bei „Gesichert“", toneWarn)
	default:
		m.action = "Kill Switch geht an …"
		return func() tea.Msg { return actionMsg{enableKillSwitch(m.ctx, m.vpn, m.probe, m.ks, killSwitchRetry)} }
	}
	return nil
}

func (m *dashboard) recordKillSwitch() {
	before := m.guard
	m.guard = m.killSwitch
	switch {
	case before == m.guard:
	case m.guard == vpnclient.KillSwitchOn:
		m.record("Kill Switch an", toneGood)
	case before == vpnclient.KillSwitchOn:
		m.record("Kill Switch aus", toneMuted)
	}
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
