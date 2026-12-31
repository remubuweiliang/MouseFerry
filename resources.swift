import AppKit

func rasterize(_ name: String) -> NSBitmapImageRep {
    let image = NSImage(contentsOfFile: "\(name).svg")!
    return NSBitmapImageRep(data: image.tiffRepresentation!)!
}
try rasterize("mark").representation(using: .png, properties: [:])!.write(to: URL(fileURLWithPath: "build/mark.png"))

// NSIS 需要自下而上排列的 BMP，macOS 系统编码器输出的负高度无法载入。
func writeSetupImage() throws {
    let image = rasterize("installer")
    let w = image.pixelsWide, h = image.pixelsHigh
    let padding = (4 - w * 3 % 4) % 4
    let size = (w * 3 + padding) * h
    var bmp = Data("BM".utf8)
    // BITMAPFILEHEADER 和 BITMAPINFOHEADER，单平面 24 位 BGR。
    for value in [54+size, 0, 54, 40, w, h, 1 | (24 << 16), 0, size, 0, 0, 0, 0] {
        withUnsafeBytes(of: UInt32(value).littleEndian) { bmp.append(contentsOf: $0) }
    }
    var pixel = [Int](repeating: 0, count: image.samplesPerPixel)
    for y in (0..<h).reversed() {
        for x in 0..<w {
            image.getPixel(&pixel, atX: x, y: y)
            bmp.append(contentsOf: [UInt8(pixel[2]), UInt8(pixel[1]), UInt8(pixel[0])])
        }
        bmp.append(Data(count: padding))
    }
    try bmp.write(to: URL(fileURLWithPath: "build/installer.bmp"))
}

// 从应用词典生成系统权限提示和安装程序文案，避免分开维护。
let target = CommandLine.arguments[1]
let locales = [("en", "English"), ("zh-Hans", "SimpChinese"), ("zh-Hant", "TradChinese")]
var nsis = locales.map { "!insertmacro MUI_LANGUAGE \"\($0.1)\"" }
for (tag, name) in locales {
    let data = try Data(contentsOf: URL(fileURLWithPath: "locales/\(tag).json"))
    let strings = try JSONDecoder().decode([String: String].self, from: data)
    if target != "windows" {
        let folder = URL(fileURLWithPath: CommandLine.arguments[2], isDirectory: true)
            .appendingPathComponent("Contents/Resources/\(tag).lproj", isDirectory: true)
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        let info = ["NSLocalNetworkUsageDescription": strings["localNetworkUsage"]!]
        let plist = try PropertyListSerialization.data(fromPropertyList: info, format: .binary, options: 0)
        try plist.write(to: folder.appendingPathComponent("InfoPlist.strings"))
    }
    for key in strings.keys.filter({ $0.hasPrefix("setup") }).sorted() {
        let value = strings[key]!
            .replacingOccurrences(of: "$", with: "$$")
            .replacingOccurrences(of: "\"", with: "$\\\"")
            .replacingOccurrences(of: "\n", with: "$\\r$\\n")
        nsis.append("LangString \(key) ${LANG_\(name.uppercased())} \"\(value)\"")
    }
}
if target == "windows" || target == "all" {
    try writeSetupImage()
    try ("\u{feff}" + nsis.joined(separator: "\n") + "\n").write(
        toFile: "build/languages.nsh", atomically: true, encoding: .utf8)
}
