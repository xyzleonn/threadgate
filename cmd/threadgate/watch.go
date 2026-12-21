package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"

	"schleuse/internal/vpnclient"
)

const (
	watchPollEvery  = 2 * time.Second
	watchProbeEvery = 5 * time.Second
	// heartbeat repeats the state. If the bar is gone, writing ends us too.
	heartbeat = 30 * time.Second
	// alertDelay is how long a proven connection may be without proof before
	// it is worth a message, as in the Mac app (D-42).
	alertDelay = 8 * time.Second
)

// update is one line for the desktop bar. The bar chooses the words.
type update struct {
	State      string `json:"state"`
	KillSwitch bool   `json:"killSwitch,omitempty"`
	Event      string `json:"event,omitempty"`
}

// The events that deserve a notification.
const (
	eventInterrupted = "interrupted" // tunnel is up, server silent: nothing gets through
	eventRecovered   = "recovered"   // the server answers again
	eventDropped     = "dropped"     // tunnel is gone: traffic runs without the VPN, or not at all with the kill switch
)

type endSource interface {
	Ends(ctx context.Context) (<-chan vpnclient.Ended, error)
}

// watch writes a JSON line whenever the state changes, until ctx ends.
func watch(ctx context.Context, m *monitor, source endSource, out io.Writer) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	m.ctx, m.probeEvery = ctx, watchProbeEvery
	ends, err := source.Ends(ctx)
	if err != nil {
		return err
	}
	polls, replies, next := make(chan pollMsg, 1), make(chan replyMsg, 1), make(chan struct{}, 1)
	go func() {
		for range next {
			polls <- m.poll()
		}
	}()
	defer close(next)
	next <- struct{}{}

	pause := time.NewTimer(watchPollEvery)
	pause.Stop()
	defer pause.Stop()
	beat := time.NewTicker(heartbeat)
	defer beat.Stop()

	w := watcher{monitor: m, out: json.NewEncoder(out)}
	for {
		repeat := false
		select {
		case <-ctx.Done():
			return nil
		case <-pause.C:
			next <- struct{}{}
			continue
		case <-beat.C:
			repeat = true
		case msg := <-polls:
			w.polled(msg)
			if ask := m.startProbe(); ask != nil {
				go func() {
					select {
					case replies <- ask():
					case <-ctx.Done():
					}
				}()
			}
			pause.Reset(watchPollEvery)
		case msg := <-replies:
			m.reply(msg)
		case e, ok := <-ends:
			if !ok {
				return errors.New("verbindung zu D-Bus ist abgebrochen")
			}
			w.ended(e)
		}
		if err := w.report(repeat); err != nil {
			return err
		}
	}
}

type watcher struct {
	*monitor
	out    *json.Encoder
	last   update // without its event
	alerts alerts
	event  string
	// followed is the last tunnel seen. Its end may be signaled after a poll
	// already found it gone.
	followed string
}

// polled takes over a poll and remembers which tunnel to expect signals about.
func (w *watcher) polled(msg pollMsg) {
	w.apply(msg)
	if msg.tunnel.ID != "" {
		w.followed = msg.tunnel.ID
	}
}

func (w *watcher) ended(e vpnclient.Ended) {
	if w.followed == "" || w.followed != e.ID {
		return
	}
	if e.ByUser {
		w.alerts = alerts{}
	} else {
		w.event = w.alerts.dropped()
	}
	// Do not wait for the next poll: until then, the last answer would still
	// count as proof and arm the alerts again.
	if w.tunnel.ID == e.ID {
		w.apply(pollMsg{tunnel: vpnclient.Tunnel{State: vpnclient.Disconnected}})
	}
}

func (w *watcher) report(repeat bool) error {
	if !w.loaded {
		return nil
	}
	state := w.state()
	if w.event == "" {
		gone := w.pollErr == nil && w.tunnel.State != vpnclient.Connected
		w.event = w.alerts.update(state == "secured", gone, w.now())
	}
	u := update{State: state, KillSwitch: w.killSwitch == vpnclient.KillSwitchOn}
	if u == w.last && w.event == "" && !repeat {
		return nil
	}
	w.last = u
	u.Event, w.event = w.event, ""
	return w.out.Encode(u)
}

func (w *watcher) state() string {
	if w.pollErr != nil {
		return "error"
	}
	switch w.currentPhase() {
	case vpnclient.PhaseMissing:
		return "missing"
	case vpnclient.PhaseDisconnected:
		return "disconnected"
	case vpnclient.PhaseConnecting:
		return "connecting"
	case vpnclient.PhaseDisconnecting:
		return "disconnecting"
	case vpnclient.PhaseChecking:
		return "checking"
	case vpnclient.PhaseSecured:
		return "secured"
	}
	return "unreachable"
}

// alerts decides when a lost connection is worth a message. It only follows
// connections that were proven once, and never one that the user ended.
type alerts struct {
	verified, notified bool
	lostAt             time.Time // zero: not lost
}

func (a *alerts) update(verified, gone bool, now time.Time) string {
	if verified {
		recovered := a.notified
		*a = alerts{verified: true}
		if recovered {
			return eventRecovered
		}
		return ""
	}
	if !a.verified {
		return ""
	}
	if a.lostAt.IsZero() {
		a.lostAt = now
	}
	// The end of a tunnel usually arrives as a signal at once. This is for
	// the case that it got lost.
	if gone && now.Sub(a.lostAt) >= alertDelay {
		return a.dropped()
	}
	if !a.notified && now.Sub(a.lostAt) >= alertDelay {
		a.notified = true
		return eventInterrupted
	}
	return ""
}

func (a *alerts) dropped() string {
	if !a.verified {
		return ""
	}
	*a = alerts{}
	return eventDropped
}
