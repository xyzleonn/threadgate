package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"schleuse/internal/vpnclient"
)

type killSwitch interface {
	State(ctx context.Context) (vpnclient.KillSwitchState, error)
	Set(ctx context.Context, on bool) error
}

const (
	killSwitchTimeout = 10 * time.Second
	killSwitchRetry   = 500 * time.Millisecond
)

var errKillSwitchUnproven = errors.New("der Kill Switch geht erst bei „Gesichert“ an")

// enableKillSwitch blocks everything outside the tunnel. If the server does not
// answer afterwards, the rules do not fit and are taken back.
func enableKillSwitch(ctx context.Context, vpn tunnel, probe prober, ks killSwitch, retry time.Duration) error {
	if !proven(ctx, vpn, probe) {
		return errKillSwitchUnproven
	}
	sctx, cancel := context.WithTimeout(ctx, killSwitchTimeout)
	defer cancel()
	err := ks.Set(sctx, true)
	if errors.Is(err, vpnclient.ErrKillSwitchMissing) {
		return err
	}
	for range 3 {
		if err != nil {
			break
		}
		if proven(ctx, vpn, probe) {
			return nil
		}
		select {
		case <-ctx.Done():
			err = ctx.Err()
		case <-time.After(retry):
		}
	}
	if err == nil {
		err = errors.New("der Server antwortet mit Kill Switch nicht mehr, passt die Installation noch zum VPN-Profil?")
	}
	// Even after Ctrl+C the traffic must not stay blocked by accident.
	if off := releaseKillSwitch(context.WithoutCancel(ctx), ks); off != nil {
		return off
	}
	return fmt.Errorf("der Kill Switch ist wieder aus: %w", err)
}

func releaseKillSwitch(ctx context.Context, ks killSwitch) error {
	ctx, cancel := context.WithTimeout(ctx, killSwitchTimeout)
	defer cancel()
	if err := ks.Set(ctx, false); err != nil {
		return fmt.Errorf("das Internet ist noch gesperrt, der Kill Switch ging nicht aus: %w", err)
	}
	return nil
}

func proven(ctx context.Context, vpn tunnel, probe prober) bool {
	t, err := vpn.Tunnel(ctx)
	if err != nil || t.State != vpnclient.Connected {
		return false
	}
	if _, ok := probe.LocalAddr(ctx, t.Interface); !ok {
		return false
	}
	_, err = probe.Probe(ctx)
	return err == nil
}

// disconnect ends the tunnel on request of the user. The kill switch only
// guards against the unwanted end, so it goes off too, but last.
func disconnect(ctx context.Context, vpn tunnel, ks killSwitch) error {
	if err := vpn.Disconnect(ctx); err != nil {
		return timeoutError(err)
	}
	if s, err := ks.State(ctx); err == nil && s != vpnclient.KillSwitchOn {
		return nil
	}
	return releaseKillSwitch(ctx, ks)
}

func (a app) switchKillSwitch(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New("verwendung: threadgate killswitch on|off|status")
	}
	switch args[0] {
	case "on":
		if err := enableKillSwitch(ctx, a.vpn, a.probe, a.killSwitch, a.retry); err != nil {
			return err
		}
	case "off":
		if err := releaseKillSwitch(ctx, a.killSwitch); err != nil {
			return err
		}
	case "status":
	default:
		return errors.New("verwendung: threadgate killswitch on|off|status")
	}
	s, err := a.killSwitch.State(ctx)
	if err != nil {
		return err
	}
	switch s {
	case vpnclient.KillSwitchOn:
		a.say("Kill Switch: an")
	case vpnclient.KillSwitchOff:
		a.say("Kill Switch: aus")
	default:
		a.say("Kill Switch: nicht installiert, siehe desktop/README.md")
	}
	return nil
}
