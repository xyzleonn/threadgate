package wg

import (
	"context"
	"net/netip"
	"slices"
	"sync"
	"time"
)

// Mock is an in-memory WireGuard interface for development and tests.
// It needs neither root nor a kernel module.
type Mock struct {
	mu     sync.Mutex
	device Device
	now    func() time.Time
	closed bool
	fail   []error // errors for the next mutating calls, in order
}

// FailNext makes the next mutating calls (UpsertPeer, RemovePeer) return
// the given errors, one per call. For testing error paths.
func (m *Mock) FailNext(errs ...error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.fail = append(m.fail, errs...)
}

// popFail must be called with m.mu held.
func (m *Mock) popFail() error {
	if len(m.fail) == 0 {
		return nil
	}
	err := m.fail[0]
	m.fail = m.fail[1:]
	return err
}

// NewMock returns a mock interface with a fresh server key.
// now may be nil, in which case time.Now is used.
func NewMock(name string, listenPort int, now func() time.Time) (*Mock, error) {
	priv, err := GeneratePrivateKey()
	if err != nil {
		return nil, err
	}
	if now == nil {
		now = time.Now
	}
	return &Mock{
		device: Device{Name: name, PublicKey: priv.PublicKey(), ListenPort: listenPort},
		now:    now,
	}, nil
}

// Device returns a deep copy of the current state.
func (m *Mock) Device(ctx context.Context) (Device, error) {
	if err := ctx.Err(); err != nil {
		return Device{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return Device{}, ErrDeviceNotFound
	}
	d := m.device
	d.Peers = make([]Peer, len(m.device.Peers))
	for i, p := range m.device.Peers {
		p.AllowedIPs = slices.Clone(p.AllowedIPs)
		d.Peers[i] = p
	}
	return d, nil
}

// UpsertPeer adds or updates a peer. Counters of an existing peer are kept,
// like in the kernel.
func (m *Mock) UpsertPeer(ctx context.Context, pc PeerConfig) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return ErrDeviceNotFound
	}
	if err := m.popFail(); err != nil {
		return err
	}
	allowed := slices.Clone(pc.AllowedIPs)
	// Like the kernel: an allowed IP belongs to exactly one peer, so it
	// moves from any other peer to this one.
	for i := range m.device.Peers {
		if m.device.Peers[i].PublicKey == pc.PublicKey {
			continue
		}
		m.device.Peers[i].AllowedIPs = slices.DeleteFunc(m.device.Peers[i].AllowedIPs,
			func(p netip.Prefix) bool { return slices.Contains(allowed, p) })
	}
	for i := range m.device.Peers {
		if m.device.Peers[i].PublicKey == pc.PublicKey {
			m.device.Peers[i].HasPresharedKey = pc.PresharedKey != Key{}
			m.device.Peers[i].AllowedIPs = allowed
			return nil
		}
	}
	m.device.Peers = append(m.device.Peers, Peer{
		PublicKey:       pc.PublicKey,
		HasPresharedKey: pc.PresharedKey != Key{},
		AllowedIPs:      allowed,
	})
	return nil
}

// RemovePeer removes a peer if present.
func (m *Mock) RemovePeer(ctx context.Context, publicKey Key) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return ErrDeviceNotFound
	}
	if err := m.popFail(); err != nil {
		return err
	}
	m.device.Peers = slices.DeleteFunc(m.device.Peers, func(p Peer) bool {
		return p.PublicKey == publicKey
	})
	return nil
}

// Close marks the mock as gone; later calls return ErrDeviceNotFound.
func (m *Mock) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	return nil
}

// SimulateTraffic pretends that a peer did a handshake now and moved the
// given number of bytes. It is a no-op for unknown peers.
// rx is what the server received (device upload), tx what it sent.
func (m *Mock) SimulateTraffic(publicKey Key, rx, tx int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.device.Peers {
		p := &m.device.Peers[i]
		if p.PublicKey == publicKey {
			p.LastHandshake = m.now()
			p.ReceiveBytes += rx
			p.TransmitBytes += tx
			return
		}
	}
}

// Restart simulates the interface being re-created (for example by a
// reboot or `systemctl restart wg-quick@wg0`): all peers are dropped
// except those in keep, and every counter restarts at zero.
func (m *Mock) Restart(keep ...PeerConfig) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.device.Peers = m.device.Peers[:0]
	for _, pc := range keep {
		m.device.Peers = append(m.device.Peers, Peer{
			PublicKey:       pc.PublicKey,
			HasPresharedKey: pc.PresharedKey != Key{},
			AllowedIPs:      slices.Clone(pc.AllowedIPs),
		})
	}
}

var _ Interface = (*Mock)(nil)
