package main

import (
	"testing"
	"time"
)

// Windows 右侧与 Mac 左侧相接。事件均为构造的钩子报文，测试不移动系统指针。
func windowsDesk() board {
	d := exampleBoard()
	d.Tiles[0] = fixtureTile(1, 346, -73, fixtureMonitor("mac", 0, 0, 2560, 1440, 602, 339))
	d.Tiles[1] = fixtureTile(2, 0, 0, fixtureMonitor("pc", 0, 0, 1920, 1080, 346, 193))
	return d
}

func TestWindowsFirstContactDespiteClippedAxis(t *testing.T) {
	for _, tc := range []struct {
		name             string
		before, at, prev point
	}{
		{"same position", point{1915, 541}, point{1919, 540}, point{1919, 540}},
		{"diagonal", point{1913, 540}, point{1919, 541}, point{1919, 540}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newPointer(windowsDesk(), 2)
			var s winSource
			now := time.Now()
			e, _ := s.decode(0x200, tc.before, point{tc.before.x, tc.before.y - 1}, 0, 0)
			if p.handle(e, now).eat {
				t.Fatal("captured interior movement")
			}
			e, _ = s.decode(0x200, tc.at, tc.prev, 0, 0)
			a := p.handle(e, now.Add(8*time.Millisecond))
			if !a.enter || a.frame.To != 1 || a.frame.X != 6 {
				t.Fatalf("first contact missed, delta=(%d,%d)", e.dx, e.dy)
			}
		})
	}
}

func TestWindowsParkEchoDoesNotUndoEntry(t *testing.T) {
	var s winSource
	var parked point
	out := newPacketQueue(8)
	c := capture{cursor: func(hide bool, pt point) {
		if hide {
			parked = pt
		}
	}}
	c.arm(newPointer(windowsDesk(), 2), out, func() { t.Fatal("unexpected cancellation") })
	move := func(at, prev point) {
		if !s.handle(&c, 0x200, at, prev, 0, 0) {
			t.Fatal("movement was not intercepted")
		}
	}
	start := point{1917, 540}
	// 归位尚在排队，已被拦截的越界位置不应该成为下一次移动的起点。
	move(point{1951, 540}, start)
	move(point{1919, 540}, point{1919, 540})
	if !c.remote() || out.size != 1 || (takeTest(out)).Type != "enter" {
		t.Fatal("did not enter Mac")
	}
	// 模拟 SetCursorPos 返回后才到达的归位消息。
	s.reposition(start, parked, windowsDesk().Tiles[1].Monitor, right)
	move(parked, start)
	if !c.remote() || out.size != 0 {
		t.Fatal("cursor parking sent a spurious move or left Mac")
	}
	move(point{parked.x + 20, parked.y}, parked)
	if out.size != 1 {
		t.Fatal("real motion lost")
	}
	if v := takeTest(out); v.Type != "pointer" || v.X <= 6 {
		t.Fatalf("wrong first motion %+v", v)
	}
	move(point{parked.x - 65, parked.y}, parked)
	if c.remote() || out.size != 1 || (takeTest(out)).Type != "leave" {
		t.Fatal("genuine reversal blocked")
	}
}

func TestIdleMoveDoesNotRejectIncomingControl(t *testing.T) {
	var c capture
	out := newPacketQueue(4)
	c.arm(newPointer(windowsDesk(), 1), out, func() { t.Fatal("cancel") })
	c.event(input{x: 55, y: 55})
	if !c.claim(packet{Type: "enter", From: 2, Seq: 1, Revision: 1}) {
		t.Fatal("empty local motion blocked the incoming pointer")
	}
	c.event(input{x: 55, y: 55})
	if !c.receiving() || out.size != 0 {
		t.Fatal("empty local motion revoked control")
	}
	c.event(input{x: 56, y: 55, dx: 1})
	if c.receiving() || out.size != 1 || (takeTest(out)).Type != "take" {
		t.Fatal("genuine mouse motion did not reclaim control")
	}
	if c.claim(packet{Type: "enter", From: 2, Seq: 2, Revision: 1}) {
		t.Fatal("recent physical input lost priority")
	}
}

// 隔离桌面录得的顺序。触边后，排队中的报文仍以旧位置为原点，查询到的指针却已在中心。
func TestWindowsQueuedEdgeMotionSpansPark(t *testing.T) {
	var s winSource
	old, edge, center := point{1918, 371}, point{1919, 371}, point{959, 539}
	s.decode(0x200, edge, old, 0, 0)
	s.reposition(old, center, windowsDesk().Tiles[1].Monitor, right)
	for i, step := range []struct{ at, prev, delta point }{
		{old, center, point{}},
		{edge, center, point{1, 0}},
		{point{1919, 372}, center, point{1, 1}},
		{point{1919, 378}, center, point{1, 7}},
		{point{961, 539}, old, point{2, 0}},
		{center, old, point{}},
		{point{925, 539}, center, point{-34, 0}},
		{center, center, point{}},
	} {
		e, ok := s.decode(0x200, step.at, step.prev, 0, 0)
		if !ok || (point{e.dx, e.dy}) != step.delta {
			t.Errorf("step %d expected %v, got %d,%d", i, step.delta, e.dx, e.dy)
		}
	}
}

func TestWindowsReturnEchoIsNotLocalMotion(t *testing.T) {
	var s winSource
	home, back := point{959, 539}, point{1909, 540}
	s.reposition(home, back, monitor{}, 0)
	e, _ := s.decode(0x200, back, home, 0, 0)
	if e.dx != 0 || e.dy != 0 || e.knownStart {
		t.Fatalf("return echo looked like a physical move: %+v", e)
	}
	at := point{1919, 540}
	e, _ = s.decode(0x200, at, at, 0, 0)
	if e.knownStart || e.dx != 0 {
		t.Fatal("replayed edge inferred movement from return echo")
	}
}

func TestWindowsFastMotionAfterParkingKeepsDirection(t *testing.T) {
	home := point{959, 539}
	for _, tc := range []struct {
		side         int
		old, hit, at point
	}{
		{right, point{1879, 540}, point{1919, 540}, point{1500, 539}},
		{left, point{90, 540}, point{0, 540}, point{481, 539}},
		{bottom, point{959, 1040}, point{959, 1079}, point{959, 822}},
		{top, point{959, 43}, point{959, 0}, point{959, 211}},
	} {
		var s winSource
		s.decode(0x200, tc.hit, tc.old, 0, 0)
		s.reposition(tc.old, home, windowsDesk().Tiles[1].Monitor, tc.side)
		e, _ := s.decode(0x200, tc.at, home, 0, 0)
		if e.dx != tc.at.x-home.x || e.dy != tc.at.y-home.y {
			t.Errorf("first move to %v reversed: %d,%d", tc.at, e.dx, e.dy)
		}
	}
}

func TestWindowsOneReportReturn(t *testing.T) {
	screen := size{1920, 1080}
	for _, tc := range []struct {
		side               string
		hit, inside, again point
	}{
		{"right", point{1919, 540}, point{1909, 540}, point{1919, 540}},
		{"right", point{1919, 540}, point{1909, 540}, point{1949, 540}},
		{"left", point{0, 540}, point{10, 540}, point{0, 540}},
		{"bottom", point{960, 1079}, point{960, 1069}, point{960, 1089}},
		{"top", point{960, 0}, point{960, 10}, point{960, 0}},
	} {
		t.Run(tc.side, func(t *testing.T) {
			p := pairPointer(tc.side, 0, 100, 100, false, screen, screen)
			now := time.Now()
			var s winSource
			hit, _ := s.decode(0x200, tc.hit, tc.inside, 0, 0)
			cross(t, p, hit, now)
			now = now.Add(time.Second)
			ret := p.handle(input{dx: -2 * hit.dx, dy: -2 * hit.dy}, now)
			if !ret.leave || ret.warp != tc.inside {
				t.Fatalf("wrong return %+v", ret)
			}
			s.reposition(p.home(), ret.warp, monitor{}, 0)
			replay, _ := s.decode(0x200, tc.hit, tc.hit, 0, 0)
			if p.handle(replay, now.Add(time.Millisecond)).eat {
				t.Fatal("replayed clipped event crossed")
			}
			e, _ := s.decode(0x200, tc.again, ret.warp, 0, 0)
			if !p.handle(e, now.Add(8*time.Millisecond)).enter {
				t.Fatal("first outward movement from inside blocked")
			}
		})
	}
}

func TestWindowsClippedEdgeStaysGuarded(t *testing.T) {
	now := time.Now()
	for _, at := range []point{{2559, 521}, {2559, 520}, {2569, 520}} {
		p := newPointer(exampleBoard(), 1)
		p.handle(input{x: 2559, y: 520, dx: 12}, now)
		p.handle(input{dx: -120}, now.Add(time.Millisecond))
		s := winSource{last: point{10, 0}}
		e, _ := s.decode(0x200, at, point{2559, 520}, 0, 0)
		if p.handle(e, now.Add(8*time.Millisecond)).eat {
			t.Fatalf("bounce for %v", at)
		}
	}
}

func TestWindowsEdgeMotionNeedsLocalInput(t *testing.T) {
	edge, inside := point{1919, 540}, point{1912, 540}
	for _, tc := range []struct {
		name       string
		msg, flags uint32
	}{
		{"drag", 0x201, 0},
		{"injected", 0x200, 1},
		{"lowerIntegrity", 0x200, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var s winSource
			var c capture
			out := newPacketQueue(2)
			c.arm(newPointer(windowsDesk(), 2), out, func() { t.Fatal("cancel") })
			s.handle(&c, 0x200, inside, point{1910, 540}, 0, 0)
			s.handle(&c, tc.msg, edge, inside, 0, tc.flags)
			if s.handle(&c, 0x200, point{1919, 541}, edge, 0, 0) || c.remote() || out.size != 0 {
				t.Fatal("crossed while dragging or after injected motion")
			}
		})
	}
}

func TestWindowsStationaryRefreshDoesNotStealKeyboardOrIncomingMouse(t *testing.T) {
	var c capture
	q := newPacketQueue(8)
	c.arm(newPointer(windowsDesk(), 2), q, func() { t.Fatal("cancel") })
	var s winSource
	pt := point{900, 400}
	s.handle(&c, 0x200, pt, point{893, 398}, 0, 0)
	c.focus(2, 1, true, 1)
	c.recent = time.Time{}
	s.handle(&c, 0x200, pt, pt, 0, 0)
	if q.size != 0 || !c.recent.IsZero() {
		t.Fatal("refresh claimed local keyboard focus")
	}
	if !c.claim(packet{Type: "enter", Seq: 1, From: 1, Revision: 1}) {
		t.Fatal("cannot start inbound")
	}
	s.handle(&c, 0x200, pt, pt, 0, 0)
	if q.size != 0 || !c.receiving() {
		t.Fatal("refresh cancelled incoming mouse")
	}
	s.handle(&c, 0x200, point{901, 400}, pt, 0, 0)
	if q.size != 1 || takeTest(q).Type != "take" {
		t.Fatal("genuine mouse did not reclaim control")
	}
}
