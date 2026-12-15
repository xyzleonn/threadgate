package peers

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/makiuchi-d/gozxing"
	gozxingqr "github.com/makiuchi-d/gozxing/qrcode"
	"rsc.io/qr"

	"schleuse/internal/wg"
)

func testConfig(t *testing.T, mode string) ClientConfig {
	t.Helper()
	k := func(b byte) wg.Key {
		var key wg.Key
		for i := range key {
			key[i] = b
		}
		return key
	}
	n, _ := ParseNetwork("10.66.0.0/24", "fdd2:8840:f04b::/64")
	a4, a6 := n.Addrs(10)
	return ClientConfig{
		PrivateKey: k(1), PresharedKey: k(2), ServerPublicKey: k(3),
		Address4: a4, Address6: a6, DNS: []string{"10.66.0.1"}, MTU: 1420,
		Endpoint: "203.0.113.10:51820", Mode: mode, Network: n,
	}
}

func TestRenderFull(t *testing.T) {
	got := testConfig(t, ModeFull).Render()
	want := `[Interface]
PrivateKey = AQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQE=
Address = 10.66.0.10/32, fdd2:8840:f04b::a/128
DNS = 10.66.0.1
MTU = 1420

[Peer]
PublicKey = AwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwM=
PresharedKey = AgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgI=
AllowedIPs = 0.0.0.0/0, ::/0
Endpoint = 203.0.113.10:51820
PersistentKeepalive = 25
`
	if got != want {
		t.Errorf("config mismatch\n--- got\n%s\n--- want\n%s", got, want)
	}
}

func TestRenderVPNOnlyWithoutOptional(t *testing.T) {
	c := testConfig(t, ModeVPNOnly)
	c.DNS, c.MTU = nil, 0
	got := c.Render()
	if !strings.Contains(got, "AllowedIPs = 10.66.0.0/24, fdd2:8840:f04b::/64\n") {
		t.Errorf("split tunnel AllowedIPs wrong:\n%s", got)
	}
	if strings.Contains(got, "DNS =") || strings.Contains(got, "MTU =") {
		t.Error("empty optional fields should be omitted")
	}
}

// TestQRDecodes renders the same code as QRSVG and decodes it with an
// independent decoder, so we know phones can read it.
func TestQRDecodes(t *testing.T) {
	text := testConfig(t, ModeFull).Render()
	svg, err := QRSVG(text)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"<script", "href", "style=", "onload", "onclick", "<foreignObject"} {
		if strings.Contains(svg, forbidden) {
			t.Errorf("svg contains %q", forbidden)
		}
	}

	code, _ := qr.Encode(text, qr.M)
	const scale = 4
	size := (code.Size + 2*qrQuietZone) * scale
	img := image.NewGray(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			mx, my := x/scale-qrQuietZone, y/scale-qrQuietZone
			c := color.Gray{Y: 255}
			if mx >= 0 && my >= 0 && mx < code.Size && my < code.Size && code.Black(mx, my) {
				c = color.Gray{Y: 0}
			}
			img.SetGray(x, y, c)
		}
	}
	bmp, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		t.Fatal(err)
	}
	res, err := gozxingqr.NewQRCodeReader().Decode(bmp, nil)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if res.GetText() != text {
		t.Fatalf("decoded text differs:\n%s", res.GetText())
	}
}

func TestNormalizeName(t *testing.T) {
	for in, want := range map[string]string{
		"iPhone":         "iPhone",
		"  Mac   Book  ": "Mac Book",
		"Büro-PC 🖥":      "Büro-PC 🖥",
		"\tTab\n":        "Tab",
	} {
		got, err := NormalizeName(in)
		if err != nil || got != want {
			t.Errorf("NormalizeName(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "   ", "a\u0007b", strings.Repeat("ü", 41)} {
		if _, err := NormalizeName(bad); err == nil {
			t.Errorf("NormalizeName(%q) accepted", bad)
		}
	}
}
