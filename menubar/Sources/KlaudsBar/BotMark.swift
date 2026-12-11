import AppKit

/// The menu bar mark: a bot head with an antenna on a 24-unit grid (y up). The head fills from the
/// bottom up with usage; the eyes stay cut out of the fill so the face reads at any level.
enum BotMark {
    private static let head = NSRect(x: 3.5, y: 4, width: 17, height: 12)
    private static let headRadius: CGFloat = 4
    private static let eyes = [NSRect(x: 8, y: 8.5, width: 2.2, height: 4), NSRect(x: 13.8, y: 8.5, width: 2.2, height: 4)]
    private static let antennaTip = NSPoint(x: 12, y: 20.4)

    /// Template image for the menu bar, the head filled up to `usage` percent.
    static func menuBarImage(usage: Double?) -> NSImage {
        let image = NSImage(size: NSSize(width: 18, height: 18), flipped: false) { rect in
            let scale = rect.width / 24
            let transform = AffineTransform(scale: scale)
            func scaled(_ path: NSBezierPath) -> NSBezierPath {
                path.transform(using: transform)
                return path
            }
            let headPath = scaled(NSBezierPath(roundedRect: head, xRadius: headRadius, yRadius: headRadius))
            let eyesPath = NSBezierPath()
            for eye in eyes {
                eyesPath.append(NSBezierPath(roundedRect: eye, xRadius: eye.width / 2, yRadius: eye.width / 2))
            }
            _ = scaled(eyesPath)

            NSColor.black.set()
            let box = headPath.bounds
            let level = box.minY + box.height * min(max(usage ?? 0, 0), 100) / 100
            if level > box.minY {
                NSGraphicsContext.saveGraphicsState()
                let face = headPath.copy() as! NSBezierPath
                face.append(eyesPath)
                face.windingRule = .evenOdd
                face.addClip()
                NSRect(x: box.minX, y: box.minY, width: box.width, height: level - box.minY).fill()
                NSGraphicsContext.restoreGraphicsState()
            }
            NSGraphicsContext.saveGraphicsState()
            NSRect(x: box.minX, y: level, width: box.width, height: box.maxY - level).clip()
            eyesPath.fill()
            NSGraphicsContext.restoreGraphicsState()

            let stroke: CGFloat = 1.4
            headPath.lineWidth = stroke
            headPath.stroke()

            let antenna = NSBezierPath()
            antenna.move(to: NSPoint(x: 12, y: head.maxY))
            antenna.line(to: NSPoint(x: 12, y: antennaTip.y - 1))
            antenna.lineWidth = stroke
            antenna.lineCapStyle = .round
            scaled(antenna).stroke()
            let tip = 1.6
            scaled(NSBezierPath(ovalIn: NSRect(x: antennaTip.x - tip, y: antennaTip.y - tip, width: tip * 2, height: tip * 2))).fill()
            return true
        }
        image.isTemplate = true
        return image
    }
}
