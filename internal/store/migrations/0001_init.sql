-- Schleuse schema v1. See docs/data-model.md for the reasoning.
-- Times are Unix seconds (UTC). Keys are base64 strings.

-- Exactly one admin account, created via CLI.
CREATE TABLE admin (
    id            INTEGER PRIMARY KEY CHECK (id = 1),
    password_hash TEXT    NOT NULL, -- Argon2id, PHC string format
    created_at    INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL
) STRICT;

-- Browser sessions. Only a SHA-256 of the cookie token is stored.
CREATE TABLE sessions (
    token_hash   BLOB    PRIMARY KEY CHECK (length(token_hash) = 32),
    csrf_token   TEXT    NOT NULL,
    created_at   INTEGER NOT NULL,
    last_seen_at INTEGER NOT NULL,
    expires_at   INTEGER NOT NULL
) STRICT;
CREATE INDEX sessions_expires_at ON sessions (expires_at);

-- Devices managed by Schleuse. The emergency device from wg0.conf is not
-- in here; it is read live from the interface.
-- The device's private key is never stored. The preshared key must be,
-- otherwise the peer cannot be restored on wg0 after a reboot.
CREATE TABLE devices (
    id                INTEGER PRIMARY KEY,
    name              TEXT    NOT NULL UNIQUE COLLATE NOCASE
                              CHECK (length(trim(name)) BETWEEN 1 AND 40),
    kind              TEXT    NOT NULL
                              CHECK (kind IN ('phone', 'tablet', 'laptop', 'desktop', 'other')),
    mode              TEXT    NOT NULL
                              CHECK (mode IN ('full', 'vpn_only')),
    host              INTEGER NOT NULL UNIQUE
                              CHECK (host BETWEEN 10 AND 254), -- last octet / interface id
    public_key        TEXT    NOT NULL UNIQUE CHECK (length(public_key) = 44),
    preshared_key     TEXT    NOT NULL CHECK (length(preshared_key) = 44),
    paused            INTEGER NOT NULL DEFAULT 0 CHECK (paused IN (0, 1)),
    last_handshake_at INTEGER,          -- NULL until the first handshake
    created_at        INTEGER NOT NULL,
    updated_at        INTEGER NOT NULL
) STRICT;

-- Last kernel counter values per device, to turn cumulative counters into
-- deltas. If a counter goes down, wg0 or the peer was re-created.
CREATE TABLE counter_state (
    device_id  INTEGER PRIMARY KEY REFERENCES devices (id) ON DELETE CASCADE,
    rx_bytes   INTEGER NOT NULL CHECK (rx_bytes >= 0),
    tx_bytes   INTEGER NOT NULL CHECK (tx_bytes >= 0),
    updated_at INTEGER NOT NULL
) STRICT;

-- Traffic per device and hour. Nothing finer, nothing about destinations.
-- Rows older than 31 days are pruned.
CREATE TABLE traffic_hourly (
    device_id  INTEGER NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    hour_start INTEGER NOT NULL CHECK (hour_start % 3600 = 0),
    rx_bytes   INTEGER NOT NULL DEFAULT 0 CHECK (rx_bytes >= 0),
    tx_bytes   INTEGER NOT NULL DEFAULT 0 CHECK (tx_bytes >= 0),
    PRIMARY KEY (device_id, hour_start)
) STRICT, WITHOUT ROWID;
CREATE INDEX traffic_hourly_hour ON traffic_hourly (hour_start);

-- Small key/value settings (DNS servers, theme, ...). Values are JSON.
CREATE TABLE settings (
    key        TEXT    PRIMARY KEY,
    value      TEXT    NOT NULL CHECK (json_valid(value)),
    updated_at INTEGER NOT NULL
) STRICT;
