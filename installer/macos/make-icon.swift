// Draw the existing ui/icon.svg design using system frameworks; no image tooling required.
import AppKit
let directory = URL(fileURLWithPath: CommandLine.arguments[1], isDirectory: true)
try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
for size in [16, 32, 128, 256, 512] {
    for scale in [1, 2] {
        let pixels = size * scale
        let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: pixels, pixelsHigh: pixels,
            bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false,
            colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
        NSGraphicsContext.saveGraphicsState()
        NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
        let ctx = NSGraphicsContext.current!.cgContext
        ctx.scaleBy(x: CGFloat(pixels) / 64, y: CGFloat(pixels) / 64)
        ctx.setFillColor(NSColor(srgbRed: 1, green: 208.0/255, blue: 0, alpha: 1).cgColor)
        ctx.fill(CGRect(x: 0, y: 0, width: 64, height: 64))
        ctx.setStrokeColor(NSColor.black.cgColor); ctx.setLineWidth(7)
        // SVG y coordinates are inverted for CoreGraphics.
        ctx.move(to: CGPoint(x: 8, y: 50))
        ctx.addCurve(to: CGPoint(x: 33, y: 16), control1: CGPoint(x: 22, y: 48), control2: CGPoint(x: 24, y: 16))
        ctx.addCurve(to: CGPoint(x: 56, y: 50), control1: CGPoint(x: 42, y: 16), control2: CGPoint(x: 44, y: 46))
        ctx.strokePath()
        NSGraphicsContext.restoreGraphicsState()
        let suffix = scale == 2 ? "@2x" : ""
        try rep.representation(using: .png, properties: [:])!.write(to: directory.appendingPathComponent("icon_\(size)x\(size)\(suffix).png"))
    }
}
