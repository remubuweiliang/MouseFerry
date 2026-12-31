import AppKit

let image = NSImage(contentsOfFile: "mark.svg")!
let out = NSBitmapImageRep(data: image.tiffRepresentation!)!
try out.representation(using: .png, properties: [:])!.write(to: URL(fileURLWithPath: "build/mark.png"))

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
    try ("\u{feff}" + nsis.joined(separator: "\n") + "\n").write(
        toFile: "build/languages.nsh", atomically: true, encoding: .utf8)
}
