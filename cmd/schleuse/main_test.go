package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"schleuse/internal/store"
)

func TestParseListen(t *testing.T) {
	ok := []string{"127.0.0.1:8787", "127.0.0.1:8787,10.66.0.1:8787", "[::1]:8787"}
	for _, s := range ok {
		if _, err := parseListen(s); err != nil {
			t.Errorf("%q: unexpected error %v", s, err)
		}
	}
	bad := []string{"0.0.0.0:8787", ":8787", "[::]:8787", "localhost:8787", "127.0.0.1"}
	for _, s := range bad {
		if _, err := parseListen(s); err == nil {
			t.Errorf("%q: expected an error", s)
		}
	}
}

func TestAllowedHosts(t *testing.T) {
	got := allowedHosts([]string{"127.0.0.1:8787", "10.66.0.1:8787"}, "127.0.0.1:5173, localhost:5173")
	for _, want := range []string{"127.0.0.1:8787", "localhost:8787", "10.66.0.1:8787", "127.0.0.1:5173", "localhost:5173"} {
		if !slices.Contains(got, want) {
			t.Errorf("missing %s in %v", want, got)
		}
	}
	if len(got) != 5 {
		t.Errorf("want exactly 5 hosts (no localhost for 10.66.0.1), got %v", got)
	}
}

func runCLI(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()
	var out, errOut bytes.Buffer
	err := run(args, strings.NewReader(stdin), &out, &errOut)
	return out.String() + errOut.String(), err
}

func TestRunVersionAndUnknown(t *testing.T) {
	out, err := runCLI(t, "", "version")
	if err != nil || strings.TrimSpace(out) != version {
		t.Fatalf("version: %q %v", out, err)
	}
	if _, err := runCLI(t, "", "bogus"); err == nil {
		t.Error("unknown command should fail")
	}
	if _, err := runCLI(t, ""); err == nil {
		t.Error("no command should fail")
	}
}

func TestAdminCLI(t *testing.T) {
	db := filepath.Join(t.TempDir(), "s.db")
	if _, err := runCLI(t, "kurz\n", "admin", "init", "-db", db, "-password-stdin"); err == nil ||
		!strings.Contains(err.Error(), "12 bis") {
		t.Fatalf("weak password: %v", err)
	}
	if _, err := runCLI(t, "", "admin", "init", "-db", db); err == nil {
		t.Fatal("without terminal and without -password-stdin it must refuse")
	}
	out, err := runCLI(t, "ein-gutes-passwort\n", "admin", "init", "-db", db, "-password-stdin")
	if err != nil || !strings.Contains(out, "angelegt") {
		t.Fatalf("init: %q %v", out, err)
	}
	if _, err := runCLI(t, "ein-gutes-passwort\n", "admin", "init", "-db", db, "-password-stdin"); err == nil {
		t.Fatal("second init must fail")
	}
	out, err = runCLI(t, "ein-anderes-passwort\n", "admin", "password", "-db", db, "-password-stdin")
	if err != nil || !strings.Contains(out, "Sessions") {
		t.Fatalf("password: %q %v", out, err)
	}
}

func TestDevicesBackupRestoreCLI(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "s.db")
	out, err := runCLI(t, "", "devices", "-db", db)
	if err != nil || !strings.Contains(out, "Noch keine Geräte") {
		t.Fatalf("empty list: %q %v", out, err)
	}

	// Put one device in, back up, delete it, restore.
	st, err := store.Open(t.Context(), db)
	if err != nil {
		t.Fatal(err)
	}
	key := "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	if _, err := st.DB.Exec(`INSERT INTO devices (name, kind, mode, host, public_key, preshared_key, created_at, updated_at)
		VALUES ('iPhone', 'phone', 'full', 10, ?, ?, 0, 0)`, key, key); err != nil {
		t.Fatal(err)
	}
	_ = st.Close()

	out, _ = runCLI(t, "", "devices", "-db", db)
	if !strings.Contains(out, "iPhone") || !strings.Contains(out, "10.66.0.10") {
		t.Fatalf("list: %q", out)
	}
	out, _ = runCLI(t, "", "devices", "-db", db, "-json")
	var rows []deviceRow
	if err := json.Unmarshal([]byte(out), &rows); err != nil || len(rows) != 1 || rows[0].IPv6 != "fdd2:8840:f04b::a" {
		t.Fatalf("json: %q %v", out, err)
	}

	backup := filepath.Join(dir, "b.db")
	if _, err := runCLI(t, "", "backup", "-db", db, backup); err != nil {
		t.Fatal(err)
	}
	if _, err := runCLI(t, "", "backup", "-db", db, backup); err == nil {
		t.Error("backup must not overwrite an existing file")
	}

	st, _ = store.Open(t.Context(), db)
	_, _ = st.DB.Exec(`DELETE FROM devices`)
	_ = st.Close()

	// Restore refuses while a server holds the lock.
	lock, err := store.Lock(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runCLI(t, "", "restore", "-db", db, backup); err == nil || !strings.Contains(err.Error(), "läuft noch") {
		t.Fatalf("restore while locked: %v", err)
	}
	_ = lock.Close()

	out, err = runCLI(t, "", "restore", "-db", db, backup)
	if err != nil || !strings.Contains(out, "gesichert als") {
		t.Fatalf("restore: %q %v", out, err)
	}
	out, _ = runCLI(t, "", "devices", "-db", db)
	if !strings.Contains(out, "iPhone") {
		t.Fatalf("device not back after restore: %q", out)
	}

	// Garbage is rejected and the database stays intact.
	junk := filepath.Join(dir, "junk.db")
	_ = os.WriteFile(junk, []byte("das ist keine datenbank"), 0o600)
	if _, err := runCLI(t, "", "restore", "-db", db, junk); err == nil {
		t.Fatal("garbage restore accepted")
	}
	out, _ = runCLI(t, "", "devices", "-db", db)
	if !strings.Contains(out, "iPhone") {
		t.Fatal("failed restore damaged the database")
	}
}
