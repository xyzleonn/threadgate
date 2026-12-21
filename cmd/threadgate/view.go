package main

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"schleuse/internal/vpnclient"
)

type tone int

const (
	toneText tone = iota
	toneMuted
	toneAccent
	toneGood
	toneWarn
	toneBad
)

// The colours of the Mac app, as in gatewatch. Plain text keeps the colour of
// the terminal.
var styles = map[tone]lipgloss.Style{
	toneText:   lipgloss.NewStyle(),
	toneMuted:  lipgloss.NewStyle().Foreground(lipgloss.Color("#6B7890")),
	toneAccent: lipgloss.NewStyle().Foreground(lipgloss.Color("#4C8DFF")),
	toneGood:   lipgloss.NewStyle().Foreground(lipgloss.Color("#4ADE80")),
	toneWarn:   lipgloss.NewStyle().Foreground(lipgloss.Color("#E8BA5C")),
	toneBad:    lipgloss.NewStyle().Foreground(lipgloss.Color("#FF95A4")),
}

const (
	minWidth, minHeight = 40, 16
	sideBySide          = 80 // from here the lower panels fit next to each other
	lowerHeight         = 7
	newsFor             = 10 * time.Second
	// quietScale is the least a full graph stands for. Otherwise our own
	// health checks would look like heavy traffic on an idle line.
	quietScale = 16_000
)

// span is a piece of text in one tone; a line is a list of them. Widths are
// counted in runes: everything shown here is one cell wide.
type span struct {
	text string
	tone tone
	bold bool
}
type line []span

func (l line) width() int {
	n := 0
	for _, s := range l {
		n += utf8.RuneCountInString(s.text)
	}
	return n
}

// render cuts or pads the line to exactly this width.
func (l line) render(width int) string {
	var b strings.Builder
	left := width
	for _, s := range l {
		text := cut(s.text, left)
		left -= utf8.RuneCountInString(text)
		if text != "" {
			b.WriteString(styles[s.tone].Bold(s.bold).Render(text))
		}
	}
	return b.String() + strings.Repeat(" ", max(0, left))
}

func cut(s string, width int) string {
	r := []rune(s)
	switch {
	case len(r) <= width:
		return s
	case width <= 0:
		return ""
	}
	return string(r[:width-1]) + "…"
}

// spread puts one line at the left and one at the right edge.
func spread(left, right line, width int) line {
	gap := max(1, width-left.width()-right.width())
	return slices.Concat(left, line{{text: strings.Repeat(" ", gap)}}, right)
}

func (m *dashboard) View() tea.View {
	v := tea.NewView(strings.Join(m.screen(), "\n"))
	v.AltScreen = true
	v.WindowTitle = "Threadgate"
	return v
}

func (m *dashboard) screen() []string {
	w, h := m.width, m.height
	if w <= 0 || h <= 0 {
		return nil
	}
	status := m.status()
	status[0].text = "● " + status[0].text
	if w < minWidth || h < minHeight {
		rows := []string{status.render(w), line{{text: m.help(), tone: toneMuted}}.render(w)}
		return rows[:min(h, len(rows))]
	}
	lower := []string{}
	if w >= sideBySide {
		left := w * 45 / 100
		a, b := m.connectionPanel(left, lowerHeight), m.eventPanel(w-left, lowerHeight)
		for i := range a {
			lower = append(lower, a[i]+b[i])
		}
	} else {
		lower = m.connectionPanel(w, lowerHeight)
	}
	graphs := h - 2 - len(lower)
	upload := max(3, graphs/3)
	rows := []string{spread(line{{" Threadgate", toneAccent, true}}, append(status, span{text: " "}), w).render(w)}
	rows = append(rows, graphPanel("Download", m.down, m.rates.Down, toneAccent, w, graphs-upload)...)
	rows = append(rows, graphPanel("Upload", m.up, m.rates.Up, toneGood, w, upload)...)
	rows = append(rows, lower...)
	return append(rows, m.footer(w).render(w))
}

// footer shows the keys. Without room for the event panel, news come first.
func (m *dashboard) footer(w int) line {
	if n := len(m.events); w < sideBySide && n > 0 {
		if e := m.events[n-1]; m.now().Sub(e.at) < newsFor {
			return line{{" " + e.text, e.tone, false}}
		}
	}
	return line{{text: " " + m.help(), tone: toneMuted}}
}

func (m *dashboard) help() string {
	guard := ""
	switch m.killSwitch {
	case vpnclient.KillSwitchOn:
		guard = "k Kill Switch aus · "
	case vpnclient.KillSwitchOff:
		guard = "k Kill Switch an · "
	}
	switch {
	case m.action != "" || !m.loaded:
	case m.pollErr != nil:
		return guard + "q Schließen"
	case m.tunnel.State == vpnclient.Connected || m.tunnel.State == vpnclient.Connecting:
		if m.tunnel.State == vpnclient.Connected {
			guard += "l Leak-Check · "
		}
		return "c Trennen · " + guard + "q Schließen, VPN bleibt an"
	case m.tunnel.State == vpnclient.Disconnected:
		if m.killSwitch != vpnclient.KillSwitchOn {
			guard = ""
		}
		return "c Verbinden · " + guard + "q Schließen"
	}
	return "q Schließen"
}

// status is the one place that says whether the connection is safe.
func (m *dashboard) status() line {
	switch {
	case !m.loaded:
		return line{{"Lädt …", toneMuted, true}}
	case m.pollErr != nil:
		return line{{m.pollErr.Error(), toneBad, true}}
	case m.action != "":
		return line{{m.action, toneWarn, true}}
	}
	p := m.currentPhase()
	text, t := phaseText(p)
	if p == vpnclient.PhaseSecured {
		text += " · " + milliseconds(m.latency)
	}
	if p == vpnclient.PhaseDisconnected && m.killSwitch == vpnclient.KillSwitchOn {
		text, t = text+" · Internet blockiert", toneWarn
	}
	return line{{text, t, true}}
}

func phaseText(p vpnclient.Phase) (string, tone) {
	switch p {
	case vpnclient.PhaseSecured:
		return "Gesichert", toneGood
	case vpnclient.PhaseChecking:
		return "Prüft …", toneWarn
	case vpnclient.PhaseConnecting:
		return "Verbindet …", toneWarn
	case vpnclient.PhaseDisconnecting:
		return "Trennt …", toneWarn
	case vpnclient.PhaseDisconnected:
		return "Getrennt", toneMuted
	case vpnclient.PhaseMissing:
		return "Kein VPN-Profil", toneWarn
	}
	return "Server antwortet nicht", toneBad
}

func (m *dashboard) connectionPanel(w, h int) []string {
	rows := []line{}
	add := func(label, value string) {
		rows = append(rows, line{{fmt.Sprintf(" %-12s", label), toneMuted, false}, {text: value}})
	}
	switch {
	case !m.loaded || m.pollErr != nil:
	case m.tunnel.State == vpnclient.Missing:
		rows = append(rows, line{{text: " Datei aus dem Panel übernehmen:"}},
			line{{" threadgate import <datei>", toneAccent, false}})
	case m.tunnel.State != vpnclient.Connected && m.killSwitch == vpnclient.KillSwitchOn:
		rows = append(rows, line{{" Kill Switch hält das Internet gesperrt", toneWarn, false}},
			line{{" c verbindet neu, k gibt es frei", toneMuted, false}})
	case m.tunnel.State != vpnclient.Connected:
		rows = append(rows, line{{" Verkehr läuft ohne VPN", toneMuted, false}})
	default:
		if !m.routeOK {
			rows = append(rows, line{{" Route führt am Tunnel vorbei", toneBad, false}})
			break
		}
		add("VPN-Adresse", m.addr.String())
		if m.repliedAt.IsZero() {
			add("Antwort", "noch keine")
		} else {
			add("Antwort", milliseconds(m.latency)+", "+ago(m.now().Sub(m.repliedAt)))
		}
		if m.watched {
			add("Verbunden", "seit "+duration(m.now().Sub(m.upSince)))
		} else {
			add("Verbunden", "vor dem Öffnen")
		}
		if !m.totalAt.IsZero() {
			add("Übertragen", "↓ "+size(float64(m.total.Down))+"  ↑ "+size(float64(m.total.Up)))
		}
		if m.killSwitch == vpnclient.KillSwitchOn {
			add("Kill Switch", "an")
		}
	}
	return box("Verbindung", nil, nil, rows, w, h)
}

func (m *dashboard) eventPanel(w, h int) []string {
	rows := []line{}
	for _, e := range slices.Backward(m.events) { // newest first
		rows = append(rows, line{{e.at.Format(" 15:04:05  "), toneMuted, false}, {e.text, e.tone, false}})
	}
	return box("Ereignisse", nil, nil, rows, w, h)
}

func graphPanel(title string, history []float64, rate float64, t tone, w, h int) []string {
	columns := w - 2
	visible := history[max(0, len(history)-columns):]
	peak := 0.0
	for _, v := range visible {
		peak = max(peak, v)
	}
	rows := make([]line, max(0, h-2))
	for i := range rows {
		rows[i] = line{{graphRow(visible, max(peak, quietScale), columns, len(rows)-1-i, len(rows)), t, false}}
	}
	return box(title, line{{" " + size(rate) + "/s ", toneText, true}},
		line{{" Spitze " + size(peak) + "/s ", toneMuted, false}}, rows, w, h)
}

// graphRow draws one row of the bars, counted from the bottom. The newest
// value is at the right edge.
func graphRow(values []float64, scale float64, columns, row, height int) string {
	blocks := []rune(" ▁▂▃▄▅▆▇█")
	out := []rune(strings.Repeat(" ", columns))
	for i, v := range values {
		eighths := int(math.Round(v / scale * float64(height*8)))
		if v > 0 && eighths == 0 {
			eighths = 1
		}
		out[columns-len(values)+i] = blocks[min(8, max(0, eighths-row*8))]
	}
	return string(out)
}

// box draws a panel with a title, optional texts in the right end of its top
// and bottom border, and exactly h rows.
func box(title string, top, bottom line, rows []line, w, h int) []string {
	border := func(left, right string, a, b line) string {
		fill := strings.Repeat("─", max(0, w-4-a.width()-b.width()))
		return slices.Concat(line{{left + "─", toneMuted, false}}, a, line{{fill, toneMuted, false}}, b,
			line{{"─" + right, toneMuted, false}}).render(w)
	}
	out := []string{border("╭", "╮", line{{" " + title + " ", toneAccent, true}}, top)}
	side := line{{"│", toneMuted, false}}.render(1)
	for i := range max(0, h-2) {
		var l line
		if i < len(rows) {
			l = rows[i]
		}
		out = append(out, side+l.render(w-2)+side)
	}
	return append(out, border("╰", "╯", nil, bottom))
}

func size(bytes float64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	i := 0
	for ; bytes >= 999.5 && i < len(units)-1; i++ {
		bytes /= 1000
	}
	digits := 1
	if i == 0 || bytes >= 99.95 {
		digits = 0
	}
	return strings.Replace(fmt.Sprintf("%.*f %s", digits, bytes, units[i]), ".", ",", 1)
}

func milliseconds(d time.Duration) string { return fmt.Sprintf("%d ms", d.Milliseconds()) }

func ago(d time.Duration) string {
	if d < 2*time.Second {
		return "gerade eben"
	}
	return "vor " + duration(d)
}

func duration(d time.Duration) string {
	s := int(max(0, d).Seconds())
	switch {
	case s < 60:
		return fmt.Sprintf("%d s", s)
	case s < 3600:
		return fmt.Sprintf("%d min", s/60)
	}
	return fmt.Sprintf("%d h %d min", s/3600, s/60%60)
}
