//go:build darwin && cgo

package main

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func TestMacHandoffPreservesPositionUntilReturn(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "cursor")
	if out, err := exec.Command("xcrun", "clang", "tests/mac_cursor.m", "-o", exe).CombinedOutput(); err != nil {
		t.Fatalf("compile cursor test: %v\n%s", err, out)
	}
	if out, err := exec.Command(exe).CombinedOutput(); err != nil {
		t.Fatalf("cursor handoff: %v\n%s", err, out)
	}
}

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

func TestMacBuildsPhysicalKeyEventsWithoutPosting(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "keyboard")
	if out, err := exec.Command("xcrun", "clang", "tests/mac_keys.m", "-framework", "ApplicationServices", "-framework", "Carbon", "-o", exe).CombinedOutput(); err != nil {
		t.Fatalf("compile keyboard test: %v\n%s", err, out)
	}
	if out, err := exec.Command(exe).CombinedOutput(); err != nil {
		t.Fatalf("keyboard events: %v\n%s", err, out)
	}
}
