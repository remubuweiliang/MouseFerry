package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNativeBridgeValidatesAndSavesLayout(t *testing.T) {
	a, b := stations(t)
	for _, bad := range []string{`{"op":"open"}`, `{"op":"join","ip":"8.8.8.8"}`, `{"op":"writeFile"}`, `{"op":"layout","layout":{"side":"down","speed":100,"scale":100}}`} {
		if r := a.dispatch(bad); !strings.Contains(r, `"error":`) {
			t.Fatalf("accepted %v", bad)
		}
	}
	if a.view().Layout != defaultLayout() {
		t.Fatal("invalid update took effect")
	}
	v := a.dispatch(`{"op":"layout","layout":{"side":"top","offset":20,"scale":75,"speed":200,"reverse":true}}`)
	var reply status
	if err := json.Unmarshal([]byte(v), &reply); err != nil || reply.Layout.Side != "top" || reply.Layout.Speed != 200 || !reply.Layout.Reverse {
		t.Fatal("bad layout response", v)
	}
	s, err := openStore(a.dir)
	if err != nil || s.Layout != reply.Layout {
		t.Fatal("layout not saved", err)
	}
	if r := b.dispatch(`{"op":"open"}`); !strings.Contains(r, `"pairing":true`) {
		t.Fatal("not open", r)
	}
	b.dispatch(`{"op":"cancel"}`)
	if b.view().Pairing {
		t.Fatal("not cancelled")
	}
	if r := a.dispatch(`{"op":"state"}`); strings.Contains(r, a.id) || strings.Contains(r, "identity") {
		t.Fatal("leaked identity")
	}
}

func TestSuspendStopsAndWaitsForAllWakeEvents(t *testing.T) {
	a, b := stations(t)
	pairStations(t, a, b)
	done, _ := startLink(t, a, b)
	until(t, "session", func() bool { return a.view().Online })
	a.suspend(1, true)
	finished(t, done)
	a.suspend(2, true)
	a.suspend(1, false)
	if _, err := a.reserve("192.168.1.11", b.id); err == nil {
		t.Fatal("resumed while locked")
	}
	a.suspend(2, false)
	if l, err := a.reserve("192.168.1.11", b.id); err != nil {
		t.Fatal(err)
	} else {
		a.finish(l, nil)
	}
}

func TestMissingPermissionDoesNotStealMouse(t *testing.T) {
	a, b := stations(t)
	pairStations(t, a, b)
	a.environment(size{1201, 801}, false)
	done, _ := startLink(t, a, b)
	until(t, "online", func() bool { return a.view().Online })
	e := input{x: 1200, y: 400, dx: 10}
	if a.capture.event(e) || a.capture.event(e) || a.view().Ready {
		t.Fatal("captured before permission")
	}
	a.environment(size{1201, 801}, true)
	finished(t, done)
}

func TestWheelConversion(t *testing.T) {
	for _, tc := range []struct {
		continuous          bool
		lines, pixels, want int
	}{
		{false, 1, 10, 120}, {false, -2, -20, -240}, {true, 0, 1, 3}, {true, 1, -16, -48}, {false, 0, 0, 0}, {false, 1000, 0, 32767},
	} {
		if got := wheelDelta(tc.continuous, tc.lines, tc.pixels); got != tc.want {
			t.Fatalf("wheel %v got %d", tc, got)
		}
	}
}

func TestStatusReflectsUnavailableShortcut(t *testing.T) {
	a, _ := stations(t)
	var info struct {
		Hotkey *bool `json:"hotkey"`
	}
	if err := json.Unmarshal([]byte(a.dispatch(`{"op":"state"}`)), &info); err != nil || info.Hotkey == nil || *info.Hotkey {
		t.Fatal("should indicate unavailable hotkey")
	}
}
