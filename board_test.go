package main

import (
	"testing"
	"time"
)

func fixtureMonitor(key string, x, y, w, h, mmw, mmh int) monitor {
	return monitor{Key: key, Left: x, Top: y, Width: w, Height: h, MMWidth: mmw, MMHeight: mmh}
}
func fixtureTile(slot, x, y int, m monitor) tile {
	w, h := m.dimensions()
	return tile{Slot: slot, Monitor: m, Place: placement{X: x, Y: y, W: w, H: h}, Speed: 100}
}
func exampleBoard() board {
	return board{Revision: 1, Rules: defaultRules(), Tiles: []tile{
		fixtureTile(1, 0, 0, fixtureMonitor("a", 0, 0, 2560, 1440, 600, 338)),
		fixtureTile(2, 600, 0, fixtureMonitor("b", 0, 0, 1920, 1080, 600, 338)),
	}}
}
func cross(t *testing.T, p *pointer, hit input, now time.Time) action {
	t.Helper()
	if p.handle(hit, now).eat {
		t.Fatal("first contact intercepted")
	}
	a := p.handle(hit, now.Add(10*time.Millisecond))
	if !a.enter || !a.eat {
		t.Fatalf("no entry: %+v", a)
	}
	return a
}
func TestPhysicalMotionPreservesDistanceInBothDirections(t *testing.T) {
	for _, tt := range []struct {
		slot          int
		hit           input
		y, dx, travel int
	}{
		{1, input{x: 2559, y: 720, dx: 8}, 540, 400, 300},
		{2, input{x: 0, y: 540, dx: -8}, 720, -300, -400},
	} {
		p := newPointer(exampleBoard(), tt.slot)
		now := time.Now()
		a := cross(t, p, tt.hit, now)
		b := p.handle(input{dx: tt.dx}, now.Add(20*time.Millisecond))
		if a.frame.Y != tt.y || b.frame.X-a.frame.X != tt.travel {
			t.Fatalf("slot %d got %+v -> %+v", tt.slot, a.frame, b.frame)
		}
	}
}
func TestPhysicalMonitorSizeTrimAndFallback(t *testing.T) {
	d := exampleBoard()
	d.Tiles[1] = fixtureTile(2, 600, 0, fixtureMonitor("b", 0, 0, 1920, 1080, 450, 253))
	d.Tiles[1].Speed = 125
	now := time.Now()
	p := newPointer(d, 1)
	a := cross(t, p, input{x: 2559, y: 360, dx: 8}, now)
	b := p.handle(input{dx: 100}, now)
	if b.frame.X-a.frame.X != 125 {
		t.Fatalf("per-device trim or physical width ignored: %+v", b)
	}
	for i, m := range []monitor{fixtureMonitor("a", 0, 0, 2560, 1440, 0, 0), fixtureMonitor("b", 0, 0, 1920, 1080, 0, 0)} {
		d.Tiles[i] = fixtureTile(i+1, 0, 0, m)
	}
	d.Tiles[1].Place.X = d.Tiles[0].Place.W
	p = newPointer(d, 1)
	a = cross(t, p, input{x: 2559, y: 720, dx: 8}, now)
	for range 100 {
		b = p.handle(input{dx: 1}, now)
	}
	if b.frame.X-a.frame.X != 75 || b.frame.Y != 540 {
		t.Fatal("missing metadata should use proportional motion", b)
	}
}
func TestRouteBetweenMembersAndBackThroughOffset(t *testing.T) {
	d := exampleBoard()
	d.Tiles = append(d.Tiles, fixtureTile(3, 1200, 0, fixtureMonitor("c", -1280, 0, 1280, 720, 600, 338)))
	p := newPointer(d, 1)
	now := time.Now()
	a := cross(t, p, input{x: 2559, y: 720, dx: 10}, now)
	b := p.handle(input{dx: 2600}, now)
	if a.frame.To != 2 || !b.enter || b.depart.To != 2 || b.depart.Type != "leave" || b.frame.To != 3 || b.frame.X != -1274 || b.frame.Y != 360 {
		t.Fatalf("A to B to C wrong: %+v", b)
	}
	c := p.handle(input{dx: -50}, now)
	if !c.enter || c.frame.To != 2 || c.depart.To != 3 {
		t.Fatal("C to B wrong", c)
	}
	r := p.handle(input{dx: -2600}, now)
	if !r.leave || r.warp.y != 720 || r.warp.x != 2549 {
		t.Fatal("return to originating machine", r)
	}
	d.Tiles = append(d.Tiles[:1], d.Tiles[2])
	if a = cross(t, newPointer(d, 1), input{x: 2559, y: 720, dx: 12}, now); a.frame.To != 3 {
		t.Fatal("offline middle monitor blocked movement")
	}
}
func TestLayoutWithSplitEdgeAndNegativeOSCoordinates(t *testing.T) {
	d := exampleBoard()
	d.Tiles[1].Place.H = 169
	d.Tiles = append(d.Tiles, fixtureTile(3, 600, 169, fixtureMonitor("c", 0, -1080, 1920, 1080, 600, 338)))
	now := time.Now()
	for _, v := range []struct{ y, to int }{{360, 2}, {1080, 3}} {
		a := cross(t, newPointer(d, 1), input{x: 2559, y: v.y, dx: 12}, now)
		if a.frame.To != v.to {
			t.Fatal("wrong destination", a.frame)
		}
	}
	d.Tiles[1].Slot = 1
	d.Tiles[1].Monitor.Left = 2560
	p := newPointer(d, 1)
	hit := input{x: 2559, y: 360, dx: 12}
	for range 3 {
		if p.handle(hit, now).eat {
			t.Fatal("intercepted native seam")
		}
	}
}
func TestDwellPushAndCornersAreConfigurable(t *testing.T) {
	d := exampleBoard()
	d.Rules = rules{Dwell: 100, Push: 12, Corner: 24}
	p := newPointer(d, 1)
	now := time.Now()
	e := input{x: 2559, y: 3, dx: 20}
	for i := range 4 {
		if p.handle(e, now.Add(time.Duration(i)*100*time.Millisecond)).eat {
			t.Fatal("hot corner")
		}
	}
	e.y = 700
	now = now.Add(time.Second)
	if p.handle(e, now).eat || p.handle(e, now.Add(50*time.Millisecond)).eat || !p.handle(e, now.Add(120*time.Millisecond)).enter {
		t.Fatal("dwell ignored")
	}
	p = newPointer(d, 1)
	e.dx = 2
	if p.handle(e, now).eat || p.handle(e, now.Add(110*time.Millisecond)).eat {
		t.Fatal("light push")
	}
	e.dx = 10
	if !p.handle(e, now.Add(130*time.Millisecond)).enter {
		t.Fatal("push threshold")
	}
}
func TestBoardRejectsOverlapInvalidMetricsAndUnknownMember(t *testing.T) {
	d := exampleBoard()
	if !d.valid() {
		t.Fatal("good board")
	}
	for _, edit := range []func(*tile){
		func(a *tile) { a.Place.X = 50 }, func(a *tile) { a.Slot = 9 }, func(a *tile) { a.Place.H = 0 }, func(a *tile) { a.Speed = 0 },
		func(a *tile) { a.Monitor.Left = -200000 }, func(a *tile) { a.Monitor.MMHeight = 50000 },
	} {
		d = exampleBoard()
		edit(&d.Tiles[1])
		if d.valid() {
			t.Fatal("accepted invalid layout", d)
		}
	}
}
