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
