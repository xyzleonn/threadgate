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
	"strings"
	"sync"
	"syscall"
	"time"

	"schleuse/internal/api"
	"schleuse/internal/store"
	"schleuse/internal/webui"
	"schleuse/internal/wg"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const usage = `Schleuse – selbst gehosteter WireGuard-VPN

Verwendung:
  schleuse serve [Optionen]   Panel und API starten
  schleuse version            Version anzeigen

Weitere Befehle (Admin-Konto, Geräte, Backup) folgen in Phase 2.
`

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "Fehler:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage)
		return errors.New("kein Befehl angegeben")
	}
	switch args[0] {
	case "serve":
		return serve(args[1:], stderr)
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

func serve(args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	listen := fs.String("listen", "127.0.0.1:8787",
		"Komma-getrennte Adressen; in Produktion 127.0.0.1 und die VPN-IP (10.66.0.1)")
	dbPath := fs.String("db", "/var/lib/schleuse/schleuse.db", "Pfad zur SQLite-Datenbank")
	iface := fs.String("interface", "wg0", "WireGuard-Interface")
	mock := fs.Bool("mock", false, "WireGuard simulieren (Entwicklung, kein root nötig)")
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

	st, err := store.Open(ctx, *dbPath)
	if err != nil {
		return fmt.Errorf("datenbank öffnen: %w", err)
	}
	defer func() { _ = st.Close() }()

	var wgi wg.Interface
	if *mock {
		m, err := wg.NewMock(*iface, 51820, nil)
		if err != nil {
			return err
		}
		if err := seedMock(ctx, m); err != nil {
			return err
		}
		go simulateTraffic(ctx, m)
		wgi = m
		logger.Warn("WireGuard wird simuliert (-mock). Nicht in Produktion verwenden.")
	} else {
		k, err := wg.NewKernel(*iface)
		if err != nil {
			return fmt.Errorf("wireguard öffnen: %w", err)
		}
		wgi = k
	}
	defer func() { _ = wgi.Close() }()

	static, built := webui.FS()
	if !built {
		logger.Info("Frontend nicht eingebettet, es wird eine Hinweisseite ausgeliefert")
	}
	handler := api.New(api.Config{Version: version, WG: wgi, Static: static, Logger: logger})

	return listenAndServe(ctx, logger, addrs, handler)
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
			// No WriteTimeout: the SSE stream is long-lived. Handlers set
			// their own deadlines via http.ResponseController.
			MaxHeaderBytes: 16 << 10,
		}
		var lc net.ListenConfig
		ln, err := lc.Listen(ctx, "tcp", a)
		if err != nil {
			return fmt.Errorf("lauschen auf %s: %w", a, err)
		}
		servers = append(servers, srv)
		logger.Info("Panel bereit", "url", "http://"+ln.Addr().String())
		go func() { errs <- srv.Serve(ln) }()
	}

	select {
	case <-ctx.Done():
	case err := <-errs:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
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
	return nil
}
