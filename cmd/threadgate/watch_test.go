package main

import (
	"bytes"
	"context"
	"errors"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"schleuse/internal/vpnclient"
)

type fakeEnds struct {
	ch  chan vpnclient.Ended
	err error
}

func (f fakeEnds) Ends(context.Context) (<-chan vpnclient.Ended, error) { return f.ch, f.err }

// shared gives watch the fakes and the output under a lock. The test holds the
// lock except while it waits, so it may change and read them directly.
type shared struct {
	mu    sync.Mutex
	vpn   *fakeVPN
	probe *fakeProbe
	ks    *fakeSwitch
	out   bytes.Buffer
}

func (s *shared) Import(context.Context, vpnclient.Config, string, bool) error { return nil }
func (s *shared) Connect(context.Context) error                                { return nil }
func (s *shared) Disconnect(context.Context) error                             { return nil }
func (s *shared) Tunnel(ctx context.Context) (vpnclient.Tunnel, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.vpn.Tunnel(ctx)
}
func (s *shared) LocalAddr(ctx context.Context, iface string) (netip.Addr, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.probe.LocalAddr(ctx, iface)
}
func (s *shared) Probe(ctx context.Context) (time.Duration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.probe.Probe(ctx)
}
func (s *shared) State(ctx context.Context) (vpnclient.KillSwitchState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ks.State(ctx)
}
func (s *shared) Set(context.Context, bool) error { return nil }
func (s *shared) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.out.Write(p)
}

// watchBench runs the real watch loop on the fake clock of synctest.
type watchBench struct {
	*shared
	t    *testing.T
	ends chan vpnclient.Ended
	done chan error
}

func watching(t *testing.T, state vpnclient.TunnelState, run func(*watchBench)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		b := &watchBench{shared: &shared{vpn: &fakeVPN{state: state, id: "1"}, probe: &fakeProbe{}, ks: &fakeSwitch{state: vpnclient.KillSwitchMissing}},
			t: t, ends: make(chan vpnclient.Ended), done: make(chan error, 1)}
		go func() {
			b.done <- watch(ctx, newMonitor(ctx, b.shared, b.shared, b.shared), fakeEnds{ch: b.ends}, b.shared)
		}()
		synctest.Wait()
		b.mu.Lock()
		defer b.mu.Unlock()
		run(b)
	})
}

func (b *watchBench) wait(d time.Duration) {
	b.mu.Unlock()
	time.Sleep(d)
	synctest.Wait()
	b.mu.Lock()
}

func (b *watchBench) signal(e vpnclient.Ended) {
	b.mu.Unlock()
	b.ends <- e
	synctest.Wait()
	b.mu.Lock()
}

// end takes the tunnel down and delivers the signal, as NetworkManager does.
func (b *watchBench) end(byUser bool) {
	b.vpn.state = vpnclient.Disconnected
	id := b.vpn.id
	b.vpn.id = ""
	b.signal(vpnclient.Ended{ByUser: byUser, ID: id})
}

// want compares the lines since the last call.
func (b *watchBench) want(lines ...string) {
	b.t.Helper()
	got := strings.TrimSpace(b.out.String())
	b.out.Reset()
	if want := strings.Join(lines, "\n"); got != want {
		b.t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestWatchReportsChangesOnly(t *testing.T) {
	watching(t, vpnclient.Disconnected, func(b *watchBench) {
		b.want(`{"state":"disconnected"}`)
		b.wait(20 * time.Second)
		b.want()
		b.vpn.state = vpnclient.Connected
		b.wait(3 * time.Second)
		b.want(`{"state":"checking"}`, `{"state":"secured"}`)
		b.wait(8 * time.Second) // the heartbeat after 30 seconds
		b.want(`{"state":"secured"}`)
	})
}

func TestWatchIsSilentWhenTheUserDisconnects(t *testing.T) {
	watching(t, vpnclient.Connected, func(b *watchBench) {
		b.want(`{"state":"checking"}`, `{"state":"secured"}`)
		b.wait(time.Second)
		b.end(true)
		b.want(`{"state":"disconnected"}`)
		b.wait(25 * time.Second)
		b.want()
	})
}

func TestWatchIsSilentWhenTheSignalComesAfterThePoll(t *testing.T) {
	watching(t, vpnclient.Connected, func(b *watchBench) {
		b.wait(time.Second)
		b.out.Reset()
		b.vpn.state, b.vpn.id = vpnclient.Disconnected, ""
		b.wait(2 * time.Second)
		b.want(`{"state":"disconnected"}`)
		b.signal(vpnclient.Ended{ByUser: true, ID: "1"})
		b.wait(20 * time.Second)
		b.want()
	})
}

func TestWatchReportsADroppedTunnelOnce(t *testing.T) {
	watching(t, vpnclient.Connected, func(b *watchBench) {
		b.wait(time.Second)
		b.out.Reset()
		b.end(false)
		b.want(`{"state":"disconnected","event":"dropped"}`)
		b.wait(25 * time.Second)
		b.want()
	})
}

func TestWatchNoticesADropWithoutASignal(t *testing.T) {
	watching(t, vpnclient.Connected, func(b *watchBench) {
		b.wait(time.Second)
		b.out.Reset()
		b.vpn.state, b.vpn.id = vpnclient.Disconnected, ""
		b.wait(15 * time.Second)
		b.want(`{"state":"disconnected"}`, `{"state":"disconnected","event":"dropped"}`)
	})
}

func TestWatchIgnoresOtherConnections(t *testing.T) {
	watching(t, vpnclient.Connected, func(b *watchBench) {
		b.wait(time.Second)
		b.out.Reset()
		b.signal(vpnclient.Ended{ID: "2"})
		b.wait(4 * time.Second)
		b.want()
	})
}

func TestWatchReportsASilentServerAndItsReturn(t *testing.T) {
	watching(t, vpnclient.Connected, func(b *watchBench) {
		b.wait(time.Second)
		b.out.Reset()
		b.probe.fails = -1
		b.wait(27 * time.Second)
		b.want(`{"state":"unreachable"}`, `{"state":"unreachable","event":"interrupted"}`)
		b.probe.fails = 0
		b.wait(8 * time.Second)
		if out := b.out.String(); strings.Count(out, `{"state":"secured","event":"recovered"}`) != 1 {
			b.t.Errorf("no recovery in\n%s", out)
		}
	})
}

func TestWatchDoesNotWarnAboutAnUnprovenTunnel(t *testing.T) {
	watching(t, vpnclient.Disconnected, func(b *watchBench) {
		b.probe.fails = -1
		b.vpn.state = vpnclient.Connected
		b.wait(29 * time.Second)
		b.want(`{"state":"disconnected"}`, `{"state":"checking"}`, `{"state":"unreachable"}`)
	})
}

func TestWatchStopsOnRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		time.AfterFunc(5*time.Second, stop)
		vpn := &fakeVPN{state: vpnclient.Disconnected}
		if err := watch(ctx, newMonitor(ctx, vpn, &fakeProbe{}, &fakeSwitch{}), fakeEnds{}, &bytes.Buffer{}); err != nil {
			t.Error(err)
		}
	})
}

func TestWatchReportsTheKillSwitch(t *testing.T) {
	watching(t, vpnclient.Connected, func(b *watchBench) {
		b.wait(time.Second)
		b.out.Reset()
		b.ks.state = vpnclient.KillSwitchOn
		b.wait(2 * time.Second)
		b.want(`{"state":"secured","killSwitch":true}`)
		b.end(false)
		b.want(`{"state":"disconnected","killSwitch":true,"event":"dropped"}`)
		b.ks.state = vpnclient.KillSwitchUnknown // must not look like "off"
		b.wait(2 * time.Second)
		b.want()
		b.ks.state = vpnclient.KillSwitchOff
		b.wait(2 * time.Second)
		b.want(`{"state":"disconnected"}`)
	})
}

type closedPipe struct{}

func (closedPipe) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

func TestWatchEndsWithItsSurroundings(t *testing.T) {
	watching(t, vpnclient.Disconnected, func(b *watchBench) {
		close(b.ends)
		if err := <-b.done; err == nil {
			b.t.Error("no error after the bus broke")
		}
	})
	synctest.Test(t, func(t *testing.T) {
		vpn := &fakeVPN{state: vpnclient.Disconnected}
		source := fakeEnds{ch: make(chan vpnclient.Ended)}
		if watch(t.Context(), newMonitor(t.Context(), vpn, &fakeProbe{}, &fakeSwitch{}), source, closedPipe{}) == nil {
			t.Error("kept running without a reader")
		}
		source.err = errors.New("no bus")
		if watch(t.Context(), newMonitor(t.Context(), vpn, &fakeProbe{}, &fakeSwitch{}), source, &bytes.Buffer{}) == nil {
			t.Error("started without signals")
		}
	})
}
