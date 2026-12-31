//go:build darwin && cgo

package main

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework ApplicationServices -framework Carbon -framework WebKit
#include <stdlib.h>
#include "mac_darwin.h"
*/
import "C"

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"
	"unsafe"
)

var mac *station

func init() { runtime.LockOSThread() }

func main() {
	preferences := C.mf_languages()
	lang := selectLanguage(strings.Split(C.GoString(preferences), ",")...)
	C.free(unsafe.Pointer(preferences))
	dir, err := os.UserConfigDir()
	var w, h C.int
	C.mf_screen(&w, &h)
	if err == nil {
		mac, err = desktop(dir, false, size{int(w), int(h)})
	}
	if err != nil {
		text := C.CString(tr(lang, "macStartError"))
		defer C.free(unsafe.Pointer(text))
		C.mf_error(text)
		return
	}
	mac.systemLocale = lang
	mac.displaysChanged(macDisplays(), false)
	var translator macSource
	interval := time.Duration(float64(C.mf_double_click()) * float64(time.Second))
	mac.inject = func(seq []mouseInput) error {
		origin, extent := mac.dst.origin, mac.dst.screen
		mods := -1
		if mac.keyMasks[mac.self] != 0 {
			mods = int(mac.keyDst.mods)
		}
		for _, raw := range seq {
			e := translator.translate(raw, origin, extent, time.Now(), interval)
			if C.mf_post(C.int(e.kind), C.int(e.button), C.int(e.x), C.int(e.y), C.int(e.clicks), C.int(e.vertical), C.int(e.horizontal), C.int(mods)) == 0 {
				return errors.New("macOS 鼠标事件创建失败")
			}
		}
		return nil
	}
	mac.keyDst.send = func(k keyStroke) error {
		if C.mf_post_key(C.int(macCode(k.Key)), flag(k.Down), C.int(k.Mods), flag(k.Repeat)) == 0 {
			return errors.New("macOS 拒绝了键盘输入")
		}
		return nil
	}
	mac.capture.cursor = func(hide bool, p point) {
		C.mf_cursor(flag(hide), C.int(p.x), C.int(p.y))
	}
	shutdown := mac.start()
	defer shutdown()
	page := C.CString(panelHTML())
	defer C.free(unsafe.Pointer(page))
	C.mf_run(page)
}

func flag(b bool) C.int {
	if b {
		return 1
	}
	return 0
}

//export mfMouse
func mfMouse(x, y, dx, dy, button, down, drag, precise, lx, ly, px, py C.int) C.int {
	return flag(mac.capture.event(input{
		x: int(x), y: int(y), dx: int(dx), dy: int(dy), button: int(button), down: down != 0, held: drag != 0,
		wheelX: -wheelDelta(precise != 0, int(lx), int(px)), wheelY: wheelDelta(precise != 0, int(ly), int(py)),
	}))
}

//export mfKeyboardLabel
func mfKeyboardLabel(enabled, slot *C.int) *C.char {
	on, n, label := mac.keyboardMenu()
	*enabled, *slot = flag(on), C.int(n)
	return C.CString(label)
}

//export mfNeedsKeyboard
func mfNeedsKeyboard() C.int { return flag(mac.keyboardWanted()) }

//export mfKeyboardReady
func mfKeyboardReady(ready C.int) { mac.keyboardReady(ready != 0) }

//export mfKey
func mfKey(code, down C.int) C.int {
	if code < 0 || code > 255 {
		return 0
	}
	return flag(mac.capture.key(fromMac(uint8(code)), down != 0))
}

//export mfText
func mfText(key *C.char) *C.char { return C.CString(mac.localize(C.GoString(key))) }

//export mfRequest
func mfRequest(raw *C.char) *C.char { return C.CString(mac.dispatch(C.GoString(raw))) }

func macDisplays() []monitor {
	var info [maxDisplays]C.MFDisplay
	n := int(C.mf_displays(&info[0], C.int(len(info))))
	ms := make([]monitor, 0, n)
	for _, v := range info[:n] {
		key := fmt.Sprintf("%d/%d/%d/%d", v.vendor, v.model, v.serial, v.unit)
		m := monitor{Key: fmt.Sprintf("%.10x", sha256.Sum256([]byte(key))), Left: int(v.x), Top: int(v.y), Width: int(v.w), Height: int(v.h)}
		m.measure(int(v.mmw), int(v.mmh))
		ms = append(ms, m)
	}
	return ms
}

//export mfEnvironment
func mfEnvironment(available C.int) {
	mac.displaysChanged(macDisplays(), available != 0)
	// 桌面切换时系统可能暂时拒绝指针操作。与跨屏共用同一把锁，只重试未成功的操作。
	c := &mac.capture
	c.mu.Lock()
	C.mf_sync_cursor(flag(c.p != nil && c.p.remote))
	c.mu.Unlock()
}

//export mfNeedsTap
func mfNeedsTap() C.int {
	mac.mu.Lock()
	defer mac.mu.Unlock()
	return flag(len(mac.Trusted) > 0 && !mac.Paused && mac.suspended == 0 && !mac.closed)
}

//export mfSuspend
func mfSuspend(reason, sleep C.int) { mac.suspend(int(reason), sleep != 0) }

//export mfHotkey
func mfHotkey(ok C.int) { mac.hotkey.Store(ok != 0) }

//export mfFallback
func mfFallback() C.int {
	if !mac.capture.remote() {
		return 0
	}
	mac.capture.disarm()
	go mac.pause(true)
	return 1
}

//export mfPause
func mfPause() { mac.pause(true) }

//export mfQuit
func mfQuit() { mac.close() }

//export mfMenuState
func mfMenuState() C.int {
	v := mac.view()
	switch {
	case v.Paused:
		return 1
	case v.Receiving:
		return 4
	case v.Remote:
		return 2
	case v.Online && v.Ready:
		return 3
	default:
		return 0
	}
}
