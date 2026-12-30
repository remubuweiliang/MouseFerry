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
	"os"
	"runtime"
	"strings"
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

//export mfText
func mfText(key *C.char) *C.char { return C.CString(mac.localize(C.GoString(key))) }

//export mfRequest
func mfRequest(raw *C.char) *C.char { return C.CString(mac.dispatch(C.GoString(raw))) }

//export mfEnvironment
func mfEnvironment(w, h, available C.int) { mac.environment(size{int(w), int(h)}, available != 0) }

//export mfNeedsTap
func mfNeedsTap() C.int {
	mac.mu.Lock()
	defer mac.mu.Unlock()
	return flag(mac.Peer != nil && !mac.Paused && mac.suspended == 0 && !mac.closed)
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
	case v.Remote:
		return 2
	case v.Online && v.Ready:
		return 3
	default:
		return 0
	}
}
