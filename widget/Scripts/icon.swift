// Draws the app icon: swift Scripts/icon.swift <output.iconset>
// And the icons of the web panel: swift Scripts/icon.swift --web ../web/public
import AppKit

let web = CommandLine.arguments[1] == "--web"
let folder = URL(fileURLWithPath: CommandLine.arguments[web ? 2 : 1])
try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)

/// A full-bleed icon is an opaque square: the phone cuts its own corners.
func draw(_ pixels: Int, fullBleed: Bool = false) -> Data {
    let bitmap = NSBitmapImageRep(
        bitmapDataPlanes: nil, pixelsWide: pixels, pixelsHigh: pixels, bitsPerSample: 8,
        samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB,
        bytesPerRow: 0, bitsPerPixel: 0)!
    NSGraphicsContext.saveGraphicsState()
    NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: bitmap)
    let size = CGFloat(pixels)
    let tile = NSRect(x: 0, y: 0, width: size, height: size).insetBy(dx: fullBleed ? 0 : size * 0.1, dy: fullBleed ? 0 : size * 0.1)
    let corner = fullBleed ? 0 : tile.width * 0.225
    NSGradient(
        starting: NSColor(srgbRed: 0.42, green: 0.66, blue: 1, alpha: 1),
        ending: NSColor(srgbRed: 0.12, green: 0.34, blue: 0.82, alpha: 1)
    )!.draw(in: NSBezierPath(roundedRect: tile, xRadius: corner, yRadius: corner), angle: -90)

    // The mark: a square gate with one thread running through it.
    NSColor.white.setStroke()
    let gate = NSBezierPath(
        roundedRect: NSRect(x: size * 0.31, y: size * 0.27, width: size * 0.38, height: size * 0.46),
        xRadius: size * 0.09, yRadius: size * 0.09)
    gate.lineWidth = max(size * 0.058, 1.5)
    gate.stroke()

    let thread = NSBezierPath()
    thread.move(to: NSPoint(x: size * 0.17, y: size * 0.43))
    thread.curve(
        to: NSPoint(x: size * 0.83, y: size * 0.57),
        controlPoint1: NSPoint(x: size * 0.46, y: size * 0.37),
        controlPoint2: NSPoint(x: size * 0.54, y: size * 0.63))
    thread.lineWidth = max(size * 0.028, 1)
    thread.lineCapStyle = .round
    thread.stroke()
    NSGraphicsContext.restoreGraphicsState()
    return bitmap.representation(using: .png, properties: [:])!
}

if web {
    for (name, pixels) in [("apple-touch-icon", 180), ("icon-192", 192), ("icon-512", 512)] {
        try draw(pixels, fullBleed: true).write(to: folder.appendingPathComponent("\(name).png"))
    }
} else {
    for points in [16, 32, 128, 256, 512] {
        try draw(points).write(to: folder.appendingPathComponent("icon_\(points)x\(points).png"))
        try draw(points * 2).write(to: folder.appendingPathComponent("icon_\(points)x\(points)@2x.png"))
    }
}
