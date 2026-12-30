//go:build darwin && cgo

package main

import "testing"

func TestMacDisplayInventory(t *testing.T) {
	displays := macDisplays()
	if len(displays) == 0 {
		t.Skip("no active displays")
	}
	if !validMonitors(displays) {
		t.Fatal("invalid or duplicated Mac display identifiers")
	}
	sortMonitors(displays)
	if !displays[0].contains(0, 0) {
		t.Fatal("main display did not contain the desktop origin")
	}
	measured := 0
	for _, d := range displays {
		if d.MMWidth > 0 {
			measured++
		}
	}
	t.Logf("%d active displays, %d reported physical size", len(displays), measured)
}
