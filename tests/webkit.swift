import AppKit
import WebKit

// 在独立的非持久化 WebKit 实例中加载内嵌面板。此测试不需要网络、辅助功能或鼠标权限。
func read(_ path: String) throws -> String {
    try String(contentsOfFile: path, encoding: .utf8)
}
func fail(_ message: String) -> Never {
    FileHandle.standardError.write(Data((message + "\n").utf8))
    exit(1)
}
let app = NSApplication.shared
app.setActivationPolicy(.prohibited)
let config = WKWebViewConfiguration()
config.websiteDataStore = .nonPersistent()
let cases: [(String, Int, Int)] = [
    ("start", 1000, 690), ("pair", 750, 550), ("group", 1000, 690),
    ("eight", 800, 600), ("guest", 860, 640), ("discover", 1000, 690),
    ("rules", 750, 550), ("compact", 420, 680),
    ("language-windows", 1000, 690), ("language-mac", 780, 580), ("language-compact", 420, 680),
    ("help-windows", 940, 680), ("help-mac", 780, 580), ("help-compact", 420, 680),
    ("permission-zh-Hans", 1000, 690), ("permission-zh-Hant", 820, 600), ("permission-en", 750, 550),
    ("keyboard-zh-Hans",1000,690), ("keyboard-zh-Hant",810,590), ("keyboard-en",420,680),
    ("manage-zh-Hans",1000,690), ("manage-zh-Hant",810,590), ("manage-en",420,680),
    ("health-zh-Hans",1000,690), ("health-zh-Hant",815,570), ("health-en",420,680),
    ("chart-zh-Hans",1000,690), ("chart-zh-Hant",1000,690), ("chart-en",1000,690),
    ("edge-zh-Hans",1000,690), ("edge-zh-Hant",750,550), ("edge-en",420,680),
    ("active-zh-Hans",1000,690), ("active-zh-Hant",775,565), ("active-en",780,590),
    ("docs-zh-Hans", 1080, 720), ("docs-zh-Hant",1080,720), ("docs-en",1080,720)
]
let web = WKWebView(frame: NSRect(x: 0, y: 0, width: 1000, height: 690), configuration: config)
let test = try read("tests/panel.js")
let snapshots = CommandLine.arguments.contains("--snapshots")
final class Runner: NSObject, WKNavigationDelegate {
    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) { run(0) }
    func run(_ index: Int) {
        if index == cases.count { exit(0) }
        let (name, w, h) = cases[index]
        web.setFrameSize(NSSize(width:w, height:h))
        web.evaluateJavaScript("(\(test))('\(name)')") { value, err in
            if let err = err as NSError? { fail("\(name) \(err.userInfo)") }
            guard value as? String == "ok" else { fail("\(name) \(String(describing: value))") }
            DispatchQueue.main.asyncAfter(deadline: .now()+0.12) {
                web.evaluateJavaScript("[document.body.scrollWidth, innerWidth, document.body.scrollHeight, document.querySelectorAll('.screen').length]") { metrics, _ in
                    guard let m = metrics as? [Int], m[0] <= m[1]+1, m[3] > 0 else { fail("\(name) overflow \(String(describing:metrics))") }
                    if ["eight", "group", "docs-zh-Hans", "docs-zh-Hant", "docs-en"].contains(name) && m[2] > h+2 {
                        fail("\(name) footer clipped \(m[2]) > \(h)")
                    }
                    print("PASS \(name) \(m[1])×\(h)  content height \(m[2])")
                    if !snapshots { self.run(index+1); return }
                    web.takeSnapshot(with:nil) { image, error in
                        guard let bytes = image?.tiffRepresentation, let bitmap = NSBitmapImageRep(data:bytes),
                              let png = bitmap.representation(using:.png,properties:[:]) else { fail("snapshot \(name)") }
                        do {
                            try png.write(to:URL(fileURLWithPath:"build/ui-\(name).png"))
                        } catch { fail(error.localizedDescription) }
                        self.run(index+1)
                    }
                }
            }
        }
    }
}
let runner = Runner()
web.navigationDelegate = runner
let translations = try ["zh-Hans","zh-Hant","en"].map { "\"\($0)\":\(try read("locales/\($0).json"))" }.joined(separator:",")
var html = try read("panel.html")
if snapshots {
    html = html.replacingOccurrences(of:"</head>",with:"<style>*, *::before, *::after {transition:none!important;animation:none!important}</style></head>")
}
for (key, path) in [("/*STYLE*/","panel.css"),("/*GEOMETRY*/","layout.js"),("/*PANEL*/","panel.js"),("<!--MARK-->","mark.svg")] {
    html = try html.replacingOccurrences(of:key, with:read(path))
}
html = html.replacingOccurrences(of:"/*LANGUAGES*/",with:"{\(translations)}")
html = html.replacingOccurrences(of:"<!--VERSION-->",with:"0.5.0-test")
html = html.replacingOccurrences(of:"<!--INSTALL_DIR-->",with:#"D:\常用工具\Applications &amp; Software\MouseFerry"#)
web.loadHTMLString(html,baseURL:nil)
DispatchQueue.main.asyncAfter(deadline:.now()+35) { fail("WebKit timeout") }
app.run()
