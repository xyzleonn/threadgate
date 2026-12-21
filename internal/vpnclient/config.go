// Package vpnclient connects this computer to the Schleuse server through
// NetworkManager. It is the Linux counterpart of the Mac app's core.
package vpnclient

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"schleuse/internal/wg"
)

// maxConfigSize is far above any real config; it only stops wrong files.
const maxConfigSize = 64 << 10

// Config is a parsed wg-quick file as the panel hands it out: one interface,
// one peer. It holds the private key: never log or print it.
type Config struct {
	PrivateKey   wg.Key
	Addresses    []netip.Prefix
	DNS          []netip.Addr
	MTU          uint32 // 0: NetworkManager decides
	PublicKey    wg.Key
	PresharedKey *wg.Key
	AllowedIPs   []netip.Prefix
	Endpoint     string
	Keepalive    uint32
}

// String keeps the keys out of logs and error messages.
func (Config) String() string { return "vpnclient.Config{…}" }

// GoString does the same for %#v.
func (c Config) GoString() string { return c.String() }

// ParseConfig reads a wg-quick config. Everything it does not know is an
// error instead of being dropped: a silently ignored PostUp or second peer
// would change what the tunnel does. Errors name the line, never its content,
// because a malformed line may well be a key.
func ParseConfig(r io.Reader) (Config, error) {
	var c Config
	section := ""
	seen := map[string]bool{}
	sc := bufio.NewScanner(io.LimitReader(r, maxConfigSize))
	for n := 1; sc.Scan(); n++ {
		line, _, _ := strings.Cut(sc.Text(), "#")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") {
			section = strings.ToLower(line)
			if section != "[interface]" && section != "[peer]" {
				return Config{}, fmt.Errorf("zeile %d: unbekannter Abschnitt", n)
			}
			if seen[section] {
				return Config{}, fmt.Errorf("zeile %d: Abschnitt kommt doppelt vor", n)
			}
			seen[section] = true
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return Config{}, fmt.Errorf("zeile %d: kein gültiger Eintrag", n)
		}
		name := section + strings.ToLower(strings.TrimSpace(key))
		if err := c.set(name, strings.TrimSpace(value)); err != nil {
			return Config{}, fmt.Errorf("zeile %d: %w", n, err)
		}
		if seen[name] {
			return Config{}, fmt.Errorf("zeile %d: Eintrag kommt doppelt vor", n)
		}
		seen[name] = true
	}
	if sc.Err() != nil {
		return Config{}, errors.New("datei ist nicht lesbar")
	}
	for _, required := range []struct{ key, label string }{
		{"[interface]privatekey", "PrivateKey"},
		{"[interface]address", "Address"},
		{"[peer]publickey", "PublicKey"},
		{"[peer]allowedips", "AllowedIPs"},
		{"[peer]endpoint", "Endpoint"},
	} {
		if !seen[required.key] {
			return Config{}, fmt.Errorf("%s fehlt", required.label)
		}
	}
	for _, d := range c.DNS {
		if !slices.ContainsFunc(c.Addresses, func(p netip.Prefix) bool { return p.Addr().Is4() == d.Is4() }) {
			return Config{}, errors.New("DNS passt nicht zu den Adressen")
		}
	}
	return c, nil
}

func (c *Config) set(name, value string) error {
	var err error
	switch name {
	case "[interface]privatekey":
		c.PrivateKey, err = parseKey(value)
	case "[interface]address":
		c.Addresses, err = parsePrefixes(value)
	case "[interface]dns":
		for _, s := range splitList(value) {
			a, perr := netip.ParseAddr(s)
			if perr != nil || a.Zone() != "" {
				return errors.New("DNS ist keine IP-Adresse")
			}
			c.DNS = append(c.DNS, a)
		}
	case "[interface]mtu":
		c.MTU, err = parseNumber(value, 1280, 1500)
	case "[peer]publickey":
		c.PublicKey, err = parseKey(value)
	case "[peer]presharedkey":
		var k wg.Key
		k, err = parseKey(value)
		c.PresharedKey = &k
	case "[peer]allowedips":
		c.AllowedIPs, err = parsePrefixes(value)
		for i, p := range c.AllowedIPs {
			c.AllowedIPs[i] = p.Masked()
		}
	case "[peer]endpoint":
		host, port, serr := net.SplitHostPort(value)
		if serr != nil || host == "" {
			return errors.New("endpoint ist ungültig")
		}
		if _, err := parseNumber(port, 1, 65535); err != nil {
			return errors.New("endpoint ist ungültig")
		}
		c.Endpoint = value
	case "[peer]persistentkeepalive":
		c.Keepalive, err = parseNumber(value, 0, 65535)
	default:
		return errors.New("eintrag wird nicht unterstützt")
	}
	return err
}

func splitList(value string) []string {
	parts := strings.Split(value, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func parseKey(value string) (wg.Key, error) {
	k, err := wg.ParseKey(value)
	if err != nil || k == (wg.Key{}) {
		return wg.Key{}, errors.New("schlüssel ist ungültig") // the library error may quote the input
	}
	return k, nil
}

func parsePrefixes(value string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, s := range splitList(value) {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			a, aerr := netip.ParseAddr(s)
			if aerr != nil || a.Zone() != "" {
				return nil, errors.New("adresse ist ungültig")
			}
			p = netip.PrefixFrom(a, a.BitLen())
		}
		out = append(out, p)
	}
	return out, nil
}

func parseNumber(value string, low, high uint64) (uint32, error) {
	n, err := strconv.ParseUint(value, 10, 32)
	if err != nil || n < low || n > high {
		return 0, errors.New("zahl ist ungültig")
	}
	return uint32(n), nil
}
