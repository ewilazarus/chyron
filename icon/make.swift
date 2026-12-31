// Makes the icons of both apps: icon/Chyron.icns, and icon_windows_amd64.syso, which "go build" puts into chyron.exe.
// Run it from the repository after changing the drawing, on a Mac with Go: swift icon/make.swift
import AppKit

// The tile is as large as a Mac's own, in a picture of 1024. Windows has no such margin. The TV is that of .github/icon.svg.
func svg(_ pixels: Int, mac: Bool) -> String {
  let small = pixels <= 32, side = mac ? 824.0 : 1024.0, at = (1024 - side) / 2, tv = side * (small ? 0.74 : 0.6)
  let scale = tv / 14.4, x = 512 - 8 * scale, y = 512 - 7.55 * scale
  let edge = small ? "" : "<rect x='\(at + 6)' y='\(at + 6)' width='\(side - 12)' height='\(side - 12)' rx='\(side * 0.225 - 6)' fill='none' stroke='#4a4f60' stroke-width='12'/>"
  return """
  <svg xmlns='http://www.w3.org/2000/svg' width='1024' height='1024' viewBox='0 0 1024 1024'>
  <defs><linearGradient id='g' x1='0' y1='0' x2='0' y2='1'><stop offset='0' stop-color='#2b2d39'/><stop offset='1' stop-color='#15161c'/></linearGradient></defs>
  <rect x='\(at)' y='\(at)' width='\(side)' height='\(side)' rx='\(side * 0.225)' fill='url(#g)'/>\(edge)
  <g transform='translate(\(x) \(y)) scale(\(scale))' fill='none' stroke-width='\(small ? 1.7 : 1.4)' stroke-linecap='round' stroke-linejoin='round'>
  <path stroke='#e9ebf2' d='M5 .9 8 3.9 11 .9M4.3 4.2h7.4a2.6 2.6 0 0 1 2.6 2.6v4.8a2.6 2.6 0 0 1-2.6 2.6H4.3a2.6 2.6 0 0 1-2.6-2.6V6.8a2.6 2.6 0 0 1 2.6-2.6z'/>
  <path stroke='#6ea8fe' stroke-width='\(small ? 2.4 : 2)' d='M5 \(small ? 10.6 : 11)h6'/></g></svg>
  """
}
func png(_ pixels: Int, mac: Bool) -> Data {
  let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: pixels, pixelsHigh: pixels, bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
  NSGraphicsContext.saveGraphicsState()
  NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
  NSGraphicsContext.current!.imageInterpolation = .high
  NSImage(data: svg(pixels, mac: mac).data(using: .utf8)!)!.draw(in: NSRect(x: 0, y: 0, width: pixels, height: pixels))
  NSGraphicsContext.restoreGraphicsState()
  return rep.representation(using: .png, properties: [:])!
}
func run(_ command: String...) throws {
  let p = Process()
  p.executableURL = URL(fileURLWithPath: "/usr/bin/env")
  p.arguments = command
  try p.run()
  p.waitUntilExit()
  if p.terminationStatus != 0 { fatalError(command.joined(separator: " ")) }
}
let temp = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString), set = temp.appendingPathComponent("Chyron.iconset")
try FileManager.default.createDirectory(at: set, withIntermediateDirectories: true)
for size in [16, 32, 128, 256, 512] {
  try png(size, mac: true).write(to: set.appendingPathComponent("icon_\(size)x\(size).png"))
  try png(size * 2, mac: true).write(to: set.appendingPathComponent("icon_\(size)x\(size)@2x.png"))
}
try run("iconutil", "-c", "icns", "-o", "icon/Chyron.icns", set.path)

let sizes = [16, 20, 24, 32, 40, 48, 64, 128, 256], pictures = sizes.map { png($0, mac: false) }
func little(_ n: Int, _ bytes: Int) -> Data { Data((0..<bytes).map { UInt8(n >> (8 * $0) & 255) }) }
var ico = little(0, 2) + little(1, 2) + little(sizes.count, 2), from = 6 + 16 * sizes.count
for (size, picture) in zip(sizes, pictures) {
  ico += little(size % 256, 1) + little(size % 256, 1) + little(0, 2) + little(1, 2) + little(32, 2) + little(picture.count, 4) + little(from, 4)
  from += picture.count
}
let file = temp.appendingPathComponent("chyron.ico"), list = temp.appendingPathComponent("winres.json")
try (ico + pictures.reduce(Data(), +)).write(to: file)
// Wails looks for number 3, for its windows.
try ##"{"RT_GROUP_ICON":{"#3":{"0000":"chyron.ico"}}}"##.write(to: list, atomically: true, encoding: .utf8)
try run("go", "run", "github.com/tc-hib/go-winres@v0.3.3", "make", "--arch", "amd64", "--in", list.path, "--out", "icon")
try FileManager.default.removeItem(at: temp)
