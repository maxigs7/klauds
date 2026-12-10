// Writes the app icon as an .iconset folder (for iconutil): make-icon <dir>.iconset
// Built by build.sh together with Sources/KlaudsBar/CloudMark.swift.
import AppKit

guard CommandLine.arguments.count == 2 else {
    FileHandle.standardError.write(Data("usage: make-icon <dir>.iconset\n".utf8))
    exit(2)
}
let out = URL(fileURLWithPath: CommandLine.arguments[1], isDirectory: true)
try FileManager.default.createDirectory(at: out, withIntermediateDirectories: true)

let purple = NSColor(srgbRed: 0x53 / 255, green: 0x4A / 255, blue: 0xB7 / 255, alpha: 1)

/// Draws on Apple's 1024-unit icon grid: an 824-unit body inset by 100, so the icon sits like the system's.
func render(pixels: Int) -> Data {
    let rep = NSBitmapImageRep(
        bitmapDataPlanes: nil, pixelsWide: pixels, pixelsHigh: pixels, bitsPerSample: 8,
        samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB,
        bytesPerRow: 0, bitsPerPixel: 0)!
    NSGraphicsContext.saveGraphicsState()
    NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
    let u = CGFloat(pixels) / 1024

    purple.setFill()
    NSBezierPath(roundedRect: NSRect(x: 100 * u, y: 100 * u, width: 824 * u, height: 824 * u),
                 xRadius: 185 * u, yRadius: 185 * u).fill()

    let back = CloudMark.path(width: 340 * u, origin: NSPoint(x: 400 * u, y: 485 * u))
    back.lineWidth = 30 * u
    NSColor.white.setStroke()
    back.stroke()

    let front = CloudMark.path(width: 440 * u, origin: NSPoint(x: 280 * u, y: 270 * u))
    NSColor.white.setFill()
    front.fill()
    front.lineWidth = 34 * u
    purple.setStroke()
    front.stroke()
    NSColor.white.setFill()
    front.fill()

    NSGraphicsContext.restoreGraphicsState()
    return rep.representation(using: .png, properties: [:])!
}

for points in [16, 32, 128, 256, 512] {
    for scale in [1, 2] {
        let name = scale == 1 ? "icon_\(points)x\(points).png" : "icon_\(points)x\(points)@2x.png"
        try render(pixels: points * scale).write(to: out.appendingPathComponent(name))
    }
}
