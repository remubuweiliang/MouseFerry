package main

import (
	"math"
	"testing"
	"time"
)

func TestFastReturnUsesRemainingDistanceOnEachAxis(t *testing.T) {
	now := time.Now()
	for _, tt := range []struct {
		side      string
		hit, back input
		want      point
	}{
		{"right", input{x: 1919, y: 432, dx: 1}, input{dx: -82}, point{1843, 432}},
		{"left", input{x: 0, y: 432, dx: -1}, input{dx: 82}, point{76, 432}},
		{"bottom", input{x: 900, y: 1079, dy: 1}, input{dy: -82}, point{900, 1003}},
		{"top", input{x: 900, y: 0, dy: -1}, input{dy: 82}, point{900, 76}},
	} {
		t.Run(tt.side, func(t *testing.T) {
			p := pairPointer(tt.side, 0, 100, 100, false, size{1920, 1080}, size{1920, 1080})
			cross(t, p, tt.hit, now)
			if a := p.handle(tt.back, now); !a.leave || a.warp != tt.want {
				t.Errorf("fast return lost motion: got %v, want %v", a.warp, tt.want)
			}
		})
	}
}

func TestFastReturnAccountsForSpeedAndDifferentResolution(t *testing.T) {
	// 屏内移动 12 个源像素对应目标的 8 个像素。剩下的 30 个源像素应在本机走完。
	p := pairPointer("right", 0, 100, 50, false, size{1920, 1080}, size{2560, 1440})
	p.desk.Tiles[0].Speed = 150
	now := time.Now()
	cross(t, p, input{x: 1919, y: 540, dx: 4}, now)
	p.handle(input{dx: 3}, now)
	if a := p.handle(input{dx: -42}, now); !a.leave || a.warp.x != 1889 {
		t.Fatal("wrong source distance", a.warp)
	}
}

func TestEdgeModeMapsByPercentageWithoutStretchingMotion(t *testing.T) {
	now := time.Now()
	for _, tt := range []struct {
		side      string
		hit, back input
		want      point
	}{
		{"right", input{x: 1000, y: 80, dx: 1}, input{dx: -6}, point{6, 40}},
		{"left", input{x: 0, y: 80, dx: -1}, input{dx: 6}, point{994, 40}},
		{"top", input{x: 100, y: 0, dy: -1}, input{dy: 14}, point{100, 394}},
		{"bottom", input{x: 100, y: 800, dy: 1}, input{dy: -14}, point{100, 6}},
	} {
		t.Run(tt.side, func(t *testing.T) {
			p := pairPointer(tt.side, 0, 50, 100, false, size{1001, 801}, size{1001, 401})
			if p.handle(tt.hit, now).enter {
				t.Fatal("physical alignment must remain the default")
			}
			p.desk.Rules.FullEdge, p.desk.FullEdgeReady = true, true
			a := cross(t, p, tt.hit, now)
			if got := (point{a.frame.X, a.frame.Y}); got != tt.want {
				t.Fatalf("entry %v, want %v", got, tt.want)
			}
			b := p.handle(tt.back, now)
			if !b.leave || (tt.side == "right" || tt.side == "left") && b.warp.y != tt.hit.y ||
				(tt.side == "top" || tt.side == "bottom") && b.warp.x != tt.hit.x {
				t.Fatalf("inverse mapping %+v", b)
			}
		})
	}
}

func TestWholeEdgeDiagonalMotionSplitsAtBoundary(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		side            string
		start, diagonal input
		entry, back     point
	}{
		{"right", input{x: 1000, y: 400, dx: 1}, input{x: 1012, y: 560, dx: 24, dy: 160}, point{6, 130}, point{988, 520}},
		{"left", input{x: 0, y: 400, dx: -1}, input{x: -12, y: 560, dx: -24, dy: 160}, point{994, 130}, point{12, 520}},
		{"bottom", input{x: 400, y: 1000, dy: 1}, input{x: 560, y: 1012, dx: 160, dy: 24}, point{130, 6}, point{520, 988}},
		{"top", input{x: 400, y: 0, dy: -1}, input{x: 560, y: -12, dx: 160, dy: -24}, point{130, 994}, point{520, 12}},
	} {
		t.Run(tc.side, func(t *testing.T) {
			// 第二块屏幕沿边方向只有四分之一的像素，定位按比例，屏内速度为本机的一半。
			dst := size{1001, 251}
			back := input{dx: -tc.diagonal.dx, dy: 160}
			if tc.side == "bottom" || tc.side == "top" {
				dst, back = size{251, 1001}, input{dx: 160, dy: -tc.diagonal.dy}
			}
			pair := func() *pointer {
				p := pairPointer(tc.side, 0, 100, 50, false, size{1001, 1001}, dst)
				p.desk.Rules.FullEdge, p.desk.FullEdgeReady = true, true
				return p
			}
			tc.diagonal.knownStart = true
			a := cross(t, pair(), tc.diagonal, now)
			if got := (point{a.frame.X, a.frame.Y}); got != tc.entry {
				t.Errorf("entry %v, want %v", got, tc.entry)
			}
			p := pair()
			cross(t, p, tc.start, now)
			if b := p.handle(back, now); !b.leave || b.warp != tc.back {
				t.Errorf("return %v, want %v", b.warp, tc.back)
			}
		})
	}
}

func TestWholeEdgeNeverOverridesOtherDisplaysOrGuards(t *testing.T) {
	d := windowsDesk()
	e := input{x: 0, y: 70, dx: -3}
	now := time.Now()
	check := func(want bool) {
		t.Helper()
		if got := newPointer(d, 1).handle(e, now).enter; got != want {
			t.Fatalf("crossing %v want %v", got, want)
		}
	}
	d.Rules.FullEdge = true
	check(false)
	d.FullEdgeReady = true
	check(true)
	e.held = true
	check(false)
	e.held = false
	e.y = 3
	check(false)
	e.y = 70
	d.Tiles = append(d.Tiles, fixtureTile(3, 948, -73, fixtureMonitor("third", 0, 0, 1920, 1080, 346, 193)))
	check(false)
}

func TestWholeEdgeRoundTripEveryRow(t *testing.T) {
	d := windowsDesk()
	d.Rules.FullEdge, d.FullEdgeReady = true, true
	now := time.Now()
	for i, tile := range d.Tiles {
		side := left
		if i == 1 {
			side = right
		}
		for y := 0; y < tile.Monitor.Height; y++ {
			m := tile.Monitor
			e := input{x: 0, y: y, dx: -1}
			if side == right {
				e.x, e.dx = m.Width-1, 1
			}
			p := newPointer(d, tile.Slot)
			a := p.handle(e, now)
			if y < d.Rules.Corner || y >= m.Height-d.Rules.Corner {
				if a.eat {
					t.Fatal("corner captured", i, y)
				}
				continue
			}
			if !a.enter {
				t.Fatal("missed edge", i, y)
			}
			other := d.Tiles[1-i].Monitor
			if math.Abs(float64(a.frame.Y)-float64(y)*float64(other.Height-1)/float64(m.Height-1)) > 0.501 {
				t.Fatal("not proportional", i, y)
			}
			b := p.handle(input{dx: -e.dx * 32}, now)
			if !b.leave || math.Abs(float64(b.warp.y-y)) > 1 {
				t.Fatal("round trip drift", i, y, b.warp)
			}
		}
	}
}

func TestFullEdgeNegotiatedAndRememberedOnlyForTwoScreens(t *testing.T) {
	host, guest := groupComputer(t, false, "Desk"), groupComputer(t, true, "Laptop")
	done := addComputer(t, host, guest)
	if !host.view().Desk.FullEdgeReady || !guest.view().Desk.FullEdgeReady {
		t.Fatal("not negotiated")
	}
	edit := editBoard(host.view().Desk)
	edit.Places[1].Y = 140
	edit.Rules.FullEdge = true
	if err := host.changeLayout(edit); err != nil {
		t.Fatal(err)
	}
	until(t, "whole edge", func() bool { return guest.view().Desk.Rules.FullEdge })
	check := func(a *station, expected bool) {
		t.Helper()
		d := a.view().Desk
		if !d.Rules.FullEdge || d.FullEdgeReady != expected {
			t.Fatal("preference or negotiation", d.Rules, d.FullEdgeReady)
		}
		if got, _ := d.next(0, right, 0.1); (got == 1) != expected {
			t.Fatalf("unexpected route, target %d", got)
		}
	}
	check(host, true)
	check(guest, true)
	if !host.capture.event(input{x: 1919, y: 108, dx: 1}) {
		t.Fatal("missed unmatched edge")
	}
	until(t, "received", func() bool { return guest.view().Receiving })
	host.capture.event(input{dx: -20})
	until(t, "returned", func() bool { return !guest.view().Remote })
	stored, err := openStore(host.dir)
	if err != nil || !stored.Rules.FullEdge || stored.Trusted[0].Device.ID != guest.id {
		t.Fatal("settings lost", err)
	}
	third := groupComputer(t, true, "Third")
	closing := addComputer(t, host, third)
	until(t, "third ready", func() bool { return len(guest.view().Desk.Tiles) == 3 })
	check(host, false)
	check(guest, false)
	third.close()
	finished(t, closing)
	until(t, "two screens but three paired", func() bool { return len(guest.view().Desk.Tiles) == 2 })
	check(guest, false)
	if err := host.forget(3); err != nil {
		t.Fatal(err)
	}
	until(t, "back to intended pair", func() bool { return guest.view().Desk.FullEdgeReady })
	check(guest, true)
	host.close()
	finished(t, done)
}

func TestEdgeStatusReportsGuardAndClearsAcrossSessions(t *testing.T) {
	var c capture
	d := windowsDesk()
	d.Rules.Push = 5
	q := newPacketQueue(16)
	c.arm(newPointer(d, 1), q, func() { t.Fatal("cancel") })
	check := func(want string) {
		t.Helper()
		if _, _, _, got := c.snapshot(); got != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	}
	check("")
	for _, tt := range []struct {
		y       int
		outcome string
	}{{1, "edgeCorner"}, {80, "edgeGap"}, {540, "edgeWaiting"}, {540, "edgeSent"}} {
		c.event(input{x: 0, y: tt.y, dx: -3})
		check(tt.outcome)
	}
	c.restore(1)
	check("edgeDeclined")
	c.event(input{x: 150, y: 500, dx: -50})
	c.event(input{x: 0, y: 500, dx: -10})
	c.event(input{dx: 30})
	check("edgeBack")
	c.disarm()
	check("")
}
