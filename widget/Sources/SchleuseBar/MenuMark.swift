import AppKit
import SchleuseCore

extension MenuMark {
    /// The gate and thread of the app icon as a menu bar template image.
    /// The states differ in shape, so they read without colour.
    var image: NSImage {
        let image = NSImage(size: NSSize(width: 19, height: 16), flipped: false) { _ in
            let gate = NSBezierPath(
                roundedRect: NSRect(x: 4.75, y: 1.75, width: 9.5, height: 12.5), xRadius: 3, yRadius: 3)
            gate.lineWidth = 1.5
            NSColor.black.set()

            let thread = NSBezierPath()
            thread.move(to: NSPoint(x: 1, y: 6.6))
            thread.curve(to: NSPoint(x: 18, y: 9.4),
                         controlPoint1: NSPoint(x: 8.5, y: 5), controlPoint2: NSPoint(x: 10.5, y: 11))
            thread.lineWidth = 1.3
            thread.lineCapStyle = .round

            switch self {
            case .secured:
                gate.fill()
                gate.stroke()
                thread.stroke()
                // Inside the filled gate the thread is cut out.
                NSGraphicsContext.saveGraphicsState()
                gate.addClip()
                NSGraphicsContext.current?.compositingOperation = .destinationOut
                thread.lineWidth = 1.6
                thread.stroke()
                NSGraphicsContext.restoreGraphicsState()
            case .idle:
                gate.stroke()
            case .busy:
                gate.stroke()
                NSColor.black.withAlphaComponent(0.45).set()
                thread.stroke()
            case .problem:
                gate.stroke()
                NSBezierPath(roundedRect: NSRect(x: 8.6, y: 6.6, width: 1.8, height: 4.9), xRadius: 0.9, yRadius: 0.9)
                    .fill()
                NSBezierPath(ovalIn: NSRect(x: 8.5, y: 3.9, width: 2, height: 2)).fill()
            }
            return true
        }
        image.isTemplate = true
        return image
    }
}
