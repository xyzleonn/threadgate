package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"golang.org/x/term"

	"schleuse/internal/auth"
	"schleuse/internal/peers"
	"schleuse/internal/store"
)

func adminCmd(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) == 0 || (args[0] != "init" && args[0] != "password") {
		return errors.New("verwendung: schleuse admin init|password [-db pfad] [-password-stdin]")
	}
	sub := args[0]
	fs := flag.NewFlagSet("admin "+sub, flag.ContinueOnError)
	fs.SetOutput(stderr)
	dbPath := dbFlag(fs)
	fromStdin := fs.Bool("password-stdin", false, "Passwort aus der ersten Zeile von stdin lesen (für Skripte)")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}

	ctx := context.Background()
	st, err := store.Open(ctx, *dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	a := auth.New(st, nil)

	if sub == "init" {
		if has, err := a.HasAdmin(ctx); err != nil {
			return err
		} else if has {
			return errors.New("es gibt schon ein Admin-Konto; Passwort ändern mit: schleuse admin password")
		}
	}

	pw, err := readNewPassword(stdin, stderr, *fromStdin)
	if err != nil {
		return err
	}
	if sub == "init" {
		if err := a.CreateAdmin(ctx, pw); err != nil {
			return friendlyAuthErr(err)
		}
		_, err = fmt.Fprintln(stdout, "Admin-Konto angelegt.")
		return err
	}
	if err := a.SetPassword(ctx, pw); err != nil {
		return friendlyAuthErr(err)
	}
	_, err = fmt.Fprintln(stdout, "Passwort geändert. Alle Sessions sind beendet.")
	return err
}

func friendlyAuthErr(err error) error {
	switch {
	case errors.Is(err, auth.ErrWeakPassword):
		return fmt.Errorf("das Passwort braucht %d bis %d Zeichen", auth.MinPasswordLen, auth.MaxPasswordLen)
	case errors.Is(err, auth.ErrNoAdmin):
		return errors.New("es gibt noch kein Admin-Konto; anlegen mit: schleuse admin init")
	case errors.Is(err, store.ErrAdminExists):
		return errors.New("es gibt schon ein Admin-Konto")
	}
	return err
}

// readNewPassword asks twice on a terminal (without echo) or reads one
// line from stdin. Passwords never come from command-line arguments, which
// other users could see in `ps`.
func readNewPassword(stdin io.Reader, stderr io.Writer, fromStdin bool) (string, error) {
	f, isFile := stdin.(*os.File)
	if !fromStdin && isFile && term.IsTerminal(int(f.Fd())) { //nolint:gosec // fd fits in int
		_, _ = fmt.Fprintf(stderr, "Neues Passwort (mind. %d Zeichen): ", auth.MinPasswordLen)
		a, err := term.ReadPassword(int(f.Fd())) //nolint:gosec // fd fits in int
		_, _ = fmt.Fprintln(stderr)
		if err != nil {
			return "", err
		}
		_, _ = fmt.Fprint(stderr, "Noch einmal: ")
		b, err := term.ReadPassword(int(f.Fd())) //nolint:gosec // fd fits in int
		_, _ = fmt.Fprintln(stderr)
		if err != nil {
			return "", err
		}
		if string(a) != string(b) {
			return "", errors.New("die Passwörter stimmen nicht überein")
		}
		return string(a), nil
	}
	if !fromStdin {
		return "", errors.New("kein Terminal: Passwort mit -password-stdin über stdin übergeben")
	}
	line, err := bufio.NewReader(io.LimitReader(stdin, 4096)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

type deviceRow struct {
	ID            int64      `json:"id"`
	Name          string     `json:"name"`
	Kind          string     `json:"kind"`
	Mode          string     `json:"mode"`
	IPv4          string     `json:"ipv4"`
	IPv6          string     `json:"ipv6"`
	Paused        bool       `json:"paused"`
	LastHandshake *time.Time `json:"lastHandshakeAt"`
	PublicKey     string     `json:"publicKey"`
}

// devicesCmd lists devices from the database only. It needs no access to
// WireGuard, so it also works when wg0 or the server is down.
func devicesCmd(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("devices", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dbPath := dbFlag(fs)
	asJSON := fs.Bool("json", false, "Ausgabe als JSON")
	net4 := fs.String("net4", defaultNet4, "IPv4-Netz des VPN")
	net6 := fs.String("net6", defaultNet6, "IPv6-Netz des VPN")
	if err := fs.Parse(args); err != nil {
		return err
	}
	n, err := peers.ParseNetwork(*net4, *net6)
	if err != nil {
		return err
	}
	ctx := context.Background()
	st, err := store.Open(ctx, *dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	list, err := store.ListDevices(ctx, st.DB)
	if err != nil {
		return err
	}

	rows := make([]deviceRow, len(list))
	for i, d := range list {
		a4, a6 := n.Addrs(d.Host)
		rows[i] = deviceRow{ID: d.ID, Name: d.Name, Kind: d.Kind, Mode: d.Mode,
			IPv4: a4.String(), IPv6: a6.String(), Paused: d.Paused, PublicKey: d.PublicKey}
		if !d.LastHandshakeAt.IsZero() {
			t := d.LastHandshakeAt
			rows[i].LastHandshake = &t
		}
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(rows)
	}
	if len(rows) == 0 {
		_, err := fmt.Fprintln(stdout, "Noch keine Geräte. Das Notfall-Gerät aus wg0.conf steht nicht in der Datenbank.")
		return err
	}
	tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ID\tNAME\tTYP\tMODUS\tIPv4\tSTATUS\tLETZTER HANDSHAKE")
	for _, r := range rows {
		status, hs := "an", "nie"
		if r.Paused {
			status = "pausiert"
		}
		if r.LastHandshake != nil {
			hs = r.LastHandshake.Local().Format("02.01.2006 15:04")
		}
		mode := map[string]string{"full": "alles", "vpn_only": "nur VPN"}[r.Mode]
		_, _ = fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\t%s\t%s\n", r.ID, r.Name, r.Kind, mode, r.IPv4, status, hs)
	}
	return tw.Flush()
}

func backupCmd(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("backup", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dbPath := dbFlag(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("verwendung: schleuse backup [-db pfad] <zieldatei>")
	}
	ctx := context.Background()
	st, err := store.Open(ctx, *dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	if err := st.Backup(ctx, fs.Arg(0)); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Backup geschrieben: %s\nEnthält Preshared Keys und den Passwort-Hash: wie ein Passwort aufbewahren.\n", fs.Arg(0))
	return err
}

func restoreCmd(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dbPath := dbFlag(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("verwendung: schleuse restore [-db pfad] <backupdatei>")
	}
	lock, err := store.Lock(*dbPath)
	if errors.Is(err, store.ErrLocked) {
		return errors.New("schleuse läuft noch; zuerst stoppen: systemctl stop schleuse")
	}
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()

	kept, err := store.Restore(context.Background(), *dbPath, fs.Arg(0), time.Now())
	if err != nil {
		return err
	}
	if kept != "" {
		_, _ = fmt.Fprintf(stdout, "Bisherige Datenbank gesichert als: %s\n", kept)
	}
	_, err = fmt.Fprintln(stdout, "Wiederhergestellt. Beim nächsten Start gleicht Schleuse wg0 mit dem Backup ab.")
	return err
}
