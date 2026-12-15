package store

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func openTemp(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sub", "schleuse.db")
	s, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, path
}

func TestOpenAppliesAllMigrations(t *testing.T) {
	s, _ := openTemp(t)
	ms, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	v, err := s.SchemaVersion(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if v != len(ms) {
		t.Fatalf("schema version %d, want %d", v, len(ms))
	}
}

func TestOpenIsIdempotent(t *testing.T) {
	ctx := context.Background()
	s, path := openTemp(t)
	_ = s.Close()
	s2, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("second open failed: %v", err)
	}
	defer func() { _ = s2.Close() }()
	v, _ := s2.SchemaVersion(ctx)
	if v == 0 {
		t.Fatal("schema version reset")
	}
}

func TestFilePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix permissions only")
	}
	_, path := openTemp(t)
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := fi.Mode().Perm(); perm != 0o600 {
		t.Errorf("db file mode %o, want 600", perm)
	}
}

func TestForeignKeysAndConstraints(t *testing.T) {
	ctx := context.Background()
	s, _ := openTemp(t)
	key := "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="

	insert := `INSERT INTO devices (name, kind, mode, host, public_key, preshared_key, created_at, updated_at)
	           VALUES (?, 'phone', 'full', ?, ?, ?, 0, 0)`
	if _, err := s.DB.ExecContext(ctx, insert, "iPhone", 10, key, key); err != nil {
		t.Fatal(err)
	}
	// Same name in different case must collide.
	if _, err := s.DB.ExecContext(ctx, insert, "IPHONE", 11, "B"+key[1:], key); err == nil {
		t.Error("duplicate name (case-insensitive) was accepted")
	}
	// Same host must collide: this is what prevents double IP assignment.
	if _, err := s.DB.ExecContext(ctx, insert, "iPad", 10, "C"+key[1:], key); err == nil {
		t.Error("duplicate host was accepted")
	}
	// Hosts below 10 are reserved for manual peers.
	if _, err := s.DB.ExecContext(ctx, insert, "Notfall", 2, "D"+key[1:], key); err == nil {
		t.Error("reserved host was accepted")
	}
	// Traffic for an unknown device must fail (foreign keys on).
	if _, err := s.DB.ExecContext(ctx,
		`INSERT INTO traffic_hourly (device_id, hour_start) VALUES (999, 3600)`); err == nil {
		t.Error("foreign key not enforced")
	}
	// Deleting a device cascades to its traffic.
	if _, err := s.DB.ExecContext(ctx,
		`INSERT INTO traffic_hourly (device_id, hour_start, rx_bytes) VALUES (1, 3600, 5)`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM devices WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = s.DB.QueryRowContext(ctx, `SELECT count(*) FROM traffic_hourly`).Scan(&n)
	if n != 0 {
		t.Errorf("traffic rows not cascaded: %d left", n)
	}
}
