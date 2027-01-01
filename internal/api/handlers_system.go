package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"schleuse/internal/peers"
	"schleuse/internal/stats"
	"schleuse/internal/wg"
)

type healthResponse struct {
	Status    string `json:"status"` // "ok" or "degraded"
	Version   string `json:"version"`
	WireGuard string `json:"wireguard"` // "up" or "down"
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	resp := healthResponse{Status: "ok", Version: s.Version, WireGuard: "up"}
	if _, err := s.WG.Device(ctx); err != nil {
		resp.Status, resp.WireGuard = "degraded", "down"
		if !errors.Is(err, wg.ErrDeviceNotFound) {
			s.Logger.Warn("health: wireguard query failed", "err", err)
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

type statusJSON struct {
	Version   string `json:"version"`
	WireGuard struct {
		Up         bool   `json:"up"`
		Interface  string `json:"interface"`
		ListenPort int    `json:"listenPort"`
		PublicKey  string `json:"publicKey,omitempty"`
	} `json:"wireguard"`
	Checks struct {
		Forwarding string `json:"forwarding"`
		DNS        string `json:"dns"`
	} `json:"checks"`
	Devices struct {
		Active int `json:"active"`
		Total  int `json:"total"`
	} `json:"devices"`
	RxRate             float64 `json:"rxRate"`
	TxRate             float64 `json:"txRate"`
	EndpointConfigured bool    `json:"endpointConfigured"`
}

type snapshotJSON struct {
	Status  statusJSON   `json:"status"`
	Devices []deviceJSON `json:"devices"`
}

func (s *server) buildStatus(ctx context.Context, devices []peers.DeviceView, dev wg.Device, wgUp bool) (statusJSON, error) {
	var st statusJSON
	st.Version = s.Version
	st.WireGuard.Interface = s.Interface
	if wgUp {
		st.WireGuard.Up = true
		st.WireGuard.ListenPort = dev.ListenPort
		st.WireGuard.PublicKey = dev.PublicKey.String()
	}
	checks := s.Checks.Check(ctx)
	st.Checks.Forwarding, st.Checks.DNS = string(checks.Forwarding), string(checks.DNS)
	for _, d := range devices {
		st.Devices.Total++
		if d.Status == peers.StatusActive {
			st.Devices.Active++
		}
	}
	if s.Stats != nil {
		st.RxRate, st.TxRate = s.Stats.TotalRates()
	}
	settings, err := s.Peers.Settings(ctx)
	if err != nil {
		return st, err
	}
	st.EndpointConfigured = settings.Endpoint != ""
	return st, nil
}

func (s *server) snapshot(ctx context.Context) (snapshotJSON, error) {
	list, dev, wgUp, err := s.Peers.ListWithDevice(ctx)
	if err != nil {
		return snapshotJSON{}, err
	}
	st, err := s.buildStatus(ctx, list, dev, wgUp)
	if err != nil {
		return snapshotJSON{}, err
	}
	out := snapshotJSON{Status: st, Devices: make([]deviceJSON, len(list))}
	for i, v := range list {
		out.Devices[i] = toJSON(v)
	}
	return out, nil
}

func (s *server) status(w http.ResponseWriter, r *http.Request) {
	snap, err := s.snapshot(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, snap.Status)
}

// events streams a full snapshot every SSEInterval (docs/api.md).
func (s *server) events(w http.ResponseWriter, r *http.Request) {
	if n := s.sseStreams.Add(1); n > maxSSEStreams {
		s.sseStreams.Add(-1)
		writeError(w, http.StatusServiceUnavailable, "too_many_streams",
			"Zu viele offene Fenster. Schließ ein paar Tabs mit dem Panel.")
		return
	}
	defer s.sseStreams.Add(-1)

	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	write := func(format string, args ...any) bool {
		_ = rc.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if _, err := fmt.Fprintf(w, format, args...); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	sendSnapshot := func() bool {
		snap, err := s.snapshot(r.Context())
		if err != nil {
			s.Logger.Error("sse snapshot failed", "err", err)
			return write("event: error\ndata: {}\n\n")
		}
		b, _ := json.Marshal(snap)
		return write("event: snapshot\ndata: %s\n\n", b)
	}

	if !write("retry: 3000\n\n") || !sendSnapshot() {
		return
	}
	tick := time.NewTicker(s.SSEInterval)
	ping := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			if !write(": ping\n\n") {
				return
			}
		case <-tick.C:
			// End the stream when the session ends (logout elsewhere,
			// expiry, password change).
			if _, err := s.currentSession(r); err != nil {
				_ = write("event: logout\ndata: {}\n\n")
				return
			}
			if !sendSnapshot() {
				return
			}
		}
	}
}

type pointJSON struct {
	T  time.Time `json:"t"`
	Rx int64     `json:"rx"`
	Tx int64     `json:"tx"`
}

func (s *server) traffic(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rng := stats.Range(q.Get("range"))
	if rng == "" {
		rng = stats.Range24h
	}
	var deviceID int64
	if d := q.Get("device"); d != "" {
		id, err := strconv.ParseInt(d, 10, 64)
		if err != nil || id <= 0 {
			s.fail(w, r, peers.ErrNotFound)
			return
		}
		if _, err := s.Peers.Get(r.Context(), id); err != nil {
			s.fail(w, r, err)
			return
		}
		deviceID = id
	}
	series, err := stats.Traffic(r.Context(), s.Store.DB, rng, deviceID, s.Now(), s.Location)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	points := make([]pointJSON, len(series.Points))
	for i, p := range series.Points {
		points[i] = pointJSON{T: p.T.UTC(), Rx: p.Rx, Tx: p.Tx}
	}
	writeJSON(w, http.StatusOK, map[string]any{"range": series.Range, "bucket": series.Bucket, "points": points})
}

type settingsJSON struct {
	Endpoint string   `json:"endpoint"`
	DNS      []string `json:"dns"`
	MTU      int      `json:"mtu"`
	Theme    string   `json:"theme"`
	Version  string   `json:"version"`
	Network  struct {
		IPv4 string `json:"ipv4"`
		IPv6 string `json:"ipv6"`
	} `json:"network"`
}

func (s *server) writeSettings(w http.ResponseWriter, r *http.Request) {
	st, err := s.Peers.Settings(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := settingsJSON{Endpoint: st.Endpoint, DNS: st.DNS, MTU: st.MTU, Theme: st.Theme, Version: s.Version}
	if out.DNS == nil {
		out.DNS = []string{}
	}
	n := s.Peers.Network()
	out.Network.IPv4, out.Network.IPv6 = n.V4.String(), n.V6.String()
	writeJSON(w, http.StatusOK, out)
}

func (s *server) getSettings(w http.ResponseWriter, r *http.Request) { s.writeSettings(w, r) }

func (s *server) patchSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Endpoint *string   `json:"endpoint"`
		DNS      *[]string `json:"dns"`
		MTU      *int      `json:"mtu"`
		Theme    *string   `json:"theme"`
	}
	if err := decode(w, r, &in, false); err != nil {
		s.fail(w, r, err)
		return
	}
	if _, err := s.Peers.SaveSettings(r.Context(), peers.SettingsPatch{
		Endpoint: in.Endpoint, DNS: in.DNS, MTU: in.MTU, Theme: in.Theme,
	}); err != nil {
		s.fail(w, r, err)
		return
	}
	s.writeSettings(w, r)
}

// backup sends a consistent snapshot. It is built in a private temp dir
// first, so errors still produce a proper JSON error response.
func (s *server) backup(w http.ResponseWriter, r *http.Request) {
	dir, err := os.MkdirTemp("", "schleuse-backup-")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defer func() { _ = os.RemoveAll(dir) }()
	path := filepath.Join(dir, "backup.db")
	if err := s.Store.Backup(r.Context(), path); err != nil {
		s.fail(w, r, err)
		return
	}
	f, err := os.Open(path) //nolint:gosec // our own temp file
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defer func() { _ = f.Close() }()
	name := "schleuse-backup-" + s.Now().In(s.Location).Format("20060102-1504") + ".db"
	h := w.Header()
	h.Set("Content-Type", "application/vnd.sqlite3")
	h.Set("Content-Disposition", `attachment; filename="`+name+`"`)
	h.Set("Cache-Control", "no-store")
	if fi, err := f.Stat(); err == nil {
		h.Set("Content-Length", strconv.FormatInt(fi.Size(), 10))
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, f)
	s.Logger.Info("backup downloaded", "client", clientIP(r))
}
