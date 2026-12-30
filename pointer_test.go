package main

import (
	"math"
	"testing"
	"time"
)

func TestFourSeamsMapToFacingEdgeAndBack(t *testing.T) {
	for _, tc := range []struct {
		side         string
		hit          input
		target, back point
	}{
		{"right", input{x: 1000, y: 200, dx: 6}, point{6, 400}, point{990, 200}},
		{"left", input{x: 0, y: 200, dx: -6}, point{1994, 400}, point{10, 200}},
		{"bottom", input{x: 250, y: 800, dy: 6}, point{500, 6}, point{250, 790}},
		{"top", input{x: 250, y: 0, dy: -6}, point{500, 1594}, point{250, 10}},
	} {
		t.Run(tc.side, func(t *testing.T) {
			p := newPointer(layout{Side: tc.side, Scale: 100, Speed: 100}, size{1001, 801}, size{2001, 1601})
			now := time.Now()
			if p.handle(tc.hit, now).eat {
				t.Fatal("first edge contact stole a local event")
			}
			a := p.handle(tc.hit, now)
			if !a.eat || !a.enter || a.warp != (point{500, 400}) || a.frame.Type != "enter" || a.frame.X != tc.target.x || a.frame.Y != tc.target.y {
				t.Fatalf("wrong entry %+v", a)
			}
			b := p.handle(input{dx: -2 * tc.hit.dx, dy: -2 * tc.hit.dy}, now.Add(time.Second))
			if !b.eat || !b.leave || b.frame.Type != "leave" || b.warp != tc.back {
				t.Fatalf("wrong exit %+v", b)
			}
			p.handle(tc.hit, now.Add(time.Second))
			if p.handle(tc.hit, now.Add(time.Second)).enter {
				t.Fatal("immediate bounce")
			}
		})
	}
}

func TestOffsetAllowsOnlySharedPart(t *testing.T) {
	l := layout{Side: "right", Scale: 50, Offset: 25, Speed: 100}
	p := newPointer(l, size{1201, 801}, size{801, 401})
	now := time.Now()
	hit := input{x: 1200, y: 399, dx: 10}
	for range 4 {
		if p.handle(hit, now).eat {
			t.Fatal("crossed above short monitor")
		}
	}
	hit.y = 600
	p.handle(hit, now)
	if a := p.handle(hit, now); !a.enter || a.frame.Y != 200 {
		t.Fatalf("middle %+v", a)
	}
	p.handle(input{dy: 1000}, now)
	if b := p.handle(input{dx: -40}, now); !b.leave || b.warp.y != 800 {
		t.Fatalf("bottom %+v", b)
	}
}

func TestUnsharedReturnEdgeAndLocalDrag(t *testing.T) {
	l := layout{Side: "left", Scale: 100, Offset: -50, Speed: 100}
	p := newPointer(l, size{901, 801}, size{901, 801})
	now := time.Now()
	hit := input{x: 0, y: 200, dx: -9, held: true}
	for range 3 {
		if p.handle(hit, now).eat {
			t.Fatal("stole local drag")
		}
	}
	hit.held = false
	p.handle(hit, now)
	if a := p.handle(hit, now); !a.enter || a.frame.Y != 600 {
		t.Fatalf("entry %+v", a)
	}
	if a := p.handle(input{dx: 30, dy: -500}, now); a.leave || a.frame.X != 900 {
		t.Fatalf("crossed a gap %+v", a)
	}
	if a := p.handle(input{dx: 1, dy: 400}, now); !a.leave || a.warp.y != 100 {
		t.Fatalf("valid return %+v", a)
	}
}

func TestDragClickScrollAndFractionalMotion(t *testing.T) {
	p := newPointer(layout{Side: "right", Scale: 100, Speed: 50, Reverse: true}, size{901, 801}, size{901, 801})
	now := time.Now()
	hit := input{x: 900, y: 100, dx: 12}
	p.handle(hit, now)
	p.handle(hit, now)
	for range 10 {
		p.handle(input{dx: 1}, now)
	}
	if a := p.handle(input{button: 1, down: true}, now); a.frame.X != 11 || a.frame.Buttons != 1 {
		t.Fatalf("down %+v", a)
	}
	if a := p.handle(input{button: 5, down: true}, now); a.frame.Buttons != 17 {
		t.Fatalf("two buttons %+v", a)
	}
	if a := p.handle(input{wheelX: 120, wheelY: -240}, now); a.frame.WheelX != -120 || a.frame.WheelY != 240 || a.frame.Buttons != 17 {
		t.Fatalf("scroll %+v", a)
	}
	if a := p.handle(input{dx: -80}, now); a.leave || a.frame.X != 0 {
		t.Fatalf("lost drag %+v", a)
	}
	p.handle(input{button: 5}, now)
	if a := p.handle(input{button: 1}, now); a.frame.Buttons != 0 || a.leave {
		t.Fatalf("up %+v", a)
	}
	if a := p.handle(input{dx: -8}, now); !a.leave {
		t.Fatal("stuck on receiver")
	}
}

func TestLayoutValidity(t *testing.T) {
	for _, bad := range []layout{{"x", 0, 100, 100, false}, {"top", 0, 0, 100, false}, {"left", 99, 50, 100, false}, {"bottom", 0, 100, 0, false}} {
		if bad.valid() {
			t.Errorf("accepted %+v", bad)
		}
	}
	if !defaultLayout().valid() {
		t.Fatal("defaults")
	}
	for _, k := range []int{50, 100, 150} {
		for _, o := range []int{-60, 0, 60} {
			l := layout{Side: "right", Offset: o, Scale: k, Speed: 100}
			for i := 0; i <= 1000; i++ {
				u := float64(i) / 1000
				if v, ok := l.toPeer(u); ok {
					if u2, ok := l.toLocal(v); !ok || math.Abs(u-u2) > 1e-9 {
						t.Fatalf("roundtrip %+v: %g -> %g -> %g", l, u, v, u2)
					}
				}
			}
		}
	}
}
