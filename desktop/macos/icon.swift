import AppKit

let folder = URL(fileURLWithPath: CommandLine.arguments[1])
for size in [16, 32, 128, 256, 512] {
  for scale in [1, 2] {
    let n = size * scale
    let bitmap = NSBitmapImageRep(
      bitmapDataPlanes: nil, pixelsWide: n, pixelsHigh: n, bitsPerSample: 8, samplesPerPixel: 4,
      hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
    NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: bitmap)
    let ctx = NSGraphicsContext.current!.cgContext
    ctx.scaleBy(x: CGFloat(n) / 48, y: CGFloat(n) / 48)
    ctx.translateBy(x: 4, y: 44)
    ctx.scaleBy(x: 1, y: -1)
    let bg = NSBezierPath(
      roundedRect: NSRect(x: 0, y: 0, width: 40, height: 40), xRadius: 9, yRadius: 9)
    NSGradient(
      starting: NSColor(srgbRed: 0.54, green: 0.65, blue: 0.35, alpha: 1),
      ending: NSColor(srgbRed: 0.17, green: 0.27, blue: 0.15, alpha: 1))!.draw(in: bg, angle: 80)
    ctx.setStrokeColor(NSColor.white.cgColor)
    ctx.setLineJoin(.round)
    ctx.setLineCap(.round)
    ctx.setLineWidth(2.6)
    ctx.addLines(between: [
      CGPoint(x: 8, y: 16), CGPoint(x: 20, y: 7), CGPoint(x: 32, y: 16), CGPoint(x: 32, y: 30),
      CGPoint(x: 8, y: 30),
    ])
    ctx.closePath()
    ctx.strokePath()
    ctx.setLineWidth(2.4)
    for (width, y) in [(6, 20), (3, 24)] {
      ctx.move(to: CGPoint(x: 20 - width, y: y))
      ctx.addQuadCurve(to: CGPoint(x: 20 + width, y: y), control: CGPoint(x: 20, y: y - width + 1))
      ctx.strokePath()
    }
    let name = "icon_\(size)x\(size)" + (scale == 1 ? "" : "@2x") + ".png"
    try bitmap.representation(using: .png, properties: [:])!.write(
      to: folder.appendingPathComponent(name))
  }
}
