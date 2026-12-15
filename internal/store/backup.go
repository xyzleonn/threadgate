package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// Backup writes a consistent snapshot of the database to dst (which must
// not exist yet) with mode 0600. It is safe while the server is running.
func (s *Store) Backup(ctx context.Context, dst string) error {
	if _, err := os.Stat(dst); err == nil {
		return fmt.Errorf("%s existiert schon", dst)
	}
	if _, err := s.DB.ExecContext(ctx, `VACUUM INTO ?`, dst); err != nil {
		return err
	}
	return os.Chmod(dst, 0o600)
}

// BackupTo streams a snapshot to w through a private temporary file.
func (s *Store) BackupTo(ctx context.Context, w io.Writer) error {
	dir, err := os.MkdirTemp("", "schleuse-backup-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	path := filepath.Join(dir, "backup.db")
	if err := s.Backup(ctx, path); err != nil {
		return err
	}
	f, err := os.Open(path) //nolint:gosec // path is inside our own temp dir
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	_, err = io.Copy(w, f)
	return err
}

// ErrLocked means another process (the running server) holds the database.
var ErrLocked = errors.New("database is in use by a running schleuse")

// Lock takes an exclusive advisory lock next to the database. The server
// holds it while running, so restore can refuse to run concurrently.
// Release it by closing the returned file.
func Lock(dbPath string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(dbPath+".lock", os.O_RDWR|os.O_CREATE, 0o600) //nolint:gosec // admin-chosen path
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil { //nolint:gosec // fd fits in int
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrLocked
		}
		return nil, err
	}
	return f, nil
}

// Restore replaces the database at dbPath with the snapshot at src.
// The current database is kept as dbPath.before-restore-<time>. The caller
// must hold the lock (see Lock).
func Restore(ctx context.Context, dbPath, src string, now time.Time) (keptAs string, err error) {
	if err := validateSnapshot(ctx, src); err != nil {
		return "", fmt.Errorf("backup ungültig: %w", err)
	}

	tmp := dbPath + ".restore-tmp"
	if err := copyFile(src, tmp); err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(tmp) }()

	if _, err := os.Stat(dbPath); err == nil {
		keptAs = dbPath + ".before-restore-" + now.UTC().Format("20060102-150405")
		if err := os.Rename(dbPath, keptAs); err != nil {
			return "", err
		}
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		_ = os.Remove(dbPath + suffix)
	}
	if err := os.Rename(tmp, dbPath); err != nil {
		return keptAs, err
	}
	return keptAs, nil
}

func validateSnapshot(ctx context.Context, path string) error {
	if _, err := os.Stat(path); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&"+url.Values{"_pragma": {"query_only(1)"}}.Encode())
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	var check string
	if err := db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&check); err != nil {
		return err
	}
	if check != "ok" {
		return fmt.Errorf("integrity check: %s", check)
	}
	var version int
	if err := db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	ms, err := loadMigrations()
	if err != nil {
		return err
	}
	if version < 1 || version > len(ms) {
		return fmt.Errorf("schema v%d passt nicht zu dieser Version (v1–v%d)", version, len(ms))
	}
	var n int
	if err := db.QueryRowContext(ctx,
		`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name IN ('admin', 'devices', 'settings')`).
		Scan(&n); err != nil {
		return err
	}
	if n != 3 {
		return errors.New("keine Schleuse-Datenbank")
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src) //nolint:gosec // admin-chosen path
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600) //nolint:gosec // derived from admin path
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
