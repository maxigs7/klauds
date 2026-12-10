import AppKit

/// The klauds mark: a cloud of three lobes on a flat base, on a 24-unit grid with y up.
/// Shared by the menu bar icon and the app icon (icon/main.swift compiles this file too).
enum CloudMark {
    private struct Lobe {
        let center: NSPoint
        let radius: CGFloat
    }

    private static let base: CGFloat = 6
    private static let left = Lobe(center: NSPoint(x: 7, y: 10.5), radius: 4.5)
    private static let top = Lobe(center: NSPoint(x: 12, y: 13.5), radius: 5.5)
    private static let right = Lobe(center: NSPoint(x: 17, y: 10), radius: 4)

    static let bounds = NSRect(x: 2.5, y: base, width: 18.5, height: 13)

    static func path() -> NSBezierPath {
        let a = outerIntersection(right, top)
        let b = outerIntersection(top, left)
        let path = NSBezierPath()
        path.move(to: NSPoint(x: left.center.x, y: base))
        path.line(to: NSPoint(x: right.center.x, y: base))
        path.appendArc(withCenter: right.center, radius: right.radius, startAngle: 270, endAngle: angle(right, a), clockwise: false)
        path.appendArc(withCenter: top.center, radius: top.radius, startAngle: angle(top, a), endAngle: angle(top, b), clockwise: false)
        path.appendArc(withCenter: left.center, radius: left.radius, startAngle: angle(left, b), endAngle: 270, clockwise: false)
        path.close()
        return path
    }

    /// The cloud scaled so `bounds` maps to `width` at `origin` (bottom-left).
    static func path(width: CGFloat, origin: NSPoint) -> NSBezierPath {
        let scale = width / bounds.width
        let path = path()
        path.transform(using: AffineTransform(
            m11: scale, m12: 0, m21: 0, m22: scale,
            tX: origin.x - scale * bounds.minX, tY: origin.y - scale * bounds.minY))
        return path
    }

    /// Template image for the menu bar: the cloud's outline, filled from the bottom up to `usage` percent.
    static func menuBarImage(usage: Double?) -> NSImage {
        let image = NSImage(size: NSSize(width: 20, height: 16), flipped: false) { rect in
            let stroke: CGFloat = 1.5
            let width = min(rect.width - stroke, (rect.height - stroke) * bounds.width / bounds.height)
            let height = width * bounds.height / bounds.width
            let cloud = path(width: width, origin: NSPoint(x: rect.midX - width / 2, y: rect.midY - height / 2))
            NSColor.black.set()
            if let usage, usage > 0 {
                let box = cloud.bounds
                NSGraphicsContext.saveGraphicsState()
                cloud.addClip()
                NSRect(x: box.minX, y: box.minY, width: box.width, height: box.height * min(usage, 100) / 100).fill()
                NSGraphicsContext.restoreGraphicsState()
            }
            cloud.lineWidth = stroke
            cloud.lineJoinStyle = .round
            cloud.stroke()
            return true
        }
        image.isTemplate = true
        return image
    }

    /// Where two lobes' outlines cross on the outside of the cloud (the upper of the two crossings).
    private static func outerIntersection(_ p: Lobe, _ q: Lobe) -> NSPoint {
        let dx = q.center.x - p.center.x, dy = q.center.y - p.center.y
        let d = (dx * dx + dy * dy).squareRoot()
        let along = (p.radius * p.radius - q.radius * q.radius + d * d) / (2 * d)
        let h = (p.radius * p.radius - along * along).squareRoot()
        let mx = p.center.x + along * dx / d, my = p.center.y + along * dy / d
        let first = NSPoint(x: mx - h * dy / d, y: my + h * dx / d)
        let second = NSPoint(x: mx + h * dy / d, y: my - h * dx / d)
        return first.y > second.y ? first : second
    }

    private static func angle(_ lobe: Lobe, _ point: NSPoint) -> CGFloat {
        atan2(point.y - lobe.center.y, point.x - lobe.center.x) * 180 / .pi
    }
}
