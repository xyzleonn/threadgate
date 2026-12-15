// Package wg is the only place that talks to WireGuard.
//
// The rest of Schleuse depends on the Interface type, so it runs against an
// in-memory Mock during development and tests, and against the kernel via
// wgctrl in production. The interface (wg0) itself is created by systemd;
// Schleuse only adds, updates and removes peers.
package wg

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"golang.zx2c4.com/wireguard/wgctrl/wgtypes"
)

// Key is a WireGuard Curve25519 key. Re-exported so callers do not need to
// import wgtypes for the common case.
type Key = wgtypes.Key

// ErrDeviceNotFound means the WireGuard interface does not exist (yet).
var ErrDeviceNotFound = errors.New("wireguard device not found")

// Device is a read-only snapshot of the WireGuard interface.
type Device struct {
	Name       string
	PublicKey  Key
	ListenPort int
	Peers      []Peer
}

// Peer is a read-only snapshot of one peer as the kernel sees it.
// Counters are cumulative since the peer was added to the interface and
// restart at zero when the peer or the interface is re-created.
type Peer struct {
	PublicKey         Key
	HasPresharedKey   bool
	AllowedIPs        []netip.Prefix
	Endpoint          netip.AddrPort // zero value if the peer never connected
	LastHandshake     time.Time      // zero value if there was no handshake
	ReceiveBytes      int64          // bytes received from the peer (its upload)
	TransmitBytes     int64          // bytes sent to the peer (its download)
	KeepaliveInterval time.Duration
}

// PeerConfig describes a peer that Schleuse wants on the interface.
type PeerConfig struct {
	PublicKey    Key
	PresharedKey Key
	AllowedIPs   []netip.Prefix
}

// Interface is everything Schleuse needs from WireGuard.
//
// Implementations must be safe for concurrent use.
type Interface interface {
	// Device returns a snapshot of the interface and all its peers,
	// including peers Schleuse does not manage (the emergency device).
	Device(ctx context.Context) (Device, error)
	// UpsertPeer adds the peer or replaces its preshared key and allowed IPs.
	UpsertPeer(ctx context.Context, p PeerConfig) error
	// RemovePeer removes the peer. Removing a missing peer is not an error.
	RemovePeer(ctx context.Context, publicKey Key) error
	// Close releases resources.
	Close() error
}

// GeneratePrivateKey creates a new private key with the official library.
func GeneratePrivateKey() (Key, error) { return wgtypes.GeneratePrivateKey() }

// GeneratePresharedKey creates a new random preshared key.
func GeneratePresharedKey() (Key, error) { return wgtypes.GenerateKey() }

// ParseKey parses a base64-encoded key.
func ParseKey(s string) (Key, error) { return wgtypes.ParseKey(s) }
