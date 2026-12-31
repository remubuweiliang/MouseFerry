//go:build windows && (amd64 || arm64)

package main

import (
	"crypto/sha256"
	"fmt"
	"golang.org/x/sys/windows"
	"math"
	"runtime"
	"sync/atomic"
	"unsafe"
)

var (
	getMonitorInfo = user32.NewProc("GetMonitorInfoW")
	getMonitorDPI  = windows.NewLazySystemDLL("shcore.dll").NewProc("GetDpiForMonitor")
	enumDisplays   = user32.NewProc("EnumDisplayMonitors")
	enumCallback   = windows.NewCallback(collectMonitor)
	getCursorPos   = user32.NewProc("GetCursorPos")
	setCursorPos   = user32.NewProc("SetCursorPos")
	callNextHook   = user32.NewProc("CallNextHookEx")
	postThread     = user32.NewProc("PostThreadMessageW")
)

type winRect struct{ left, top, right, bottom int32 }
type monitorInfo struct {
	size       uint32
	area, work winRect
	flags      uint32
	name       [32]uint16
}

func collectMonitor(h, dc, rect uintptr, list *[]monitor) uintptr {
	var info monitorInfo
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := getMonitorInfo.Call(h, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return 1
	}
	r := info.area
	key := windows.UTF16ToString(info.name[:])
	m := monitor{Key: fmt.Sprintf("%.10x", sha256.Sum256([]byte(key))), Left: int(r.left), Top: int(r.top), Width: int(r.right - r.left), Height: int(r.bottom - r.top)}
	if getMonitorDPI.Find() == nil {
		var x, y uint32
		if hr, _, _ := getMonitorDPI.Call(h, 2, uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y))); hr == 0 && x >= 30 && x <= 1000 && y >= 30 && y <= 1000 {
			m.measure(int(math.Round(25.4*float64(m.Width)/float64(x))), int(math.Round(25.4*float64(m.Height)/float64(y))))
		}
	}
	// 过滤镜像驱动报告的重复矩形。
	for _, other := range *list {
		if other.Left == m.Left && other.Top == m.Top {
			return 1
		}
	}
	if m.valid() {
		*list = append(*list, m)
	}
	if len(*list) >= maxDisplays {
		return 0
	}
	return 1
}
func winDisplays() []monitor {
	var list []monitor
	enumDisplays.Call(0, 0, enumCallback, uintptr(unsafe.Pointer(&list)))
	runtime.KeepAlive(&list)
	if len(list) == 0 {
		return single(screenSize())
	}
	return list
}

type mouseHookEvent struct {
	x, y               int32
	data, flags, stamp uint32
	extra              uintptr
}

const (
	mouseArm    = 0x8010
	mousePark   = 0x8011
	mouseReturn = 0x8012
)

type winMouse struct {
	app       *station
	thread    uintptr
	hook      uintptr
	keyHook   uintptr
	keyActive atomic.Bool
	window    uintptr
	source    winSource
	failed    atomic.Bool
	warping   bool
}

func (m *winMouse) post(msg uint32, x, y int) {
	postThread.Call(m.thread, uintptr(msg), uintptr(x), uintptr(y))
}
func winCursorPos() (point, bool) {
	var pos struct{ x, y int32 }
	ok, _, _ := getCursorPos.Call(uintptr(unsafe.Pointer(&pos)))
	return point{int(pos.x), int(pos.y)}, ok != 0
}

func (m *winMouse) callback(code, msg uintptr, ev *mouseHookEvent) uintptr {
	if int32(code) >= 0 && ev != nil && !m.warping {
		if pos, ok := winCursorPos(); ok {
			if m.source.handle(&m.app.capture, uint32(msg), point{int(ev.x), int(ev.y)}, pos, ev.data, ev.flags) {
				return 1
			}
		}
	}
	v, _, _ := callNextHook.Call(0, code, msg, uintptr(unsafe.Pointer(ev)))
	return v
}

// 独立消息线程保持系统回调短小，避免 WebView 渲染、网络 I/O 或磁盘写入拖慢鼠标。
func (m *winMouse) run(ready, stopped chan struct{}) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(stopped)
	getMessage := user32.NewProc("GetMessageW")
	var event winMessage
	user32.NewProc("PeekMessageW").Call(uintptr(unsafe.Pointer(&event)), 0, 0, 0, 0)
	m.thread = uintptr(windows.GetCurrentThreadId())
	callback := windows.NewCallback(m.callback)
	keyCallback := windows.NewCallback(m.onKey)
	module, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	stopKeyboard := func() {
		if m.keyHook != 0 {
			user32.NewProc("UnhookWindowsHookEx").Call(m.keyHook)
			m.keyHook = 0
		}
	}
	unhook := func() {
		stopKeyboard()
		if m.hook != 0 {
			user32.NewProc("UnhookWindowsHookEx").Call(m.hook)
			m.hook = 0
		}
		m.source = winSource{}
	}
	defer unhook()
	close(ready)
	for {
		r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&event)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		switch event.Message {
		case mouseArm:
			if event.W == 0 {
				unhook()
				m.failed.Store(false)
			} else if m.hook == 0 {
				m.hook, _, _ = user32.NewProc("SetWindowsHookExW").Call(14, callback, module, 0)
				m.failed.Store(m.hook == 0)
				if m.hook != 0 {
					m.source.position, m.source.tracked = winCursorPos()
				}
			}
			if event.L == 0 || m.hook == 0 {
				stopKeyboard()
			} else if m.keyHook == 0 {
				m.keyHook, _, _ = user32.NewProc("SetWindowsHookExW").Call(13, keyCallback, module, 0)
			}
			// 钩子线程不能等待设备锁，SendInput 会同步等待该线程处理回调。
			if old := m.keyActive.Swap(m.keyHook != 0); old != (m.keyHook != 0) {
				user32.NewProc("PostMessageW").Call(m.window, 0x0113, 2, 0)
			}
		case mousePark, mouseReturn:
			m.reposition(point{int(event.W), int(event.L)}, event.Message == mousePark)
		}
	}
}

func (m *winMouse) reposition(to point, park bool) {
	var origin monitor
	var side int
	if park {
		// 归位是异步的，控制已结束时不再把本机指针拉回中心。
		c := &m.app.capture
		c.mu.Lock()
		if p := c.p; p != nil && p.remote {
			origin, side = p.desk.Tiles[p.origin].Monitor, p.edge
		}
		c.mu.Unlock()
		if origin.Width == 0 {
			return
		}
	}
	m.warping = true
	defer func() { m.warping = false }()
	from, known := winCursorPos()
	if !known {
		from = to
	}
	if ok, _, _ := setCursorPos.Call(uintptr(to.x), uintptr(to.y)); ok == 0 {
		m.source = winSource{buttons: m.source.buttons}
		return
	}
	m.source.reposition(from, to, origin, side)
	if park {
		user32.NewProc("SetCursor").Call(0)
	}
}

func (p *winPanel) startMouse() func() {
	m := &winMouse{app: p.app, window: p.hwnd}
	ready, stopped := make(chan struct{}), make(chan struct{})
	go m.run(ready, stopped)
	<-ready
	p.mouse = m
	p.app.capture.cursor = func(hide bool, pt point) {
		msg := uint32(mouseReturn)
		if hide {
			msg = mousePark
		}
		m.post(msg, pt.x, pt.y)
	}
	p.refreshMouse()
	user32.NewProc("SetTimer").Call(p.hwnd, 2, 1000, 0)
	return func() {
		user32.NewProc("KillTimer").Call(p.hwnd, 2)
		m.post(0x0012, 0, 0)
		<-stopped
	}
}
func (p *winPanel) refreshMouse() {
	if p.mouse == nil {
		return
	}
	a := p.app
	a.mu.Lock()
	enabled := len(a.Trusted) > 0 && a.available()
	a.mu.Unlock()
	keyboard := 0
	if enabled && a.keyboardWanted() {
		keyboard = 1
	}
	if enabled {
		p.mouse.post(mouseArm, 1, keyboard)
	} else {
		p.mouse.post(mouseArm, 0, 0)
	}
	a.displaysChanged(winDisplays(), !p.mouse.failed.Load())
	a.keyboardReady(keyboard != 0 && p.mouse.keyActive.Load())
}
