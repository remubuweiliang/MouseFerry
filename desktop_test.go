package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNativeBridgeValidatesAndSavesLayout(t *testing.T) {
	a, b := stations(t)
	for _, bad := range []string{`{"op":"join","ip":"8.8.8.8"}`, `{"op":"writeFile"}`, `{"op":"layout","layout":{"places":[]}}`} {
		if r := a.dispatch(bad); !strings.Contains(r, `"error":`) {
			t.Fatal("accepted", bad)
		}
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
	pairStations(t, a, b)
	done, _ := startLink(t, a, b)
	until(t, "online", func() bool { return a.view().Online && b.view().Online })
	u := editBoard(a.view().Desk)
	u.Speeds[2] = 200
	u.Rules.Reverse = true
	u.Places[1].Y = 38
	raw, _ := json.Marshal(request{Op: "layout", Layout: u})
	var reply status
	v := a.dispatch(string(raw))
	if err := json.Unmarshal([]byte(v), &reply); err != nil || reply.Desk.Tiles[1].Place.Y != 38 || reply.Desk.Tiles[1].Speed != 200 || !reply.Desk.Rules.Reverse {
		t.Fatal("bad layout", v)
	}
	if r := a.dispatch(string(raw)); !strings.Contains(r, `"error":`) {
		t.Fatal("accepted stale layout")
	}
	s, err := openStore(a.dir)
	if err != nil || !s.Rules.Reverse || len(s.Profiles) != 1 || s.Trusted[0].Speed != 200 {
		t.Fatal("layout not saved", err)
	}
	a.close()
	finished(t, done)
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
