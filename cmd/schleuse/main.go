// Command schleuse runs the VPN panel and its admin CLI.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"schleuse/internal/api"
	"schleuse/internal/auth"
	"schleuse/internal/blocker"
	"schleuse/internal/peers"
	"schleuse/internal/stats"
	"schleuse/internal/store"
	"schleuse/internal/syscheck"
	"schleuse/internal/webui"
	"schleuse/internal/wg"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

// Defaults of the address plan (master prompt §2, D-14).
const (
	defaultNet4 = "10.66.0.0/24"
	defaultNet6 = "fdd2:8840:f04b::/64"
	defaultDB   = "/var/lib/schleuse/schleuse.db"
)

const usage = `Schleuse – selbst gehosteter WireGuard-VPN

Verwendung:
  schleuse serve [Optionen]          Panel und API starten
  schleuse admin init                Admin-Konto anlegen
  schleuse admin password            Admin-Passwort neu setzen (beendet alle Sessions)
  schleuse devices [-json]           Geräte auflisten
  schleuse backup <datei>            Datenbank-Snapshot schreiben (auch im Betrieb)
  schleuse restore <datei>           Snapshot einspielen (Dienst vorher stoppen)
  schleuse health                    Prüfen, ob der Dienst läuft und wg0 antwortet
  schleuse version                   Version anzeigen

Alle Befehle verstehen -db <pfad> (Standard: ` + defaultDB + `, oder $SCHLEUSE_DB).
Mehr zu einem Befehl: schleuse <befehl> -h
`

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stderr, "Fehler:", err)
		}
		os.Exit(1)
	}
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage)
		return errors.New("kein Befehl angegeben")
	}
	switch args[0] {
	case "serve":
		return serve(args[1:], stderr)
	case "admin":
		return adminCmd(args[1:], stdin, stdout, stderr)
	case "devices":
		return devicesCmd(args[1:], stdout, stderr)
	case "backup":
		return backupCmd(args[1:], stdout, stderr)
	case "restore":
		return restoreCmd(args[1:], stdout, stderr)
	case "health":
		return healthCmd(args[1:], stdout, stderr)
	case "version", "--version", "-v":
		_, err := fmt.Fprintln(stdout, version)
		return err
	case "help", "--help", "-h":
		_, err := fmt.Fprint(stdout, usage)
		return err
	default:
		_, _ = fmt.Fprint(stderr, usage)
		return fmt.Errorf("unbekannter Befehl %q", args[0])
	}
}

func dbFlag(fs *flag.FlagSet) *string {
	def := defaultDB
	if env := os.Getenv("SCHLEUSE_DB"); env != "" {
		def = env
	}
	return fs.String("db", def, "Pfad zur SQLite-Datenbank")
}

func serve(args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	listen := fs.String("listen", "127.0.0.1:8787,10.66.0.1:8787",
		"Komma-getrennte Adressen (nur IPs, nie 0.0.0.0)")
	extraHosts := fs.String("allowed-hosts", "",
		"Zusätzliche erlaubte Host-Header, Komma-getrennt (z. B. für den Vite-Dev-Server)")
	dbPath := dbFlag(fs)
	blockerStatus := fs.String("blocker-status", "/var/lib/schleuse-blocklist/status",
		"Statusdatei des DNS-Blockers (schreibt der Server-Dienst)")
	blockerConf := fs.String("blocker-conf", "/etc/unbound/unbound.conf.d/schleuse-blocklist.conf",
		"Aktive Sperrliste von Unbound (schreibt der Server-Dienst)")
	iface := fs.String("interface", "wg0", "WireGuard-Interface")
	net4 := fs.String("net4", defaultNet4, "IPv4-Netz des VPN (/24)")
	net6 := fs.String("net6", defaultNet6, "IPv6-Netz des VPN (/64)")
	endpoint := fs.String("endpoint", "",
		"Server-Adresse für Client-Configs (host:port); im Panel änderbar")
	manualName := fs.String("emergency-name", os.Getenv("SCHLEUSE_EMERGENCY_NAME"),
		"Name des Notfall-Geräts aus wg0.conf im Panel")
	mock := fs.Bool("mock", false, "WireGuard simulieren (Entwicklung, kein root nötig)")
	demo := fs.Bool("demo", false, "mit -mock: ein Beispielgerät und Traffic simulieren")
	if err := fs.Parse(args); err != nil {
		return err
	}

	logger := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	addrs, err := parseListen(*listen)
	if err != nil {
		return err
	}
	network, err := peers.ParseNetwork(*net4, *net6)
	if err != nil {
		return err
	}
	defaults, err := defaultSettings(network, *endpoint)
	if err != nil {
		return err
	}

	lock, err := store.Lock(*dbPath)
	if err != nil {
		if errors.Is(err, store.ErrLocked) {
			return errors.New("schleuse läuft schon mit dieser Datenbank")
		}
		return err
	}
	defer func() { _ = lock.Close() }()

	st, err := store.Open(ctx, *dbPath)
	if err != nil {
		return fmt.Errorf("datenbank öffnen: %w", err)
	}
	defer func() { _ = st.Close() }()

	var (
		wgi    wg.Interface
		checks syscheck.Checker
	)
	if *mock {
		m, err := wg.NewMock(*iface, 51820, nil)
		if err != nil {
			return err
		}
		// Fake devices and traffic only on request, so nothing made up
		// shows in the panel by default.
		if *demo {
			if err := seedMock(ctx, m); err != nil {
				return err
			}
			go simulateTraffic(ctx, m)
		}
		wgi = m
		checks = syscheck.Static{R: syscheck.Result{Forwarding: syscheck.OK, DNS: syscheck.OK}}
		logger.Warn("WireGuard wird simuliert (-mock). Nicht für den echten Server.")
	} else {
		k, err := wg.NewKernel(*iface)
		if err != nil {
			return fmt.Errorf("wireguard öffnen: %w", err)
		}
		wgi = k
		s4, _ := network.ServerAddrs()
		checks = &syscheck.Linux{DNSServer: net.JoinHostPort(s4.String(), "53"), CacheFor: 30 * time.Second}
	}
	defer func() { _ = wgi.Close() }()

	authSvc := auth.New(st, nil)
	if has, err := authSvc.HasAdmin(ctx); err == nil && !has {
		logger.Warn("Es gibt noch kein Admin-Konto. Anlegen mit: schleuse admin init -db " + *dbPath)
	}
	peerSvc := peers.New(peers.Options{Store: st, WG: wgi, Network: network, Defaults: defaults, Logger: logger,
		FirstManualName: *manualName})
	collector := stats.New(st, wgi, nil, logger)
	peerSvc.SetRates(collector)

	var bg sync.WaitGroup
	bg.Go(func() { peerSvc.RunReconcile(ctx, 30*time.Second) })
	bg.Go(func() { collector.Run(ctx, 2*time.Second, 10*time.Second) })
	bg.Go(func() { pruneSessions(ctx, authSvc, logger) })

	static, built := webui.FS()
	if !built {
		logger.Info("Frontend nicht eingebettet, es wird eine Hinweisseite ausgeliefert")
	}
	hosts := allowedHosts(addrs, *extraHosts)
	handler := api.New(api.Config{
		Version: version, Interface: *iface, WG: wgi, Store: st, Auth: authSvc, Peers: peerSvc,
		// The request sits next to the database, the one place the panel may write.
		Blocker: blocker.New(filepath.Join(filepath.Dir(*dbPath), "blocklist.request"), *blockerStatus, *blockerConf),
		Stats:   collector, Checks: checks, AllowedHosts: hosts, Static: static, Logger: logger,
	})

	err = listenAndServe(ctx, logger, addrs, handler)
	stop()
	bg.Wait() // final traffic flush
	return err
}

func defaultSettings(n peers.Network, endpoint string) (store.Settings, error) {
	s4, _ := n.ServerAddrs()
	d := store.Settings{DNS: []string{s4.String()}, Theme: "system"}
	if endpoint != "" {
		ep, err := peers.NormalizeEndpoint(endpoint)
		if err != nil {
			return d, err
		}
		d.Endpoint = ep
	}
	return d, nil
}

func pruneSessions(ctx context.Context, a *auth.Service, log *slog.Logger) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := a.Prune(ctx); err != nil && ctx.Err() == nil {
				log.Warn("pruning sessions failed", "err", err)
			}
		}
	}
}

// allowedHosts: each listen address, plus "localhost:<port>" for loopback
// listeners (SSH tunnel users type either), plus extras.
func allowedHosts(addrs []string, extra string) []string {
	var out []string
	for _, a := range addrs {
		out = append(out, a)
		host, port, _ := net.SplitHostPort(a)
		if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
			out = append(out, "localhost:"+port)
		}
	}
	for h := range strings.SplitSeq(extra, ",") {
		if h = strings.TrimSpace(h); h != "" {
			out = append(out, h)
		}
	}
	return out
}

// parseListen accepts only IP literals, so the panel can never end up on
// 0.0.0.0 by accident through a hostname that resolves unexpectedly.
func parseListen(s string) ([]string, error) {
	var out []string
	for part := range strings.SplitSeq(s, ",") {
		part = strings.TrimSpace(part)
		host, _, err := net.SplitHostPort(part)
		if err != nil {
			return nil, fmt.Errorf("listen-adresse %q: %w", part, err)
		}
		ip := net.ParseIP(host)
		if ip == nil {
			return nil, fmt.Errorf("listen-adresse %q: nur IP-Adressen erlaubt", part)
		}
		if ip.IsUnspecified() {
			return nil, fmt.Errorf("listen-adresse %q: das Panel darf nicht auf allen Interfaces lauschen", part)
		}
		out = append(out, part)
	}
	return out, nil
}

func listenAndServe(ctx context.Context, logger *slog.Logger, addrs []string, h http.Handler) error {
	servers := make([]*http.Server, 0, len(addrs))
	errs := make(chan error, len(addrs))
	for _, a := range addrs {
		srv := &http.Server{
			Addr:              a,
			Handler:           h,
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       15 * time.Second,
			IdleTimeout:       60 * time.Second,
			// No WriteTimeout: the SSE stream is long-lived. It sets its
			// own deadline per write via http.ResponseController.
			MaxHeaderBytes: 16 << 10,
		}
		var lc net.ListenConfig
		ln, err := lc.Listen(ctx, "tcp", a)
		if err != nil {
			for _, s := range servers {
				_ = s.Close()
			}
			return fmt.Errorf("lauschen auf %s: %w", a, err)
		}
		servers = append(servers, srv)
		logger.Info("Panel bereit", "url", "http://"+ln.Addr().String())
		go func() { errs <- srv.Serve(ln) }()
	}

	var serveErr error
	select {
	case <-ctx.Done():
	case err := <-errs:
		if !errors.Is(err, http.ErrServerClosed) {
			serveErr = err
		}
	}

	logger.Info("Fahre herunter …")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	for _, srv := range servers {
		wg.Go(func() { _ = srv.Shutdown(shutdownCtx) })
	}
	wg.Wait()
	return serveErr
}
