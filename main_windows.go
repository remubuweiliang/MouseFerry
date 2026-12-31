//go:build windows && (amd64 || arm64)

package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

var (
	user32        = windows.NewLazySystemDLL("user32.dll")
	shell32       = windows.NewLazySystemDLL("shell32.dll")
	wtsapi        = windows.NewLazySystemDLL("wtsapi32.dll")
	sendInput     = user32.NewProc("SendInput")
	defaultWindow = user32.NewProc("DefWindowProcW")
	notifyIcon    = shell32.NewProc("Shell_NotifyIconW")
)

const (
	appClass  = "MouseFerryDesktop"
	trayEvent = 0x8001
	showEvent = 0x8002
	exitEvent = 0x8003
)

type windowClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Name                         *uint16
	SmallIcon                          uintptr
}

type winMessage struct {
	Window  uintptr
	Message uint32
	W, L    uintptr
	Time    uint32
	X, Y    int32
	Private uint32
}

type trayData struct {
	Size                uint32
	Window              uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, StateMask    uint32
	Info                [256]uint16
	Version             uint32
	InfoTitle           [64]uint16
	InfoFlags           uint32
	GUID                windows.GUID
	BalloonIcon         uintptr
}

type winPanel struct {
	app           *station
	mouse         *winMouse
	hwnd, taskbar uintptr
	web           *edge.Chromium
	tray          trayData
	inTray        bool
	tip           string
}

func wide(s string) *uint16 { v, _ := windows.UTF16PtrFromString(s); return v }
func dialog(s string) {
	user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(wide(s))), uintptr(unsafe.Pointer(wide("MouseFerry"))), 0x10)
}
func screenSize() size {
	metric := user32.NewProc("GetSystemMetrics")
	x, _, _ := metric.Call(0)
	y, _, _ := metric.Call(1)
	return size{int(x), int(y)}
}
func inject(seq []mouseInput) error {
	if len(seq) == 0 {
		return nil
	}
	n, _, _ := sendInput.Call(uintptr(len(seq)), uintptr(unsafe.Pointer(&seq[0])), unsafe.Sizeof(seq[0]))
	runtime.KeepAlive(seq)
	if n != uintptr(len(seq)) {
		return errors.New("Windows 拒绝了鼠标输入")
	}
	return nil
}

func main() {
	runtime.LockOSThread()
	preferences, _ := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	lang := selectLanguage(preferences...)
	mutex, err := windows.CreateMutex(nil, false, wide("Local\\MouseFerryDesktop"))
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		hwnd, _, _ := user32.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(wide(appClass))), 0)
		if hwnd != 0 {
			user32.NewProc("PostMessageW").Call(hwnd, showEvent, 0, 0)
		}
		return
	}
	if err != nil {
		dialog(tr(lang, "winInstanceError"))
		return
	}
	defer windows.CloseHandle(mutex)
	if dpi := user32.NewProc("SetProcessDpiAwarenessContext"); dpi.Find() == nil {
		dpi.Call(^uintptr(3))
	}
	base := os.Getenv("LOCALAPPDATA")
	if !filepath.IsAbs(base) {
		dialog(tr(lang, "winDataError"))
		return
	}
	app, err := desktop(base, true, screenSize())
	if err != nil {
		dialog(tr(lang, "winStartError"))
		return
	}
	app.systemLocale = lang
	if version, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString(""); err != nil || version == "" {
		dialog(app.localize("webViewMissing"))
		return
	}
	app.inject = inject
	app.keyDst.send = injectKey
	panel := &winPanel{app: app}
	if err = panel.open(); err != nil {
		dialog(err.Error())
		return
	}
	stopMouse := panel.startMouse()
	defer stopMouse()
	shutdown := app.start()
	defer shutdown()
	panel.run()
}

func (p *winPanel) open() error {
	instance, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	icon, _, _ := user32.NewProc("LoadIconW").Call(instance, 1)
	if icon == 0 {
		icon, _, _ = user32.NewProc("LoadIconW").Call(0, 32512)
	}
	cursor, _, _ := user32.NewProc("LoadCursorW").Call(0, 32512)
	cls := windowClass{Instance: instance, Proc: windows.NewCallback(p.windowProc), Icon: icon, SmallIcon: icon, Cursor: cursor, Name: wide(appClass), Background: 6}
	cls.Size = uint32(unsafe.Sizeof(cls))
	atom, _, _ := user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&cls)))
	if atom == 0 {
		return errors.New(p.app.localize("winRegisterError"))
	}
	d := screenSize()
	dpi := uintptr(96)
	if get := user32.NewProc("GetDpiForSystem"); get.Find() == nil {
		dpi, _, _ = get.Call()
	}
	w, h := min(1016*int(dpi)/96, d.Width-36), min(735*int(dpi)/96, d.Height-80)
	hwnd, _, _ := user32.NewProc("CreateWindowExW").Call(0, atom, uintptr(unsafe.Pointer(wide("MouseFerry"))), 0x00cf0000,
		uintptr((d.Width-w)/2), uintptr((d.Height-h)/2), uintptr(w), uintptr(h), 0, 0, instance, 0)
	if hwnd == 0 {
		return errors.New(p.app.localize("winWindowError"))
	}
	p.hwnd = hwnd
	p.taskbar, _, _ = user32.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(wide("TaskbarCreated"))))
	p.tray = trayData{Window: hwnd, ID: 1, Flags: 7, Callback: trayEvent, Icon: icon}
	p.tray.Size = uint32(unsafe.Sizeof(p.tray))
	p.updateTrayTip()
	p.addTray()
	wtsapi.NewProc("WTSRegisterSessionNotification").Call(hwnd, 0)
	hotkey, _, _ := user32.NewProc("RegisterHotKey").Call(hwnd, 1, 0x4003, 'M')
	p.app.hotkey.Store(hotkey != 0)
	web := edge.NewChromium()
	web.DataPath = filepath.Join(p.app.dir, "WebView2")
	web.SetGlobalPermission(edge.CoreWebView2PermissionStateDeny)
	web.SetErrorCallback(func(err error) {
		p.app.close()
		dialog(p.app.localize("winWebViewError"))
		user32.NewProc("PostQuitMessage").Call(1)
	})
	web.MessageCallback = func(raw string, _ *edge.ICoreWebView2, args *edge.ICoreWebView2WebMessageReceivedEventArgs) {
		src, err := args.GetSource()
		if err != nil || src != "about:blank" {
			return
		}
		if raw == "quit" {
			user32.NewProc("PostMessageW").Call(hwnd, exitEvent, 0, 0)
			return
		}
		web.Eval("window.receive(" + p.app.dispatch(raw) + ")")
		p.updateTrayTip()
	}
	if !web.Embed(hwnd) || web.GetController() == nil {
		return errors.New(p.app.localize("winWebViewError"))
	}
	p.web = web
	web.AllowExternalDrag(false)
	if s, err := web.GetSettings(); err == nil {
		s.PutAreDevToolsEnabled(false)
		s.PutAreDefaultContextMenusEnabled(false)
		s.PutIsStatusBarEnabled(false)
		s.PutIsZoomControlEnabled(false)
		s.PutAreBrowserAcceleratorKeysEnabled(false)
		s.Release()
	}
	if c := web.GetController().GetICoreWebView2Controller3(); c != nil {
		c.PutShouldDetectMonitorScaleChanges(true)
	}
	web.NavigateToString(panelHTML())
	web.Resize()
	p.show()
	return nil
}
func (p *winPanel) updateTrayTip() {
	tip := p.app.localize("trayTip")
	if _, _, destination := p.app.keyboardMenu(); destination != "" {
		tip = "MouseFerry · " + destination
	}
	if p.tip == tip {
		return
	}
	p.tip = tip
	copy(p.tray.Tip[:], windows.StringToUTF16(tip))
	p.tray.Tip[len(p.tray.Tip)-1] = 0
	if p.inTray {
		notifyIcon.Call(1, uintptr(unsafe.Pointer(&p.tray)))
	}
}
func (p *winPanel) addTray() {
	ok, _, _ := notifyIcon.Call(0, uintptr(unsafe.Pointer(&p.tray)))
	p.inTray = ok != 0
}
func (p *winPanel) show() {
	user32.NewProc("ShowWindow").Call(p.hwnd, 9)
	user32.NewProc("SetForegroundWindow").Call(p.hwnd)
	if p.web != nil {
		p.web.Show()
		p.web.Focus()
	}
}
func (p *winPanel) trayMenu() {
	menu, _, _ := user32.NewProc("CreatePopupMenu").Call()
	if menu == 0 {
		return
	}
	defer user32.NewProc("DestroyMenu").Call(menu)
	v := p.app.view()
	label := "pause"
	if v.Paused {
		label = "resume"
	}
	actions := []string{"showApp", label}
	if v.Keyboard.Enabled {
		actions = append(actions, "keyboardStop")
	}
	actions = append(actions, "quit")
	for i, key := range actions {
		s := tr(v.Locale, key)
		user32.NewProc("AppendMenuW").Call(menu, 0, uintptr(i+1), uintptr(unsafe.Pointer(wide(s))))
	}
	var pt struct{ x, y int32 }
	user32.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&pt)))
	user32.NewProc("SetForegroundWindow").Call(p.hwnd)
	item, _, _ := user32.NewProc("TrackPopupMenu").Call(menu, 0x102, uintptr(pt.x), uintptr(pt.y), 0, p.hwnd, 0)
	if item == 0 || item > uintptr(len(actions)) {
		return
	}
	switch actions[item-1] {
	case "showApp":
		p.show()
	case "pause", "resume":
		p.app.pause(!v.Paused)
	case "keyboardStop":
		p.app.setKeyboard(nil)
		p.refreshMouse()
		p.updateTrayTip()
	case "quit":
		user32.NewProc("DestroyWindow").Call(p.hwnd)
	}
}

func (p *winPanel) windowProc(hwnd, msg, w, l uintptr) uintptr {
	switch msg {
	case 0x0005: // WM_SIZE
		if p.web != nil && w != 1 {
			p.web.Resize()
		}
	case 0x0003, 0x02e0:
		if p.web != nil {
			p.web.NotifyParentWindowPositionChanged()
		}
	case 0x007e, 0x0113: // WM_DISPLAYCHANGE / WM_TIMER
		if msg == 0x007e || w == 2 {
			p.refreshMouse()
			p.updateTrayTip()
		}
	case 0x02b1: // WM_WTSSESSION_CHANGE
		switch w {
		case 7:
			p.app.suspend(1, true)
		case 8:
			p.app.suspend(1, false)
		case 2, 4:
			p.app.suspend(4, true)
		case 1, 3:
			p.app.suspend(4, false)
		}
	case 0x0218: // WM_POWERBROADCAST
		if w == 4 {
			p.app.suspend(2, true)
		} else if w == 7 || w == 18 {
			p.app.suspend(2, false)
		}
		return 1
	case 0x0312: // WM_HOTKEY
		p.app.pause(true)
		return 0
	case trayEvent:
		if l == 0x0202 {
			p.show()
		} else if l == 0x0205 {
			p.trayMenu()
		}
		return 0
	case showEvent:
		p.show()
		return 0
	case 0x0010: // 关闭窗口后仍可从托盘打开
		if p.inTray {
			if p.web != nil {
				p.web.Hide()
			}
			user32.NewProc("ShowWindow").Call(hwnd, 0)
			return 0
		}
	case exitEvent:
		user32.NewProc("DestroyWindow").Call(hwnd)
		return 0
	case 0x0002: // WM_DESTROY
		p.app.close()
		if p.web != nil {
			p.web.ShuttingDown()
		}
		notifyIcon.Call(2, uintptr(unsafe.Pointer(&p.tray)))
		wtsapi.NewProc("WTSUnRegisterSessionNotification").Call(hwnd)
		user32.NewProc("UnregisterHotKey").Call(hwnd, 1)
		user32.NewProc("PostQuitMessage").Call(0)
		return 0
	default:
		if p.taskbar != 0 && msg == p.taskbar {
			p.addTray()
			return 0
		}
	}
	v, _, _ := defaultWindow.Call(hwnd, msg, w, l)
	return v
}
func (p *winPanel) run() {
	var message winMessage

	get := user32.NewProc("GetMessageW")
	translate := user32.NewProc("TranslateMessage")
	dispatch := user32.NewProc("DispatchMessageW")
	for {
		r, _, _ := get.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		translate.Call(uintptr(unsafe.Pointer(&message)))
		dispatch.Call(uintptr(unsafe.Pointer(&message)))
	}
	runtime.KeepAlive(&message)
	runtime.KeepAlive(p)
}
