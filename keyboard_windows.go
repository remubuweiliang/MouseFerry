//go:build windows && (amd64 || arm64)

package main

import (
	"errors"
	"runtime"
	"unsafe"
)

// Win64 的 INPUT 联合体按 MOUSEINPUT 最大成员对齐，KEYBDINPUT 从第 8 字节开始。
type winKeyInput struct {
	Kind        uint32
	_           uint32
	VK, Scan    uint16
	Flags, Time uint32
	_           uint32
	Extra       uintptr
	_           uint64
}

func winKey(k keyStroke) winKeyInput {
	scan := winCode(k.Key)
	in := winKeyInput{Kind: 1, Scan: uint16(scan & 0x7f), Flags: 8}
	if scan&0x80 != 0 {
		in.Flags |= 1
	}
	if !k.Down {
		in.Flags |= 2
	}
	return in
}
func injectKey(k keyStroke) error {
	in := winKey(k)
	n, _, _ := sendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	runtime.KeepAlive(&in)
	if n != 1 {
		return errors.New("Windows 拒绝了键盘输入")
	}
	return nil
}

type winKeyEvent struct {
	VK, Scan, Flags, Time uint32
	Extra                 uintptr
}

func (e winKeyEvent) key() uint8 {
	// 忽略注入事件和无物理扫描码的输入，避免两端循环回送。
	if e.Flags&0x12 != 0 || e.Scan == 0 || e.Scan > 0x7f {
		return 0
	}
	scan := uint8(e.Scan)
	if e.Flags&1 != 0 {
		scan |= 0x80
	}
	return fromWin(scan)
}
func (m *winMouse) onKey(code, msg uintptr, e *winKeyEvent) uintptr {
	if int32(code) >= 0 && e != nil {
		switch msg {
		case 0x100, 0x101, 0x104, 0x105:
			if k := e.key(); k != 0 && m.app.capture.key(k, msg == 0x100 || msg == 0x104) {
				return 1
			}
		}
	}
	v, _, _ := callNextHook.Call(0, code, msg, uintptr(unsafe.Pointer(e)))
	return v
}
