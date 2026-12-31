# MouseFerry

[简体中文](README.md) · [繁體中文](README.zh-Hant.md) · **English**

Use one mouse across **2 to 8 Macs or Windows PCs** on the same local network. Push through a screen edge to click, scroll and drag on a neighboring computer. You can start with the mouse on any computer in the group. A keyboard connected to another computer can follow the pointer once both computers opt in.

**v0.5.0 preview** · [Downloads and checksums](https://github.com/remubuweiliang/MouseFerry/releases) · [MIT license](LICENSE)

![Example group with a host on the left, a Windows PC to its right and another Mac above](docs/layout-en.png)

## Install or upgrade

This guide covers the v0.5.0 source. Check the version on the release page and use the checksums from the same release. If a matching package is unavailable, follow the build steps below.

| System | Installer | Instructions |
| --- | --- | --- |
| macOS 13 or later, Apple silicon or Intel | [MouseFerry-macOS.dmg](https://github.com/remubuweiliang/MouseFerry/releases) | Open the image, drag MouseFerry to Applications and launch it there. Allow MouseFerry under System Settings → Privacy & Security → Accessibility. Allow Local Network access when prompted. |
| Windows 10/11, x64 or ARM64 | [MouseFerry-Windows-Setup.exe](https://github.com/remubuweiliang/MouseFerry/releases) | Setup detects your architecture. On the Choose Install Location page, click Browse or type a path. Install the [WebView2 Evergreen Runtime](https://developer.microsoft.com/microsoft-edge/webview2/) if prompted. Allow firewall access only on trusted private networks. |

The Mac app has an ad hoc signature and has not been notarized by Apple. The Windows installer has no Authenticode publisher signature. Check the download source and [SHA256SUMS.txt](https://github.com/remubuweiliang/MouseFerry/releases). If device policy blocks installation, keep protections enabled and consider [building from source](#build-and-test). Installation adds no services, startup items or firewall rules.

**Upgrading from v0.3.x or v0.4.0** keeps your pairings, layout and mouse preferences. Quit MouseFerry from the Windows tray and press ⌘Q on Mac before updating. Existing mouse permissions stay in place. Keyboard sharing requires 0.4 or later on the host and both participating computers.

**Upgrading from 0.1 or 0.2 requires pairing again.** Quit the old app everywhere and update all computers first. MouseFerry preserves local identity, language, pause state and scroll direction. One-way permissions do not grant group control. Set up the new display layout after pairing. Versions 0.1 and 0.2 cannot connect to 0.3 or later.

Use the globe menu at the top right for System default, 简体中文, 繁體中文 or English. Each computer remembers its choice. Switching language keeps the session connected. Windows setup has its own language picker. macOS chooses the language for permission prompts.

### Choose or change the Windows installation folder

1. Run the installer without uninstalling first. New installations default to `%LOCALAPPDATA%\Programs\MouseFerry`. Upgrades prefill your existing folder.
2. Choose a new or empty folder you can write to, such as `D:\My Tools\MouseFerry`. Spaces and non-English characters are supported. Avoid drive roots and folders containing other files. Setup installs for the current user without administrator rights.
3. After installation, setup updates the shortcuts and uninstall entry. When you move the app, it removes only the installed files from the old folder. Pairings and settings stay in `%LOCALAPPDATA%\MouseFerry`. If Windows blocks desktop shortcuts, open `MouseFerry.exe` from the new folder.

Click **?** at the top right of the main window to check the app version. On Windows you can also see and copy the folder of the running executable.

## Create a group

1. Connect all computers to the same reachable LAN. Wi-Fi and Ethernet can be mixed. Choose a computer that stays on, such as a Mac mini, as the **host**. Either system can host, send and receive.
2. On a joining computer, click **Open pairing to join a group**. On the host, click **Add computer** and select the matching name and IP. If discovery fails, enter the IPv4 address shown on the joining computer.
3. Enter the **8-digit code** on the host. Check the names, addresses and digits on both screens. On the joining computer, click **Codes match, allow mutual control**. Discovery stays open for 2 minutes. Each request expires after 90 seconds or 3 incorrect attempts.
4. Repeat with the same host for each additional member. A group has one host and up to seven members. A computer can belong to one group at a time. Multiple groups can share a Wi-Fi network.

**Join only a group you trust.** The host stores and distributes the layout and relays mouse events between members. Each link is encrypted separately. The host can process the relayed events. Joining authorizes mutual mouse control by current and future approved members. Members do not need to pair individually with one another.

## Arrange displays

- On the host, drag displays to match your desk. Use rows, offsets, portrait screens or neighbors on any side. Edges snap together. Green lines mark touching edges. Select a reference display and use the directional buttons, or nudge with the arrow keys and hold Shift for larger steps. Zoom with plus and minus, drag empty space to pan and use Fit all to recenter.
- Each computer can report up to 16 independent displays. Its displays share one number. Mirrored displays count as one desktop. Arrange a computer’s own displays in its system settings first, then match the canvas. The operating system still handles local motion between its own monitors.
- The pointer travels to the nearest ready, online display in its path, skipping gaps and disconnected devices. Avoid overlaps. A diagonally isolated display needs some horizontal or vertical alignment with another. By default, the pointer crosses only where the displays line up.
- The last 64 saved layouts are matched by computer identity, display and desktop resolution. Display changes and membership changes end a crossing in progress. On the host, Reset layout asks for confirmation before restoring the current display positions and sizes and resetting mouse speed, edge crossing and scrolling for the whole group. Pairings are preserved.
- On the host, use the **Undo** and **Redo** arrows to revisit the last 20 changes to positions, sizes, speeds, mouse settings or a layout reset. Press ⌘Z or Ctrl+Z to undo and add Shift to redo. Windows also accepts Ctrl+Y. Each change is saved and shared with the group. Restarting, disconnecting or changing the display set clears edit history. Saved layouts remain available.

### Motion across 1440p and 1080p

Suppose two displays are the same physical size and report 2560×1440 and 1920×1080 desktops. With the edges aligned, a vertical position of 720 on the left maps to 540 on the right. With speed trim at 100%, 400 horizontal source units translate to about 300 destination units, and vice versa.

MouseFerry converts movement using desktop units per millimeter and retains fractional motion. macOS supplies logical desktop bounds and reported physical size. Windows supplies DPI-aware coordinates and raw monitor DPI. Missing dimensions are estimated using a common short edge.

1. **Set Display size first.** Match the actual height and position. Equal-height displays do not need a 75% height setting just because they have different pixel counts. Size adjustment ranges from 50% to 200%.
2. **Adjust Speed trim next.** Select a destination and start at 100%. The 50–300% multiplier applies to all displays on that computer. If the same hand movement moves the pointer 6 cm locally and 8 cm remotely, multiply the current setting by 6/8.
3. **Mouse settings** controls the delay, push distance and corner guard when first leaving the source computer, plus remote scroll direction. Acceleration, display metadata and network latency can still affect how motion feels.
4. **To cross the entire edge of two unequal displays**, turn on **Mouse settings → Use the full edge** on the host. This requires exactly two paired computers with one display each, both online, ready and running v0.5.0 or later. Leave the right edge of Windows a quarter of the way down to enter the Mac at the same relative height. Stacked displays map by width. Speed within each display, corner protection and drag protection stay in effect. This option starts off. Physical alignment applies whenever the requirements are unmet.

## Keyboard follows mouse

**Off by default. Each computer approves the other.** For example, connect a USB mouse to Windows and a Bluetooth keyboard to your Mac. Either computer can host the group.

1. On your Mac, turn on **Keyboard follows mouse**, select the Windows PC and click **Allow and enable**. Select the Mac and confirm on Windows too. Approve locally on each computer. Bring the pointer back first if it is on another computer.
2. Move the Windows mouse and click a text field to type there with the Mac keyboard. Move back and click a field on the Mac to type locally. Check the keyboard icon beside the destination or the label below the switch. When forwarding, the Mac menu bar shows the destination number. Hover over the menu bar or tray icon for its name. Switching computers does not select a text field.
3. Use **Manage keyboard access** next to the switch to check mutual approval or edit the list. Only the computers you check this time keep access. Saving removes offline peers too. Turn the switch off or choose **Stop keyboard sharing** from the menu bar or tray to keep sharing just the mouse. Approvals expire when the app quits. New members do not inherit them.
4. While sharing, a key held down locally stays local across a crossing. Release and press it again to forward it. On pause, disconnect, lock or a change of destination, MouseFerry attempts to release any forwarded keys. Move the pointer and check its destination before typing again.

Common editing shortcuts adapt automatically. **⌘C, ⌘V, ⌘X and ⌘Z** on a Mac become **Ctrl+C, Ctrl+V, Ctrl+X and Ctrl+Z** on Windows and vice versa. Each computer uses its own clipboard, so this does not paste across machines. MouseFerry sends physical key positions. The target’s keyboard layout and input method determine the characters. Lock keys, media keys, Fn and some system shortcuts stay local. Use one keyboard at a time.

**Approve only devices you trust.** The host relays keystrokes between members. Both the host and the recipient can process them, including passwords. MouseFerry keeps no keystroke history. Pause sharing before entering passwords or other sensitive information. If the system blocks keyboard access, check permissions and secure input, then check the switch and destination.

## Everyday use and recovery

| Situation | What happens |
| --- | --- |
| Reaching an edge | The first outward movement at the edge counts toward the push distance. New groups cross on first contact. If an upgrade still requires an extra push, open **Mouse settings** on the host, set **Edge delay** to **0 ms** and **Push distance** to **1**, then save. Corner protection still applies. |
| Quick returns | Moving outward to the last pixel of a shared edge takes you back. On a fast return or a move into a third display, the remaining motion is scaled to the new screen. If control is refused or the link drops, the pointer returns near its original crossing point when possible. |
| Mouse actions | Movement, double-clicks, left, right, middle, two side buttons, horizontal and vertical scrolling and dragging within a display are supported. Holding a button prevents switching computers. |
| Two mice in use | A group forwards one mouse at a time. Local input has priority. Move or click the target’s own mouse to take back control. A local drag blocks a new remote turn. |
| Emergency pause | Press **Ctrl + Option + M** on Mac or **Ctrl + Alt + M** on Windows. You can also pause from the menu bar or system tray. Pausing the host disconnects the group. |
| Disconnect, lock or sleep | The app restores the local pointer and attempts to release held buttons. The host must stay online. While it is away, each computer stays local. Connections resume after unlock, wake or recovery. |
| Remove or leave | On the host, use the member’s **•••** menu to remove pairing. On a member, click **Leave group**. Revocation on either side disconnects that link. Clear the old pairing at both ends before pairing again. |

Closing the window leaves the menu bar or tray app running. Clipboards, screen images and files stay local. Cross-computer file drags, login screens, the Windows secure desktop, elevated windows and raw game input are outside its scope.

## Troubleshooting and networking

Click the connection status at the top to open **Connection & crossings**. Choose a directly connected computer to see its version when available and up to 30 recent heartbeat round trips, including the current, median and peak times. Gaps mean a reply was late or missing. Interruptions count since launch and include a peer pausing or quitting. Pausing locally is excluded. Samples start fresh on reconnection. The last local edge result can point to corner protection, a missing neighbor or insufficient push. Diagnostics reuse existing heartbeats and stay in memory.

![Connection and crossings panel with simulated values](docs/health-en.png)

- **Pointer flickers at the edge.** Open **?** on both computers and compare **This session** before and after one attempt. For Windows → Mac, if **Started** stays the same on Windows, check the shared edge, corner protection and mouse settings. If **Started** goes up but **Received** on Mac stays the same, check the connection and whether someone is using the local Mac mouse. If **Received** on Mac and **Returned** on Windows both increase immediately, the pointer crossed and came straight back. Counts stay in local memory, reset when you quit and contain no pointer paths.
- Confirm pairing is open and versions are compatible. Computers must share a reachable private or link-local IPv4 subnet. Guest Wi-Fi isolation, VPNs and firewalls can interfere. Enter an IP manually when broadcast discovery is blocked. If a paired member moves, use its menu on the host to reconnect to its new address.
- If a device appears but input fails, check pause state, Mac Accessibility access and display alignment. A gray status on the host means offline or not ready.
- **ms** in the device list is the latest round-trip time for a direct link, including network and application processing. The host measures each member. Members see their link to the host. Older versions and unmeasured links show no value. Check both links for a relayed session.
- The first movement after entry or a click goes out immediately. Under load, only consecutive positions on the same route are combined. Clicks, releases, scrolling and keystrokes retain their order. The host retries on disconnect and when it learns a new address for a paired device. For recurring spikes, try Ethernet or move both computers closer to one access point. Wireless interference and retransmissions can still cause delays.
- **Accessibility is on but the Mac still reports missing permission**. After an update, macOS may still have an entry for a previous build. Quit MouseFerry with ⌘Q. In System Settings → Privacy & Security → [Accessibility](https://support.apple.com/guide/mac-help/mh43185/mac), select MouseFerry and click “−” to remove the old entry. Click “+”, add `/Applications/MouseFerry.app`, enable it, then reopen the app. Remove only the permission entry. Keep the app and its pairings.
- Discovery uses UDP `49837`. Sessions use TCP `49836`. Ordinary discovery returns a name, system and public identity only while pairing is open. Each short code comes from a TLS 1.3 session. On reconnect both ends check the saved public keys. IPs, names and broadcasts only help find computers. General discovery runs only while adding a computer. The host still looks for paired offline members individually.
- Identity and preferences live under `~/Library/Application Support/MouseFerry` on Mac and `%LOCALAPPDATA%\MouseFerry` on Windows. Keep `identity` private. Windows uses current-user DPAPI. Mac uses a user-private file. No cloud account or public relay is required.

## Build and test

Use Go 1.24+ and Node.js 20+. Tests use temporary directories, in-memory connections and loopback networking without moving the real pointer. They cover all four OS role combinations, eight-computer groups, keyboard consent, shortcuts, focus changes, display routing, motion scaling, disconnects, reconnects and localization. Physical feel, native permissions and Windows app compatibility still require hardware checks.

```sh
go mod download
go test -race ./...
go vet ./...
node --test layout.test.cjs
```

The optional stability tests simulate one-way delay, a silent outage and recovery, then run two- and eight-computer sessions over loopback. `MF_SOAK_DURATION` sets the time per group. Increase `-timeout` for longer runs.

```sh
MF_SOAK_DURATION=1m go test -tags soak -race -count=1 -run '^Test(SlowLinkAndSilentDisconnect|LongSession)$' -timeout 4m .
```

With a local Linux Docker engine, you can also run `bash tests/virtual-lan.sh`. Four containers on an internal bridge test same-name discovery, independent pairing in two groups and automatic reconnection after an IP change. The test uses temporary identities and simulated input, then cleans up its resources.

On a Mac with Xcode Command Line Tools, run the WebKit tests and build both installers. For Mac only, use `bash release.sh mac` without NSIS or go-winres. The `app` target creates just the universal app. The `windows` target creates just the Windows installer.

```sh
swift tests/webkit.swift
brew install makensis
go install github.com/tc-hib/go-winres@v0.3.3
bash release.sh all
(cd dist && shasum -a 256 -c SHA256SUMS.txt)
```

The optional [Windows installer tests](tests/installer.py) require Linux, Python 3.9+, Wine with 32-bit and 64-bit support, and a graphical session or Xvfb. Run them as a regular user in an isolated test environment. The script creates a temporary Wine prefix. Append the path to the v0.3.4 installer to test an upgrade from that release.

```sh
python3 tests/installer.py dist/MouseFerry-Windows-Setup.exe
```

On Windows, build the desktop app for the current architecture directly.

```powershell
go build -trimpath -ldflags="-H windowsgui" -o MouseFerry.exe .
```

Translations live in [locales](locales/). Update all three catalogs and retain `{seconds}`. Packaging generates the installer and permission messages from these catalogs. See the [MIT license](LICENSE) and [third-party notices](THIRD_PARTY_NOTICES.txt).
