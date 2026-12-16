package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"time"
)

// healthCmd is what the install script asks before it keeps an update. It
// spares the server an extra tool such as curl.
func healthCmd(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("health", flag.ContinueOnError)
	fs.SetOutput(stderr)
	url := fs.String("url", "http://127.0.0.1:8787/api/health", "Health-Adresse des Dienstes")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, *url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return errors.New("dienst antwortet nicht")
	}
	defer func() { _ = resp.Body.Close() }()
	var h struct {
		Status    string `json:"status"`
		Version   string `json:"version"`
		WireGuard string `json:"wireguard"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&h) != nil {
		return fmt.Errorf("unerwartete Antwort (HTTP %d)", resp.StatusCode)
	}
	if h.Status != "ok" || h.WireGuard != "up" {
		return fmt.Errorf("status %q, wireguard %q", h.Status, h.WireGuard)
	}
	_, err = fmt.Fprintf(stdout, "ok, Version %s\n", h.Version)
	return err
}
