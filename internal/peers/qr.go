package peers

import (
	"fmt"
	"strings"

	"rsc.io/qr"
)

// qrQuietZone is the white border in modules required by the QR spec.
const qrQuietZone = 4

// QRSVG renders text as a QR code in SVG. It uses one <path>, no scripts,
// no external references and no inline styles, so it fits the strict CSP
// and can be shown with {@html} without risk: the only variable part is
// the path geometry. Always black on white, also in dark mode: many
// scanners cannot read inverted codes.
func QRSVG(text string) (string, error) {
	// Level M tolerates ~15 % damage and still fits a full config.
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return "", err
	}
	size := code.Size + 2*qrQuietZone
	var path strings.Builder
	for y := range code.Size {
		for x := 0; x < code.Size; x++ {
			if !code.Black(x, y) {
				continue
			}
			// Merge horizontal runs into one rectangle: smaller SVG.
			start := x
			for x+1 < code.Size && code.Black(x+1, y) {
				x++
			}
			fmt.Fprintf(&path, "M%d %dh%dv1h-%dz", start+qrQuietZone, y+qrQuietZone, x-start+1, x-start+1)
		}
	}
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" `+
		`shape-rendering="crispEdges" role="img" aria-label="QR-Code mit der WireGuard-Konfiguration">`+
		`<rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="%s"/></svg>`,
		size, size, size, size, path.String()), nil
}
