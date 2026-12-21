package vpnclient

import "time"

// TunnelState is what NetworkManager says about the tunnel.
type TunnelState int

// The states of the tunnel. Missing means that no profile was imported.
const (
	Missing TunnelState = iota
	Disconnected
	Connecting
	Connected
	Disconnecting
)

// Phase is what the user sees. "Connected" alone is not enough: WireGuard has
// no connection setup, so NetworkManager reports a tunnel as active even if
// the server never answered.
type Phase int

// The phases of a connection, as in the Mac app.
const (
	PhaseMissing Phase = iota
	PhaseDisconnected
	PhaseConnecting
	PhaseDisconnecting
	PhaseChecking    // tunnel is up, first answer outstanding
	PhaseSecured     // the server answered through the tunnel just now
	PhaseUnreachable // tunnel is up, but the server does not answer
)

const (
	// ReplyValidFor is how long an answer counts as proof.
	ReplyValidFor = 12 * time.Second
	// FirstReplyWithin is how long the first answer may take.
	FirstReplyWithin = 8 * time.Second
)

// Observation is everything the phase depends on.
type Observation struct {
	State    TunnelState
	Replied  bool          // the server answered since the tunnel came up
	ReplyAge time.Duration // only with Replied
	UpFor    time.Duration
	// BadRoute means that traffic to the server bypasses the tunnel. An
	// answer proves nothing then.
	BadRoute bool
	// Unhealthy means that the server answered, but reported a problem.
	Unhealthy bool
}

// Phase derives the phase from an observation.
func (o Observation) Phase() Phase {
	switch o.State {
	case Disconnected:
		return PhaseDisconnected
	case Connecting:
		return PhaseConnecting
	case Disconnecting:
		return PhaseDisconnecting
	case Connected:
		switch {
		case o.BadRoute || o.Unhealthy:
			return PhaseUnreachable
		case o.Replied && o.ReplyAge >= 0 && o.ReplyAge <= ReplyValidFor:
			return PhaseSecured
		case !o.Replied && o.UpFor <= FirstReplyWithin:
			return PhaseChecking
		}
		return PhaseUnreachable
	default:
		return PhaseMissing
	}
}
