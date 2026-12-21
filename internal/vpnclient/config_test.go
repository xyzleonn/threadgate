package vpnclient

import (
	"fmt"
	"net/netip"
	"strings"
	"testing"

	"schleuse/internal/peers"
	"schleuse/internal/wg"
)

func testKey(t *testing.T) wg.Key {
	t.Helper()
	k, err := wg.GeneratePrivateKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// panelConfig renders a config with the server's own code, so the parser is
// tested against what the panel really hands out.
func panelConfig(t *testing.T, mode string) (peers.ClientConfig, string) {
	t.Helper()
	c := peers.ClientConfig{
		PrivateKey: testKey(t), PresharedKey: testKey(t), ServerPublicKey: testKey(t).PublicKey(),
		Address4: netip.MustParseAddr("10.66.0.12"), Address6: netip.MustParseAddr("fdd2:8840:f04b::12"),
		DNS: []string{"10.66.0.1"}, MTU: 1420, Endpoint: "203.0.113.10:51820", Mode: mode,
		Network: peers.Network{V4: netip.MustParsePrefix("10.66.0.0/24"), V6: netip.MustParsePrefix("fdd2:8840:f04b::/64")},
	}
	return c, c.Render()
}

func TestParsesThePanelsConfig(t *testing.T) {
	for mode, allowed := range map[string]string{
		peers.ModeFull:    "[0.0.0.0/0 ::/0]",
		peers.ModeVPNOnly: "[10.66.0.0/24 fdd2:8840:f04b::/64]",
	} {
		want, text := panelConfig(t, mode)
		// Windows line endings and comments must not matter.
		c, err := ParseConfig(strings.NewReader("# PC\r\n" + strings.ReplaceAll(text, "\n", "\r\n")))
		if err != nil {
			t.Fatal(err)
		}
		if c.PrivateKey != want.PrivateKey || c.PresharedKey == nil || *c.PresharedKey != want.PresharedKey ||
			c.PublicKey != want.ServerPublicKey {
			t.Error("keys differ")
		}
		if got := fmt.Sprint(c.Addresses); got != "[10.66.0.12/32 fdd2:8840:f04b::12/128]" {
			t.Errorf("addresses = %s", got)
		}
		if got := fmt.Sprint(c.AllowedIPs); got != allowed {
			t.Errorf("allowed = %s, want %s", got, allowed)
		}
		if fmt.Sprint(c.DNS) != "[10.66.0.1]" || c.MTU != 1420 || c.Keepalive != 25 || c.Endpoint != "203.0.113.10:51820" {
			t.Errorf("dns %v mtu %d keepalive %d endpoint %s", c.DNS, c.MTU, c.Keepalive, c.Endpoint)
		}
	}
}

func TestRejectsWhatItWouldHaveToIgnore(t *testing.T) {
	_, good := panelConfig(t, peers.ModeFull)
	drop := func(key string) string {
		var out []string
		for _, l := range strings.Split(good, "\n") {
			if !strings.HasPrefix(l, key+" ") {
				out = append(out, l)
			}
		}
		return strings.Join(out, "\n")
	}
	cases := map[string]string{
		"empty":           "",
		"command":         strings.Replace(good, "[Peer]", "PostUp = true\n[Peer]", 1),
		"second peer":     good + "\n[Peer]\n",
		"duplicate":       good + "\nEndpoint = 203.0.113.11:51820\n",
		"unknown section": good + "\n[Other]\n",
		"before section":  "MTU = 1420\n" + good,
		"bad endpoint":    drop("Endpoint") + "\nEndpoint = 203.0.113.10\n",
		"bad port":        drop("Endpoint") + "\nEndpoint = 203.0.113.10:0\n",
		"bad mtu":         strings.Replace(good, "1420", "99999", 1),
		"dns name":        strings.Replace(good, "DNS = 10.66.0.1", "DNS = example.org", 1),
		"dns family":      strings.Replace(good, "Address = 10.66.0.12/32, ", "Address = ", 1),
	}
	for _, key := range []string{"PrivateKey", "Address", "PublicKey", "AllowedIPs", "Endpoint"} {
		cases["no "+key] = drop(key)
	}
	for name, text := range cases {
		if _, err := ParseConfig(strings.NewReader(text)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestErrorsAndFormattingNeverShowKeys(t *testing.T) {
	want, good := panelConfig(t, peers.ModeFull)
	secret := want.PrivateKey.String()
	bare := strings.TrimRight(secret, "=")
	for name, text := range map[string]string{
		"key on its own line": "[Interface]\n" + secret + "\n",
		"unpadded":            "[Interface]\n" + bare + "\n",
		"wrong field":         "[Interface]\nMTU = " + secret + "\n",
		"wrong address":       "[Interface]\nAddress = " + secret + "\n",
		"wrong endpoint":      "[Peer]\nEndpoint = " + secret + "\n",
		"cut off":             strings.Replace(good, secret, secret[:40], 1),
		"as section":          "[" + secret + "]\n",
	} {
		_, err := ParseConfig(strings.NewReader(text))
		if err == nil {
			t.Fatalf("%s: accepted", name)
		}
		if strings.Contains(strings.ToLower(err.Error()), strings.ToLower(bare[:12])) {
			t.Errorf("%s: error shows the key", name)
		}
	}
	c, err := ParseConfig(strings.NewReader(good))
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		if got := fmt.Sprintf(format, c); got != "vpnclient.Config{…}" {
			t.Errorf("%s shows the config", format)
		}
	}
}
