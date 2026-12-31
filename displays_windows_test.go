//go:build windows && (amd64 || arm64)

package main

import (
	"testing"
	"unsafe"
)

func TestWindowsDisplayInventory(t *testing.T) {
	if unsafe.Sizeof(monitorInfo{}) != 104 || unsafe.Sizeof(mouseHookEvent{}) != 32 {
		t.Fatal("unexpected Windows ABI")
	}
	displays := winDisplays()
	if !validMonitors(displays) {
		t.Fatal("invalid display metrics")
	}
	sortMonitors(displays)
	if !displays[0].contains(0, 0) {
		t.Fatal("primary desktop does not contain the origin")
	}
}

func TestWindowsKeyboardABIAndExtendedKeys(t *testing.T) {
	if unsafe.Sizeof(winKeyInput{}) != 40 || unsafe.Offsetof(winKeyInput{}.Extra) != 24 || unsafe.Sizeof(winKeyEvent{}) != 24 {
		t.Fatal("unexpected Win64 keyboard ABI")
	}
	right := winKey(keyStroke{Key: keyRCtrl, Down: false})
	if right.Kind != 1 || right.Scan != 0x1d || right.Flags != 11 || right.VK != 0 {
		t.Fatal("invalid extended key-up", right)
	}
	if k := winKey(keyStroke{Key: keyC, Down: true}); k.Scan != 0x2e || k.Flags != 8 {
		t.Fatal("invalid scan code")
	}
	if (winKeyEvent{Scan: 0x1d, Flags: 1}).key() != keyRCtrl || (winKeyEvent{Scan: 0x2e, Flags: 16}).key() != 0 || (winKeyEvent{Scan: 0x2e, Flags: 2}).key() != 0 {
		t.Fatal("remote events or modifier aliases in source")
	}
}
