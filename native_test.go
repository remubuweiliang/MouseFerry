package main

import (
	"testing"
	"time"
)

func TestWindowsHookHandlesInjectedAndClippedEvents(t *testing.T) {
	s := winSource{}
	if _, ok := s.decode(0x0200, point{703, 422}, point{99, 104}, 0, 1); ok {
		t.Fatal("injected motion loop")
	}
	e, ok := s.decode(0x0200, point{1919, 800}, point{1910, 801}, 0, 0)
	if !ok || e.dx != 9 || e.dy != -1 || e.held {
		t.Fatal(e)
	}
	e, ok = s.decode(0x0200, point{1919, 800}, point{1919, 800}, 0, 0)
	if !ok || e.dx <= 0 {
		t.Fatal("motion at clipped desktop edge disappeared", e)
	}
	e, ok = s.decode(0x020b, point{}, point{}, 2<<16, 0)
	if !ok || e.button != 5 || !e.down {
		t.Fatal("side button", e)
	}
	if e, _ = s.decode(0x0200, point{10, 20}, point{}, 0, 0); !e.held {
		t.Fatal("drag state lost")
	}
	if e, _ = s.decode(0x020c, point{}, point{}, 2<<16, 0); e.button != 5 || e.down {
		t.Fatal("side button up")
	}
	if e, _ = s.decode(0x020a, point{}, point{}, 0xff880000, 0); e.wheelY != -120 || e.held {
		t.Fatal("vertical scroll", e)
	}
	if e, _ = s.decode(0x020e, point{}, point{}, 0x780000, 0); e.wheelX != 120 {
		t.Fatal("horizontal scroll", e)
	}
}
func TestVirtualDesktopCoordinatesAvoidMonitorGaps(t *testing.T) {
	ms := []monitor{fixtureMonitor("m", 0, 0, 2560, 1440, 600, 338), fixtureMonitor("n", -1920, -180, 1920, 1080, 600, 338)}
	origin, extent := bounds(ms)
	var received []mouseInput
	dst := target{screen: extent, origin: origin, monitors: ms, send: func(s []mouseInput) error { received = append(received, s...); return nil }}
	if dst.apply(packet{Type: "enter", X: -520, Y: 1001}) == nil {
		t.Fatal("virtual gap was clickable")
	}
	if err := dst.apply(packet{Type: "enter", X: -1400, Y: 30}); err != nil {
		t.Fatal(err)
	}
	if len(received) != 1 || received[0].Flags != 0xc001 || received[0].location(origin, extent) != (point{-1400, 30}) {
		t.Fatal(received)
	}
}
func TestRotatedPhysicalDimensionsAndFallback(t *testing.T) {
	m := monitor{Width: 1080, Height: 1920}
	m.measure(531, 299)
	if m.MMWidth != 299 || m.MMHeight != 531 {
		t.Fatal(m)
	}
	n := monitor{Width: 1024, Height: 768}
	n.measure(0, 0)
	if w, h := n.dimensions(); w != 400 || h != 300 {
		t.Fatalf("fallback %dx%d", w, h)
	}
}
func TestNativeMouseActionsForMac(t *testing.T) {
	var c macSource
	at := time.Now()
	origin, extent := point{-800, 0}, size{1600, 600}
	event := mouseInput{Flags: 0xc001, DX: absolute(200, 1600), DY: absolute(100, 600)}
	v := c.translate(event, origin, extent, at, time.Second/2)
	if v.point != (point{-600, 100}) || v.kind != mouseMove {
		t.Fatal("bad native position", v)
	}
	for _, tc := range []struct {
		flags, data         uint32
		kind, button, count int
	}{
		{2, 0, mouseDown, 0, 1}, {0xc001, 0, mouseDrag, 0, 1}, {4, 0, mouseUp, 0, 1},
		{2, 0, mouseDown, 0, 2}, {4, 0, mouseUp, 0, 2}, {8, 0, mouseDown, 1, 1}, {16, 0, mouseUp, 1, 1},
		{128, 2, mouseDown, 4, 1}, {256, 2, mouseUp, 4, 1},
	} {
		e := mouseInput{Flags: tc.flags, Data: tc.data}
		if tc.flags == 0xc001 {
			e = event
		}
		v = c.translate(e, origin, extent, at, time.Second/2)
		if v.kind != tc.kind || v.button != tc.button || v.clicks != tc.count {
			t.Fatalf("translation %+v -> %+v", tc, v)
		}
	}
	v = c.translate(mouseInput{Flags: 0x1000, Data: 120}, origin, extent, at, time.Second/2)
	if v.kind != mouseWheel || v.horizontal != -40 || v.vertical != 0 {
		t.Fatal("horizontal scroll direction", v)
	}
}

func TestEdgeOvershootStillFindsLastVisiblePixel(t *testing.T) {
	p := newPointer(exampleBoard(), 1)
	now := time.Now()
	hit := input{x: 2568, y: 720, dx: 12}
	if p.handle(hit, now).eat || !p.handle(hit, now.Add(8*time.Millisecond)).enter {
		t.Fatal("Windows proposed position outside desktop skipped the seam")
	}
}
