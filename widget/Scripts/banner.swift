// Draws the README banner:
// swift Scripts/icon.swift /tmp/i.iconset && swift Scripts/banner.swift /tmp/i.iconset/icon_512x512@2x.png ../docs/img/banner.png
import AppKit

let arguments = CommandLine.arguments
let icon = NSImage(contentsOfFile: arguments[1])!
let width: CGFloat = 1000, height: CGFloat = 300

func colour(_ hex: Int, _ alpha: CGFloat = 1) -> NSColor {
    NSColor(srgbRed: CGFloat(hex >> 16 & 255) / 255, green: CGFloat(hex >> 8 & 255) / 255,
            blue: CGFloat(hex & 255) / 255, alpha: alpha)
}

// Drawn at twice the size for Retina screens.
let bitmap = NSBitmapImageRep(
    bitmapDataPlanes: nil, pixelsWide: Int(width) * 2, pixelsHigh: Int(height) * 2, bitsPerSample: 8,
    samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB,
    bytesPerRow: 0, bitsPerPixel: 0)!
bitmap.size = NSSize(width: width, height: height)
NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: bitmap)

let card = NSBezierPath(roundedRect: NSRect(x: 1, y: 1, width: width - 2, height: height - 2), xRadius: 24, yRadius: 24)
NSGraphicsContext.saveGraphicsState()
card.addClip()
NSGradient(starting: colour(0x0E1521), ending: colour(0x0A0E16))!.draw(in: card.bounds, angle: -90)
NSGradient(starting: colour(0x4C8DFF, 0.24), ending: colour(0x4C8DFF, 0))!.draw(
    fromCenter: NSPoint(x: 150, y: 190), radius: 0, toCenter: NSPoint(x: 150, y: 190), radius: 420, options: [])

// The app's mark, large and faint, on the right.
colour(0x4C8DFF, 0.13).setStroke()
let gate = NSBezierPath(roundedRect: NSRect(x: 815, y: 62, width: 140, height: 176), xRadius: 34, yRadius: 34)
gate.lineWidth = 20
gate.stroke()
let thread = NSBezierPath()
thread.move(to: NSPoint(x: 783, y: 128))
thread.curve(to: NSPoint(x: 987, y: 172), controlPoint1: NSPoint(x: 872, y: 107), controlPoint2: NSPoint(x: 898, y: 193))
thread.lineWidth = 10
thread.lineCapStyle = .round
thread.stroke()

// The icon file has a transparent border of one tenth on each side.
icon.draw(in: NSRect(x: 57, y: 114, width: 120, height: 120))

func write(_ text: String, x: CGFloat, y: CGFloat, size: CGFloat, weight: NSFont.Weight, colour: NSColor,
           rounded: Bool = false, spacing: CGFloat = 0) {
    var font = NSFont.systemFont(ofSize: size, weight: weight)
    if rounded, let descriptor = font.fontDescriptor.withDesign(.rounded) {
        font = NSFont(descriptor: descriptor, size: size)!
    }
    NSAttributedString(string: text, attributes: [.font: font, .foregroundColor: colour, .kern: spacing])
        .draw(at: NSPoint(x: x, y: y))
}

write("Threadgate", x: 196, y: 157, size: 52, weight: .semibold, colour: colour(0xF1F5F9), rounded: true)
write("Dein eigener VPN: WireGuard-Server, Web-Panel und native Mac-App", x: 198, y: 126, size: 18,
      weight: .regular, colour: colour(0xAAB9D0))
write("WIREGUARD  ·  LIQUID GLASS  /  KILL SWITCH  /  EIN SERVER", x: 198, y: 62, size: 12,
      weight: .semibold, colour: colour(0x6EA3FF, 0.85), spacing: 1.6)

NSGraphicsContext.restoreGraphicsState()
colour(0xFFFFFF, 0.10).setStroke()
card.lineWidth = 1
card.stroke()
try bitmap.representation(using: .png, properties: [:])!.write(to: URL(fileURLWithPath: arguments[2]))
