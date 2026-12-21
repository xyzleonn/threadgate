// Command threadgate connects this Linux computer to the VPN.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/signal"
	"os/user"
	"syscall"
	"time"

	"golang.org/x/term"

	"schleuse/internal/vpnclient"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const usage = `Threadgate – VPN auf diesem PC

Verwendung:
  threadgate                             Dashboard öffnen
  threadgate import [-replace] <datei>   WireGuard-Datei aus dem Panel übernehmen
  threadgate up                          Verbinden und prüfen, ob der Server antwortet
  threadgate down                        Trennen
  threadgate toggle                      Verbinden oder trennen
  threadgate status                      Zustand anzeigen (Exit-Code 0 nur, wenn gesichert, sonst 3)
  threadgate killswitch on|off|status    Verkehr außerhalb des Tunnels sperren
  threadgate leakcheck                   DNS, IPv4, IPv6 und Blocker prüfen (Exit-Code 0 nur ohne Leak, sonst 3)
  threadgate watch                       Zustand laufend als JSON ausgeben (für die Leiste)
  threadgate version                     Version anzeigen
`

// commandTimeout bounds what NetworkManager may take. The check of the server
// has its own limit.
const commandTimeout = 30 * time.Second

// errNotSecured makes status exit with 3; the state is already printed.
var errNotSecured = errors.New("nicht gesichert")

type tunnel interface {
	Import(ctx context.Context, c vpnclient.Config, user string, replace bool) error
	Tunnel(ctx context.Context) (vpnclient.Tunnel, error)
	Connect(ctx context.Context) error
	Disconnect(ctx context.Context) error
}

type prober interface {
	LocalAddr(ctx context.Context, iface string) (netip.Addr, bool)
	Probe(ctx context.Context) (time.Duration, error)
}

type app struct {
	vpn        tunnel
	probe      prober
	killSwitch killSwitch
	leaks      leakChecker
	user       string
	out        io.Writer
	firstReply time.Duration
	retry      time.Duration
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stdout)
	stop()
	switch {
	case err == nil:
	case errors.Is(err, errNotSecured):
		os.Exit(3)
	default:
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stderr, "Fehler:", err)
		}
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) error {
	dashboard := len(args) == 0 && term.IsTerminal(int(os.Stdout.Fd())) && term.IsTerminal(int(os.Stdin.Fd()))
	if (len(args) == 0 && !dashboard) || (len(args) > 0 && isHelp(args[0])) {
		_, err := fmt.Fprint(out, usage)
		return err
	}
	if !dashboard && args[0] == "version" {
		_, err := fmt.Fprintln(out, version)
		return err
	}
	nm, err := vpnclient.Open(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = nm.Close() }()
	if dashboard {
		return runDashboard(ctx, nm, vpnclient.NewProber(), nm.KillSwitch(), nm.LeakChecker())
	}
	if args[0] == "watch" {
		if len(args) > 1 {
			return errors.New("\"watch\" erwartet keine Argumente")
		}
		return watch(ctx, newMonitor(ctx, nm, vpnclient.NewProber(), nm.KillSwitch()), nm, out)
	}
	u, err := user.Current()
	if err != nil {
		return errors.New("benutzername ist nicht lesbar")
	}
	a := app{vpn: nm, probe: vpnclient.NewProber(), killSwitch: nm.KillSwitch(), leaks: nm.LeakChecker(), user: u.Username, out: out,
		firstReply: vpnclient.FirstReplyWithin, retry: 500 * time.Millisecond}
	return a.command(ctx, args[0], args[1:])
}

func isHelp(arg string) bool { return arg == "help" || arg == "-h" || arg == "--help" }

func (a app) command(ctx context.Context, name string, args []string) error {
	if name == "import" {
		return a.importConfig(ctx, args)
	}
	if name == "killswitch" {
		return a.switchKillSwitch(ctx, args)
	}
	if len(args) > 0 {
		return fmt.Errorf("%q erwartet keine Argumente", name)
	}
	switch name {
	case "up":
		return a.up(ctx)
	case "down":
		return a.down(ctx)
	case "toggle":
		t, err := a.vpn.Tunnel(ctx)
		if err != nil {
			return err
		}
		if t.State == vpnclient.Connected || t.State == vpnclient.Connecting {
			return a.down(ctx)
		}
		return a.up(ctx)
	case "status":
		return a.status(ctx)
	case "leakcheck":
		return a.leakCheck(ctx)
	}
	return fmt.Errorf("unbekannter Befehl %q, Hilfe: threadgate help", name)
}

func (a app) importConfig(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	fs.SetOutput(a.out)
	replace := fs.Bool("replace", false, "vorhandenes Profil ersetzen")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("verwendung: threadgate import [-replace] <datei>")
	}
	f, err := os.Open(fs.Arg(0))
	if err != nil {
		return errors.New("datei lässt sich nicht öffnen")
	}
	defer func() { _ = f.Close() }()
	c, err := vpnclient.ParseConfig(f)
	if err != nil {
		return fmt.Errorf("datei ist keine passende WireGuard-Konfiguration: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	if err := a.vpn.Import(ctx, c, a.user, *replace); err != nil {
		return err
	}
	if len(c.DNS) == 0 {
		a.say("Achtung: Die Datei nennt keinen DNS-Server. DNS-Anfragen laufen am VPN vorbei.")
	}
	a.say("Profil gespeichert. Verbinden mit: threadgate up")
	a.say("Lösche jetzt die Datei und alle Kopien, sie enthält den privaten Schlüssel.")
	return nil
}

func (a app) up(ctx context.Context) error {
	cctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	if err := a.vpn.Connect(cctx); err != nil {
		return timeoutError(err)
	}
	start := time.Now()
	for {
		r, err := a.check(ctx, time.Since(start))
		if err != nil {
			return err
		}
		switch r.phase {
		case vpnclient.PhaseSecured:
			a.report(r)
			return nil
		case vpnclient.PhaseChecking, vpnclient.PhaseUnreachable:
			// Route and first answer may come a moment after the tunnel.
			if time.Since(start) > a.firstReply {
				return errors.New("tunnel steht, aber der Server antwortet nicht. Trennen mit: threadgate down")
			}
		default:
			return errors.New("der Tunnel wurde wieder getrennt")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(a.retry):
		}
	}
}

func (a app) down(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	if err := disconnect(ctx, a.vpn, a.killSwitch); err != nil {
		return err
	}
	a.say("Getrennt")
	return nil
}

func (a app) status(ctx context.Context) error {
	// One question, one answer: without a reply the server counts as
	// unreachable, however young the tunnel is.
	r, err := a.check(ctx, vpnclient.FirstReplyWithin+1)
	if err != nil {
		return err
	}
	a.report(r)
	if s, err := a.killSwitch.State(ctx); err != nil {
		a.say("Kill Switch: Zustand unbekannt")
	} else if s == vpnclient.KillSwitchOn && r.phase == vpnclient.PhaseSecured {
		a.say("Kill Switch: an")
	} else if s == vpnclient.KillSwitchOn {
		a.say("Kill Switch: an, Internet blockiert")
	}
	if r.phase != vpnclient.PhaseSecured {
		return errNotSecured
	}
	return nil
}

type result struct {
	phase   vpnclient.Phase
	latency time.Duration
	addr    netip.Addr
}

func (a app) check(ctx context.Context, upFor time.Duration) (result, error) {
	t, err := a.vpn.Tunnel(ctx)
	if err != nil {
		return result{}, err
	}
	o := vpnclient.Observation{State: t.State, UpFor: upFor}
	var r result
	if t.State == vpnclient.Connected {
		var ok bool
		if r.addr, ok = a.probe.LocalAddr(ctx, t.Interface); !ok {
			o.BadRoute = true
		} else if d, err := a.probe.Probe(ctx); err == nil {
			o.Replied, r.latency = true, d
		}
	}
	r.phase = o.Phase()
	return r, nil
}

func (a app) report(r result) {
	switch r.phase {
	case vpnclient.PhaseSecured:
		a.say(fmt.Sprintf("Gesichert · %d ms · %s", r.latency.Milliseconds(), r.addr))
	case vpnclient.PhaseMissing:
		a.say("Kein VPN-Profil. Übernehmen mit: threadgate import <datei>")
	case vpnclient.PhaseDisconnected:
		a.say("Getrennt")
	case vpnclient.PhaseConnecting:
		a.say("Verbindet …")
	case vpnclient.PhaseDisconnecting:
		a.say("Trennt …")
	case vpnclient.PhaseChecking:
		a.say("Prüft …")
	default:
		a.say("Tunnel steht, aber der Server antwortet nicht")
	}
}

func (a app) say(line string) { _, _ = fmt.Fprintln(a.out, line) }

func timeoutError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("NetworkManager antwortet nicht rechtzeitig")
	}
	return err
}
