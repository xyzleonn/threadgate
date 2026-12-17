import AppKit
import SchleuseCore

extension MenuMark {
    /// The gate and thread of the app icon as a menu bar template image.
    /// The states differ in shape, so they read without colour.
    var image: NSImage {
        let image = NSImage(size: NSSize(width: 20, height: 17), flipped: false) { _ in
            // Drawn on 19 × 16 and scaled up to the weight of the system symbols.
            let scale = NSAffineTransform()
            scale.scaleX(by: 20.0 / 19, yBy: 17.0 / 16)
            scale.concat()
            let gate = NSBezierPath(
                roundedRect: NSRect(x: 4.75, y: 1.75, width: 9.5, height: 12.5), xRadius: 3, yRadius: 3)
            gate.lineWidth = 1.6
            NSColor.black.set()

            let thread = NSBezierPath()
            thread.move(to: NSPoint(x: 1, y: 6.6))
            thread.curve(to: NSPoint(x: 18, y: 9.4),
                         controlPoint1: NSPoint(x: 8.5, y: 5), controlPoint2: NSPoint(x: 10.5, y: 11))
            thread.lineWidth = 1.6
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
                thread.lineWidth = 2
                thread.stroke()
                NSGraphicsContext.restoreGraphicsState()
            case .idle:
                gate.stroke()
            case .busy:
                gate.stroke()
                // A dashed thread reads as "working" on any bar, unlike a faint one.
                thread.setLineDash([2.4, 2.6], count: 2, phase: 0)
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
