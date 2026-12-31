package main

import (
	"net"
	"testing"
	"time"
)

func TestFirstPixelReturnOnEveryEdge(t *testing.T) {
	for _, tc := range []struct {
		side      string
		hit, back input
	}{
		{"right", input{x: 1919, y: 400, dx: 1}, input{dx: -6}},
		{"left", input{x: 0, y: 400, dx: -1}, input{dx: 6}},
		{"bottom", input{x: 600, y: 1079, dy: 1}, input{dy: -6}},
		{"top", input{x: 600, y: 0, dy: -1}, input{dy: 6}},
	} {
		t.Run(tc.side, func(t *testing.T) {
			p := pairPointer(tc.side, 0, 100, 100, false, size{1920, 1080}, size{1920, 1080})
			now := time.Now()
			cross(t, p, tc.hit, now)
			if a := p.handle(tc.back, now.Add(8*time.Millisecond)); !a.leave {
				t.Fatal("touching the edge still required another push", a)
			}
		})
	}
}

func TestKeepRealOvershootAcrossUnequalDisplays(t *testing.T) {
	p := pairPointer("right", 0, 100, 100, false, size{1920, 1080}, size{2560, 1440})
	a := cross(t, p, input{x: 1949, y: 540, dx: 32, knownStart: true}, time.Now())
	if a.frame.X != 40 {
		t.Fatal("lost movement beyond the seam", a.frame.X)
	}
	p = pairPointer("right", 0, 100, 100, false, size{1920, 1080}, size{2560, 1440})
	if got := cross(t, p, input{x: 1919, y: 540, dx: 32, knownStart: true}, time.Now()); got.frame.X != 6 {
		t.Fatal("invented movement from clipped position", got.frame.X)
	}
}

func TestInterruptionRestoresPointNearOriginalSeam(t *testing.T) {
	for _, disconnect := range []bool{false, true} {
		var at point
		c := capture{cursor: func(hide bool, pt point) {
			if !hide {
				at = pt
			}
		}}
		c.arm(newPointer(windowsDesk(), 2), newPacketQueue(4), func() { t.Fatal("cancel") })
		if !c.event(input{x: 1919, y: 411, dx: 1}) {
			t.Fatal("missed seam")
		}
		if disconnect {
			c.disarm()
		} else {
			c.restore(1)
		}
		if c.remote() || at != (point{1909, 411}) {
			t.Fatal("unexpected recovery point", at)
		}
	}
}

func TestFirstMovementFollowsEntryImmediately(t *testing.T) {
	x, y := net.Pipe()
	a, b := newWire(x), newWire(y)
	defer a.Close()
	defer b.Close()
	out := newPacketQueue(8)
	out.push(packet{Type: "enter"})
	out.push(packet{Type: "pointer", X: 14})
	out.push(packet{Type: "pointer", X: 35})
	out.push(packet{Type: "leave"})
	stop := make(chan struct{})
	defer close(stop)
	go a.transmit(out, stop, time.Second)
	b.SetReadDeadline(time.Now().Add(time.Second))
	for _, v := range []struct {
		kind string
		x    int
	}{{"enter", 0}, {"pointer", 14}, {"pointer", 35}, {"leave", 0}} {
		if got, err := b.read(v.kind); err != nil || got.X != v.x {
			t.Fatalf("wanted %s %d, got %s %d (%v)", v.kind, v.x, got.Type, got.X, err)
		}
	}
}
