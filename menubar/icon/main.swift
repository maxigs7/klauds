// Writes the app icon as an .iconset folder (for iconutil): make-icon <dir>.iconset
// The design is laid out on a 100-unit square (y down), the same as icon/klauds.svg.
import AppKit

guard CommandLine.arguments.count == 2 else {
    FileHandle.standardError.write(Data("usage: make-icon <dir>.iconset\n".utf8))
    exit(2)
}
let out = URL(fileURLWithPath: CommandLine.arguments[1], isDirectory: true)
try FileManager.default.createDirectory(at: out, withIntermediateDirectories: true)

func color(_ hex: Int) -> NSColor {
    NSColor(srgbRed: CGFloat(hex >> 16 & 0xFF) / 255, green: CGFloat(hex >> 8 & 0xFF) / 255,
            blue: CGFloat(hex & 0xFF) / 255, alpha: 1)
}
let night = color(0x26215C), lilac = color(0xAFA9EC), mint = color(0x5DCAA5)

/// Draws on Apple's 1024-pixel icon grid: the 100-unit design fills the 824-pixel body inset by 100.
func render(pixels: Int) -> Data {
    let rep = NSBitmapImageRep(
        bitmapDataPlanes: nil, pixelsWide: pixels, pixelsHigh: pixels, bitsPerSample: 8,
        samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB,
        bytesPerRow: 0, bitsPerPixel: 0)!
    NSGraphicsContext.saveGraphicsState()
    NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
    let unit = 8.24 * CGFloat(pixels) / 1024
    let inset = 100 * CGFloat(pixels) / 1024

    func rect(_ x: CGFloat, _ y: CGFloat, _ w: CGFloat, _ h: CGFloat) -> NSRect {
        NSRect(x: inset + x * unit, y: CGFloat(pixels) - inset - (y + h) * unit, width: w * unit, height: h * unit)
    }
    func point(_ x: CGFloat, _ y: CGFloat) -> NSPoint {
        NSPoint(x: inset + x * unit, y: CGFloat(pixels) - inset - y * unit)
    }
    func rounded(_ x: CGFloat, _ y: CGFloat, _ w: CGFloat, _ h: CGFloat, _ r: CGFloat) -> NSBezierPath {
        NSBezierPath(roundedRect: rect(x, y, w, h), xRadius: r * unit, yRadius: r * unit)
    }
    func line(_ a: NSPoint, _ b: NSPoint, _ width: CGFloat, _ color: NSColor) {
        let path = NSBezierPath()
        path.move(to: a)
        path.line(to: b)
        path.lineWidth = width * unit
        path.lineCapStyle = .round
        color.setStroke()
        path.stroke()
    }

    night.setFill()
    rounded(0, 0, 100, 100, 22).fill()

    // The other accounts: two smaller bots on either side.
    lilac.setFill()
    rounded(12, 48, 24, 20, 7).fill()
    rounded(64, 48, 24, 20, 7).fill()
    night.setFill()
    for x in [19, 26, 71, 78] as [CGFloat] {
        rounded(x, 54, 3.5, 7, 1.75).fill()
    }

    // The active account: the bot in front, antenna lit.
    line(point(50, 38), point(50, 29), 4, .white)
    mint.setFill()
    NSBezierPath(ovalIn: rect(45.5, 20.5, 9, 9)).fill()
    let head = rounded(30, 37, 40, 32, 11)
    head.lineWidth = 8 * unit
    night.setStroke()
    head.stroke()
    NSColor.white.setFill()
    head.fill()
    night.setFill()
    rounded(40, 47, 5, 10, 2.5).fill()
    rounded(55, 47, 5, 10, 2.5).fill()
    line(point(30, 76), point(70, 76), 4, mint)

    NSGraphicsContext.restoreGraphicsState()
    return rep.representation(using: .png, properties: [:])!
}

for points in [16, 32, 128, 256, 512] {
    for scale in [1, 2] {
        let name = scale == 1 ? "icon_\(points)x\(points).png" : "icon_\(points)x\(points)@2x.png"
        try render(pixels: points * scale).write(to: out.appendingPathComponent(name))
    }
}
