package api

import (
	"net/http"
	"strconv"
	"time"

	"schleuse/internal/peers"
)

// deviceJSON is the Device type from docs/api.md.
type deviceJSON struct {
	ID              *int64     `json:"id"`
	Managed         bool       `json:"managed"`
	Name            string     `json:"name"`
	Kind            string     `json:"kind"`
	Mode            *string    `json:"mode"`
	Status          string     `json:"status"`
	IPv4            string     `json:"ipv4"`
	IPv6            *string    `json:"ipv6"`
	PublicKey       string     `json:"publicKey"`
	LastHandshakeAt *time.Time `json:"lastHandshakeAt"`
	RxBytesTotal    int64      `json:"rxBytesTotal"`
	TxBytesTotal    int64      `json:"txBytesTotal"`
	RxRate          float64    `json:"rxRate"`
	TxRate          float64    `json:"txRate"`
	CreatedAt       *time.Time `json:"createdAt"`
}

type setupJSON struct {
	Config   string `json:"config"`
	Filename string `json:"filename"`
	QRSVG    string `json:"qrSvg"`
}

type deviceWithSetup struct {
	Device deviceJSON `json:"device"`
	Setup  setupJSON  `json:"setup"`
}

func toJSON(v peers.DeviceView) deviceJSON {
	d := deviceJSON{
		Managed: v.Managed, Name: v.Name, Kind: v.Kind, Status: v.Status,
		PublicKey: v.PublicKey.String(), RxBytesTotal: v.RxBytesTotal, TxBytesTotal: v.TxBytesTotal,
		RxRate: v.RxRate, TxRate: v.TxRate,
	}
	if v.IPv4.IsValid() {
		d.IPv4 = v.IPv4.String()
	}
	if v.IPv6.IsValid() {
		s := v.IPv6.String()
		d.IPv6 = &s
	}
	if v.Managed {
		id, mode, created := v.ID, v.Mode, v.CreatedAt
		d.ID, d.Mode, d.CreatedAt = &id, &mode, &created
	}
	if !v.LastHandshakeAt.IsZero() {
		hs := v.LastHandshakeAt.UTC()
		d.LastHandshakeAt = &hs
	}
	return d
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, peers.ErrNotFound
	}
	return id, nil
}

func (s *server) listDevices(w http.ResponseWriter, r *http.Request) {
	list, err := s.Peers.List(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]deviceJSON, len(list))
	for i, v := range list {
		out[i] = toJSON(v)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) getDevice(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	v, err := s.Peers.Get(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toJSON(v))
}

func (s *server) createDevice(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
		Kind string `json:"kind"`
		Mode string `json:"mode"`
	}
	if err := decode(w, r, &in, false); err != nil {
		s.fail(w, r, err)
		return
	}
	v, setup, err := s.Peers.Create(r.Context(), peers.CreateInput{Name: in.Name, Kind: in.Kind, Mode: in.Mode})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, deviceWithSetup{Device: toJSON(v), Setup: setupJSON(setup)})
}

func (s *server) updateDevice(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var in struct {
		Name   *string `json:"name"`
		Kind   *string `json:"kind"`
		Paused *bool   `json:"paused"`
	}
	if err := decode(w, r, &in, false); err != nil {
		s.fail(w, r, err)
		return
	}
	v, err := s.Peers.Update(r.Context(), id, peers.Update{Name: in.Name, Kind: in.Kind, Paused: in.Paused})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toJSON(v))
}

func (s *server) deleteDevice(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.Peers.Delete(r.Context(), id); err != nil {
		s.fail(w, r, err)
		return
	}
	if s.Stats != nil {
		s.Stats.Forget(id)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) reissueDevice(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var in struct {
		Mode string `json:"mode"`
	}
	if err := decode(w, r, &in, true); err != nil {
		s.fail(w, r, err)
		return
	}
	v, setup, err := s.Peers.Reissue(r.Context(), id, in.Mode)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, deviceWithSetup{Device: toJSON(v), Setup: setupJSON(setup)})
}
