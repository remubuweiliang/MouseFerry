# MouseFerry

[简体中文](README.md) · [繁體中文](README.zh-Hant.md) · **English**

Use the mouse connected to your Mac to control a nearby Windows PC. Push through the shared screen edge to click, scroll and drag on Windows. Move back through the same edge to return to your Mac.

![A pointer crossing the shared edge between a Mac and a Windows screen](layout.svg)

**0.2.0 preview** · [Releases](https://github.com/remubuweiliang/MouseFerry/releases) · [MIT license](LICENSE)

## Installation

| Computer | Installer | What to do |
| --- | --- | --- |
| macOS 13 or later, Apple silicon or Intel | `MouseFerry-macOS.dmg` | Open the disk image, drag MouseFerry to Applications and open it from there. |
| Windows 10/11, x64 or ARM64 | `MouseFerry-Windows-Setup.exe` | Run the installer on the PC. It selects the architecture and installs for your user account. |

Get the installers from Releases or [build them from source](#build). A full local build puts both installers and `SHA256SUMS.txt` in `dist/`. Only the EXE needs to be copied to Windows.

- The Windows interface requires the [Microsoft Edge WebView2 Evergreen Runtime](https://developer.microsoft.com/microsoft-edge/webview2/). The app prompts you if it is missing.
- The Mac app is signed locally and has not been notarized by Apple. The Windows installer has no Authenticode signature. Your system may warn that it cannot verify the publisher. Check the source and file checksums. If your device policy blocks installation, keep system protections enabled and consider building from source.
- Both apps run on the signed-in user’s desktop. The installer adds no firewall exceptions, system services or startup items.

## Language

Use the globe menu in the top right to choose **System default**, 简体中文, 繁體中文 or English. The interface and menus update without disconnecting or pairing again. Each computer saves its own choice.

- On startup, **System default** uses the first supported language in your system preferences. For Chinese, an explicit script takes precedence. Taiwan, Hong Kong and Macao default to Traditional Chinese. If no language matches, the app uses English. Restart the app after changing the system language.
- The Windows installer has its own language picker. The uninstaller remembers that choice. macOS chooses the language for system permission prompts.
- To upgrade from 0.1.0, quit both apps and install the new versions. Keep your identity and settings files to retain your pairing and screen layout.

## First pairing

1. **Join the same trusted LAN.** Both computers must be able to reach each other on the same IPv4 subnet. Wi-Fi and wired Ethernet can be mixed.
2. **Click “Start pairing” on Windows.** This opens a two-minute discovery window. If Windows Firewall asks, only allow access on trusted private networks.
3. **Select the PC on your Mac.** Check its name and IP address. If it does not appear, type the IPv4 address shown in the Windows app. Allow Local Network access on Mac when prompted.
4. **Enter the 8-digit Windows code on your Mac.** Check that both codes, names and addresses match your devices before clicking “Codes match, allow control” on Windows. A request expires after 90 seconds or three incorrect attempts. Close the dialog to reject an unexpected request.
5. **Grant Accessibility access on Mac.** Click “Allow” and enable MouseFerry in System Settings → Privacy & Security → Accessibility. If the change does not take effect, quit from the menu bar and reopen the app.

Each computer remembers the other’s identity. With both apps open on the same LAN, they reconnect automatically. To switch computers, click “Unpair” on both devices before starting a new pairing.

## Screen layout

On your Mac, drag the orange Windows screen or use the direction buttons. The blue line shows the part of the edge you can cross.

| Desk arrangement | Suggested settings |
| --- | --- |
| Windows on the right, both screens aligned and equally tall | Right, relative height 100%, vertical offset 0% |
| Windows on the left, 80% as tall as the Mac display, bottom edges aligned | Left, relative height 80%, vertical offset +10% |
| Windows centered above your Mac | Above, horizontal offset 0%, relative width based on actual screen widths |

Relative size compares physical height for side-by-side screens and physical width for stacked screens. The default is 100%. Offset measures the distance between screen centers as a percentage of the corresponding Mac screen dimension. Positive values move the PC right or down. MouseFerry maps positions using the desktop sizes reported by each system and keeps part of the edge open for the return trip.

- Touching the edge once keeps the pointer on Mac. Push a little farther to cross. While holding a mouse button, you stay on the current computer. Release it before crossing.
- You can move, click, double-click, drag within Windows and scroll. Left, right, middle and two common side buttons are supported. You can adjust pointer speed and scroll direction for Windows.
- **Emergency pause** works with `Ctrl + Option + M` on Mac and `Ctrl + Alt + M` on Windows. If the shortcut is unavailable, hold `Ctrl + Option` and move the mouse on Mac, or pause from the Windows system tray. Click “Resume sharing” to resume.
- Sharing continues when you close the window. Use the Mac menu bar or Windows system tray to reopen, pause or quit. The Windows app tries to release held buttons before exiting. On a normal return to Mac, it parks the pointer at the right edge of the Windows screen.

## Scope and troubleshooting

**Mac supplies the mouse and Windows receives it.** Each computer uses its primary display. Multiple independent pairs can share one LAN. Each computer trusts one other device at a time. A physical mouse on Windows cannot control the Mac. MouseFerry does not share keyboards, screen contents, clipboards or files. Cross-device file dragging and raw input for games are unsupported.

| Symptom | What to check |
| --- | --- |
| No PC in the list | Click “Start pairing” and check network access on both devices. Try the IP address if broadcasts are blocked. Ask the network administrator about client isolation on guest Wi-Fi. |
| Repeated reconnection attempts | Keep both computers unlocked and both apps open with sharing enabled. If the PC address changed, enter its new IP on Mac. The saved public key will still be checked. |
| Connected but unable to cross | Check Accessibility access, the primary display and the blue edge in the layout. Release all mouse buttons and keep pushing through the shared part of the edge. |
| Some Windows apps ignore clicks | [SendInput restrictions](https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-sendinput) can prevent input to elevated windows, the UAC secure desktop or sign-in screens. Use local Windows input there. |
| Sleep, screen lock or lost Wi-Fi | Sharing stops. The apps exchange heartbeats and end a session after about 2.2 seconds without a message. They retry after recovery and preserve manual pauses. |
| Pairing cannot be saved or one computer was reinstalled | Check write access to your app data directory. If only one side remembers the other, unpair it first. |

## Connection and storage

- Windows answers discovery on UDP `49837` and accepts connections on TCP `49836`. Discovery is limited to directly connected private or link-local IPv4 subnets. No public port forwarding, cloud account or relay is needed. Both settings windows load bundled resources.
- Pairing and control use separate TLS 1.3 application protocols. Each computer derives a short code from the current session’s [TLS exporter](https://www.rfc-editor.org/rfc/rfc8446#section-7.5). Mac checks your entry locally and Windows requires confirmation. The code is never included in discovery packets or session messages. Always compare both codes.
- On subsequent connections, both devices must prove possession of the paired Ed25519 private keys. TLS client and server certificates are checked against pinned public keys. Names and IP addresses identify devices in the interface and locate them on the LAN. During discovery, an unpaired PC can disclose its name and public device ID to other computers on the LAN.
- Mac stores its identity and settings in `~/Library/Application Support/MouseFerry/` with identity file mode `0600`. Windows uses `%LOCALAPPDATA%\MouseFerry\` and protects the identity with the current user’s DPAPI. Never share `identity` or `settings.json`.
- Uninstall from Installed apps on Windows and choose whether to remove your local identity and pairing settings. On Mac, unpair, quit from the menu bar and remove the app.

## Build

Use Go 1.24 or later, preferably a supported release. Tests use temporary files and loopback connections and do not move your physical pointer. Layout tests require Node.js 20 or later.

```sh
go mod download
go test -race ./...
go vet ./...
node --test layout.test.cjs
```

Install Xcode Command Line Tools on Mac. Run `bash release.sh app` to build a universal Mac app or `bash release.sh mac` to also create a DMG. Building both installers requires an NSIS version that supports ARM64 detection and the Go Windows resource tool.

```sh
brew install makensis
go install github.com/tc-hib/go-winres@v0.3.3
bash release.sh all
cd dist
shasum -a 256 -c SHA256SUMS.txt
```

You can also build the receiver directly on Windows for the current architecture.

```powershell
go build -trimpath -ldflags="-H windowsgui" -o MouseFerry.exe .
```

Translations live in three JSON files in [locales](locales/). Update all three together and preserve the `{seconds}` placeholder. Packaging generates the installer strings and Mac Local Network permission descriptions from these files.

Tests cover language selection and persistence, switching during pairing, coordinate mapping, edge crossings, clicks, drags, authorization, unexpected identities, disconnects, reconnection and screen locks. Accessibility permissions, pointer feel and application-specific Windows input still need verification on real machines.

Released under the [MIT license](LICENSE). See [third-party notices](THIRD_PARTY_NOTICES.txt).
