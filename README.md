# MouseFerry

**简体中文** · [繁體中文](README.zh-Hant.md) · [English](README.en.md)

用 Mac 的鼠标操作旁边的 Windows 电脑。把指针推过相邻的屏幕边缘，就可以在 Windows 上点击、滚动和拖动。沿原来的接缝滑回来，继续使用 Mac。

![Mac 与 Windows 相邻，指针沿两块屏幕的接缝来回移动](layout.svg)

**0.2.0 预览版** · [发布页](https://github.com/remubuweiliang/MouseFerry/releases) · [MIT 许可](LICENSE)

## 安装

| 电脑 | 安装文件 | 使用方法 |
| --- | --- | --- |
| Mac，macOS 13 或更新版本，Apple 芯片或 Intel | `MouseFerry-macOS.dmg` | 打开磁盘映像，将 MouseFerry 拖到「应用程序」，从那里启动。 |
| Windows 10/11，x64 或 ARM64 | `MouseFerry-Windows-Setup.exe` | 在 Windows 上运行安装程序，安装到当前用户目录。程序自动选择架构。 |

从发布页获取安装包，或按[构建](#构建)一节从源码生成。两个安装包及 `SHA256SUMS.txt` 位于本地构建目录 `dist/`。已经有构建产物时，Windows 电脑只需接收 `MouseFerry-Windows-Setup.exe`。

- Windows 界面依赖 [Microsoft Edge WebView2 Evergreen Runtime](https://developer.microsoft.com/microsoft-edge/webview2/)。应用检测到缺失时会提示安装。
- Mac 使用本地签名，未经过 Apple 公证。Windows 安装包没有 Authenticode 发行签名。系统可能提示无法验证开发者。请先确认来源与文件校验值。如设备策略不允许运行，优先从源码构建，请保留系统保护设置。
- 两端运行在当前登录用户的桌面上。Windows 安装程序不会添加防火墙例外、系统服务或开机启动项。

## 切换语言

点击窗口右上角的地球图标，选择「跟随系统」、简体中文、繁體中文或 English。界面和菜单会切换到所选语言。每台电脑单独保存选择，切换时不用断开连接或重新配对。

- 默认跟随系统。应用启动时按系统语言的优先顺序匹配。台湾、香港和澳门的中文地区设置默认使用繁体，明确指定简体或繁体时以指定字形为准。没有匹配项时使用英文。更改系统语言后请重新启动应用。
- Windows 安装程序单独选择语言，卸载时沿用安装语言。Mac 的系统权限提示使用系统为应用选择的语言。
- 从 0.1.0 升级时，先在两端退出旧版，再安装新版。保留原来的身份和设置文件即可继续使用已配对的设备和屏幕布局。

## 首次配对

1. **连接同一局域网。** 两台电脑可同时使用 Wi-Fi，也可以一台接网线。需要处在同一个可以互相访问的 IPv4 子网。请使用你信任的网络。
2. **在 Windows 点击「开启配对」。** 电脑会在两分钟内接受配对请求。如果 Windows 询问防火墙权限，仅允许可信的专用网络。
3. **在 Mac 选择 Windows 电脑。** 核对电脑名称和 IP。列表里没有设备时，输入 Windows 应用显示的 IPv4 地址。Mac 如果提示「本地网络」，请允许访问。
4. **在 Mac 输入 Windows 显示的八位码。** 两边显示的数字一致、电脑名称及地址正确后，才在 Windows 点击「数字一致，允许控制」。单次请求有效 90 秒，连续三次输错会结束请求。如果收到陌生请求，关闭弹窗即可拒绝。
5. **在 Mac 授权。** 点击「去授权」，在「系统设置 → 隐私与安全性 → 辅助功能」允许 MouseFerry。授权后仍未生效时，从菜单栏退出并重新打开应用。

成功后两端会保存对方的设备身份。以后在同一局域网打开两端程序即可重连。更换电脑时，在两边分别点击「解除配对」，再进行新配对。

## 调整屏幕

在 Mac 窗口拖动橙色的 Windows 屏幕，或点选左、右、上、下。蓝线标出可以穿越的公共边。

| 你的桌面 | 建议设置 |
| --- | --- |
| Windows 在右，两块屏幕一样高且对齐 | 选择「右」，相对高度 100%，上下偏移 0% |
| Windows 在左，高度约为 Mac 的 80%，两者底部对齐 | 选择「左」，相对高度 80%，上下偏移 +10% |
| Windows 在 Mac 上方，水平居中 | 选择「上」，左右偏移 0%，按实际宽度调相对宽度 |

大小比较的是桌面上两块屏幕沿接缝方向的实际边长，默认按相同边长对齐。偏移表示两块屏幕中心的距离，单位是 Mac 相应边长的百分之一。向右或向下为正。程序会根据各自系统报告的桌面尺寸换算指针位置，保留至少一段可返回的边缘。

- 第一次碰到边缘不会立即切换，继续往外推一小段即可跨屏。按住鼠标键时留在当前电脑，松开后再越界。
- 支持移动、左键、右键、中键、两枚常见侧键、双击、滚轮及 Windows 窗口内的拖动。可单独调整 Windows 端移动速度和滚动方向。
- **紧急暂停**用 Mac 的 `Ctrl + Option + M` 或 Windows 的 `Ctrl + Alt + M`。如果快捷键注册失败，Mac 会提示按住 `Ctrl + Option` 并移动鼠标，Windows 可在托盘暂停。暂停后需手动点击「继续共享」。
- 关闭窗口后共享仍可运行。从 Mac 菜单栏或 Windows 托盘重新打开、暂停或退出。Windows 端退出前会尝试释放按住的鼠标键。正常滑回 Mac 时，Windows 指针停到屏幕右边缘。

## 范围与排查

这一版以 **Mac 为鼠标来源，Windows 为接收端**，每台电脑使用系统主显示器。支持同一局域网里的多组独立配对，一台电脑同时只信任一台对端。Windows 上的物理鼠标不会反向操控 Mac。不传输键盘、屏幕画面、剪贴板或文件，跨屏拖文件和游戏原始输入不在当前支持范围。

| 现象 | 检查方法 |
| --- | --- |
| 列表里找不到 Windows | 确认已点「开启配对」，核对两台电脑的网络和本地网络权限。关闭访客网络隔离需要网络管理员处理。单纯广播受限时可手动输入 IP。 |
| 已配对但总在重连 | 确认两端都在运行、已解锁且未暂停。IP 改变时可在 Mac 输入新 IP 试连，仍会验证原设备公钥。 |
| 已连接但鼠标过不去 | 确认 Mac 的辅助功能授权、当前使用的主显示器和蓝线方向。松开所有鼠标键，沿重叠边缘继续往外推。 |
| 只能点部分 Windows 窗口 | Windows 的 [SendInput 权限限制](https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-sendinput) 可能阻止普通应用控制更高权限窗口、UAC 安全桌面或登录画面。请用 Windows 本机输入完成这些操作。 |
| 休眠、锁屏或 Wi-Fi 中断 | 程序会停止当前共享。两端发心跳，约 2.2 秒收不到对端消息时中止会话。恢复后会尝试重连，手动暂停仍保留。 |
| 配对保存失败，或一端重装后无法连接 | 检查当前用户的数据目录能否写入。若仅一端还记得对方，请先对该端解除配对。 |

## 连接和数据

- Windows 使用 UDP `49837` 回应设备发现，使用 TCP `49836` 建立连接。发现限于直连的私有或链路本地 IPv4 子网，不需要公网端口映射、云端账号或中继。Mac 的设置界面和 Windows 的设置界面均内嵌本地资源。
- 配对与控制使用不同的 TLS 1.3 应用协议。新配对时，设备分别从本次加密会话的 [TLS exporter](https://www.rfc-editor.org/rfc/rfc8446#section-7.5) 生成短码，Mac 在本地校验输入，Windows 还需人工确认。配对码不在发现包或会话消息中传递。请始终核对两边显示的数字。
- 后续连接要求两端各自持有已配对的 Ed25519 私钥，通过 TLS 客户端和服务端证书双向核对固定公钥。名称和 IP 仅用于展示与寻址。未配对的发现响应会向同网请求者显示设备名称和公开身份标识。
- Mac 在 `~/Library/Application Support/MouseFerry/` 保存本机身份和设置，身份文件权限为 `0600`。Windows 使用 `%LOCALAPPDATA%\MouseFerry\`，身份文件由当前用户的 DPAPI 保护。请勿分享 `identity` 或 `settings.json`。
- 从 Windows「已安装的应用」卸载时，可选择是否删除本机身份和配对设置。Mac 请先解除配对，从菜单栏退出后移除应用。

## 构建

源码使用 Go 1.24+。建议使用仍在维护的 Go 版本。运行测试时仅使用临时文件和回环连接，不移动真实指针。JavaScript 布局单测需要 Node.js 20+。

```sh
go mod download
go test -race ./...
go vet ./...
node --test layout.test.cjs
```

在 Mac 上安装 Xcode Command Line Tools。只打包本机可打开的通用应用时运行 `bash release.sh app`，生成 DMG 使用 `bash release.sh mac`。同时打包两端时，还需要支持 ARM64 检测的 NSIS 和 Go Windows 资源工具。

```sh
brew install makensis
go install github.com/tc-hib/go-winres@v0.3.3
bash release.sh all
cd dist
shasum -a 256 -c SHA256SUMS.txt
```

也可以在 Windows 上直接构建当前架构的接收程序。

```powershell
go build -trimpath -ldflags="-H windowsgui" -o MouseFerry.exe .
```

翻译保存在 [locales](locales/) 的三个 JSON 文件中。修改文案时同步更新三份词典，保留 `{seconds}` 占位符。打包脚本会从词典生成 Windows 安装文案和 Mac 的本地网络权限说明。

自动测试覆盖语言匹配、设置保存、配对中切换语言、坐标映射、接缝边界、点击与拖动、配对授权、错误身份、会话断开、重连和锁屏状态。它们无法替代两台实机的辅助功能授权、真实鼠标手感或不同 Windows 程序的输入兼容性验证。

项目使用 [MIT 许可](LICENSE)。第三方声明见 [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt)。
