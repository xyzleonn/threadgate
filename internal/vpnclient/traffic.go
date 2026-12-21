package vpnclient

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Counters are the bytes of the tunnel interface since it came up.
type Counters struct{ Down, Up uint64 }

// Rates are bytes per second.
type Rates struct{ Down, Up float64 }

const sysClassNet = "/sys/class/net"

// ReadCounters returns the byte counters of a network interface.
func ReadCounters(iface string) (Counters, error) { return readCounters(sysClassNet, iface) }

func readCounters(root, iface string) (Counters, error) {
	read := func(name string) (uint64, error) {
		b, err := os.ReadFile(filepath.Join(root, filepath.Base(iface), "statistics", name)) // #nosec G304 -- kernel files
		if err != nil {
			return 0, err
		}
		return strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
	}
	down, err := read("rx_bytes")
	up, uerr := read("tx_bytes")
	return Counters{down, up}, errors.Join(err, uerr)
}

// Since returns the rates between two readings. Counters that went down
// belong to a new tunnel and must not look like a huge transfer.
func (c Counters) Since(old Counters, d time.Duration) Rates {
	if d <= 0 || c.Down < old.Down || c.Up < old.Up {
		return Rates{}
	}
	return Rates{float64(c.Down-old.Down) / d.Seconds(), float64(c.Up-old.Up) / d.Seconds()}
}
