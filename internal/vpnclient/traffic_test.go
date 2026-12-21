package vpnclient

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReadCounters(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "threadgate", "statistics")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"rx_bytes": "5000000000\n", "tx_bytes": "7\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if c, err := readCounters(root, "threadgate"); err != nil || c != (Counters{5_000_000_000, 7}) {
		t.Errorf("%v, %v", c, err)
	}
	if _, err := readCounters(root, "missing"); err == nil {
		t.Error("missing interface has counters")
	}
}

func TestRates(t *testing.T) {
	old := Counters{1000, 100}
	if r := (Counters{3000, 200}).Since(old, 2*time.Second); r != (Rates{1000, 50}) {
		t.Errorf("rates = %v", r)
	}
	for name, r := range map[string]Rates{
		"new tunnel":  (Counters{5, 200}).Since(old, time.Second),
		"no time":     (Counters{3000, 200}).Since(old, 0),
		"clock moved": (Counters{3000, 200}).Since(old, -time.Second),
	} {
		if r != (Rates{}) {
			t.Errorf("%s: %v", name, r)
		}
	}
}
