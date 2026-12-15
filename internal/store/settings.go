package store

import (
	"context"
	"encoding/json"
	"time"
)

// Settings are the values the admin can change in the panel.
type Settings struct {
	Endpoint string   `json:"endpoint"` // host:port written into client configs
	DNS      []string `json:"dns"`      // DNS servers for client configs
	MTU      int      `json:"mtu"`      // 0 = let the client decide
	Theme    string   `json:"theme"`    // light | dark | system
}

// LoadSettings reads all settings, filling gaps from defaults.
func LoadSettings(ctx context.Context, q DBTX, defaults Settings) (Settings, error) {
	rows, err := q.QueryContext(ctx, `SELECT key, value FROM settings`)
	if err != nil {
		return Settings{}, err
	}
	defer func() { _ = rows.Close() }()
	s := defaults
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return Settings{}, err
		}
		var target any
		switch key {
		case "endpoint":
			target = &s.Endpoint
		case "dns":
			target = &s.DNS
		case "mtu":
			target = &s.MTU
		case "theme":
			target = &s.Theme
		default:
			continue // unknown keys from newer versions are ignored
		}
		if err := json.Unmarshal([]byte(value), target); err != nil {
			return Settings{}, err
		}
	}
	return s, rows.Err()
}

// SaveSetting stores one value as JSON. Callers validate first.
func SaveSetting(ctx context.Context, q DBTX, key string, value any, now time.Time) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = q.ExecContext(ctx, `INSERT INTO settings (key, value, updated_at) VALUES (?, ?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		key, string(b), now.Unix())
	return err
}
