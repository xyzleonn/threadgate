package peers

import (
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// FieldError is a validation error for one settings field, with a German
// message for the UI.
type FieldError struct {
	Field string
	Msg   string
}

func (e *FieldError) Error() string { return e.Field + ": " + e.Msg }

// NormalizeEndpoint checks "host:port". Host may be an IP address or a DNS
// name; IPv6 addresses need brackets.
func NormalizeEndpoint(s string) (string, error) {
	bad := &FieldError{Field: "endpoint",
		Msg: "Server-Adresse muss die Form host:port haben, z. B. 203.0.113.10:51820 oder vpn.example.org:51820."}
	s = strings.TrimSpace(s)
	host, portStr, err := net.SplitHostPort(s)
	if err != nil || host == "" {
		return "", bad
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return "", bad
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.Zone() != "" || ip.IsUnspecified() {
			return "", bad
		}
		return netip.AddrPortFrom(ip, uint16(port)).String(), nil //nolint:gosec // range checked
	}
	if !validHostname(host) {
		return "", bad
	}
	return strings.ToLower(host) + ":" + strconv.Itoa(port), nil
}

// validHostname follows RFC 1123: labels of 1–63 letters, digits and
// hyphens, not starting or ending with a hyphen, total ≤ 253.
func validHostname(h string) bool {
	h = strings.TrimSuffix(h, ".")
	if len(h) == 0 || len(h) > 253 {
		return false
	}
	for label := range strings.SplitSeq(h, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !isHostnameChar(c) {
				return false
			}
		}
	}
	return true
}

// NormalizeDNS checks a list of 1–3 DNS server IP addresses.
func NormalizeDNS(in []string) ([]string, error) {
	bad := &FieldError{Field: "dns", Msg: "Gib 1 bis 3 DNS-Server als IP-Adressen an."}
	if len(in) < 1 || len(in) > 3 {
		return nil, bad
	}
	out := make([]string, 0, len(in))
	for _, s := range in {
		ip, err := netip.ParseAddr(strings.TrimSpace(s))
		if err != nil || ip.Zone() != "" || ip.IsUnspecified() {
			return nil, bad
		}
		out = append(out, ip.String())
	}
	return out, nil
}

func isHostnameChar(c rune) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-'
}
