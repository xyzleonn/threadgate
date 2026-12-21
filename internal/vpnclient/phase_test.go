package vpnclient

import (
	"testing"
	"time"
)

// The cases of the Mac app's PhaseTests.
func TestConnectedIsOnlySafeWithARecentReply(t *testing.T) {
	s := time.Second
	for _, c := range []struct {
		name string
		o    Observation
		want Phase
	}{
		{"fresh reply", Observation{State: Connected, Replied: true, ReplyAge: 3 * s, UpFor: 60 * s}, PhaseSecured},
		{"limit", Observation{State: Connected, Replied: true, ReplyAge: 12 * s, UpFor: 60 * s}, PhaseSecured},
		{"old reply", Observation{State: Connected, Replied: true, ReplyAge: 30 * s, UpFor: 60 * s}, PhaseUnreachable},
		{"future reply", Observation{State: Connected, Replied: true, ReplyAge: -100 * s}, PhaseUnreachable},
		{"just up", Observation{State: Connected, UpFor: 2 * s}, PhaseChecking},
		{"no reply", Observation{State: Connected, UpFor: 20 * s}, PhaseUnreachable},
		{"bypass", Observation{State: Connected, BadRoute: true}, PhaseUnreachable},
		{"bypass with reply", Observation{State: Connected, Replied: true, ReplyAge: s, BadRoute: true}, PhaseUnreachable},
		{"unhealthy", Observation{State: Connected, Replied: true, Unhealthy: true}, PhaseUnreachable},
		{"disconnected", Observation{State: Disconnected, Replied: true}, PhaseDisconnected},
		{"connecting", Observation{State: Connecting, Replied: true}, PhaseConnecting},
		{"disconnecting", Observation{State: Disconnecting, Replied: true}, PhaseDisconnecting},
		{"missing", Observation{}, PhaseMissing},
	} {
		if got := c.o.Phase(); got != c.want {
			t.Errorf("%s: phase %d, want %d", c.name, got, c.want)
		}
	}
}
