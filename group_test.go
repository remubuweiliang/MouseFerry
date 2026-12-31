package main

import (
	"encoding/json"
	"fmt"
	"sync/atomic"
	"testing"
	"time"
)

func groupComputer(t *testing.T, windows bool, name string) *station {
	t.Helper()
	a := newStation(testStore(t), windows, name, size{1920, 1080})
	a.environment(size{1920, 1080}, true)
	a.capture.cursor = func(bool, point) {}
	a.inject = func(seq []mouseInput) error { return nil }
	t.Cleanup(a.close)
	return a
}

func pairMember(t *testing.T, a, b *station) {
	t.Helper()
	before := a.view()
	done := propose(t, a, b)
	if err := a.verify(a.view().Ticket, b.view().Code); err != nil {
		t.Fatal(err)
	}
	until(t, "group approval", func() bool { return b.view().Stage == "approve" })
	if len(a.view().Peers) != len(before.Peers) || len(b.view().Peers) != 0 {
		t.Fatal("implicitly approved member")
	}
	if err := b.approve(b.view().Ticket); err != nil {
		t.Fatal(err)
	}
	finished(t, done)
}
func addComputer(t *testing.T, a, b *station) <-chan struct{} {
	t.Helper()
	before := a.view()
	pairMember(t, a, b)
	incoming, _ := startLink(t, a, b)
	until(t, "synchronized group", func() bool {
		return b.view().Online && len(a.view().Desk.Tiles) == len(before.Desk.Tiles)+1 && a.view().Desk.Revision == b.view().Desk.Revision
	})
	return incoming
}
func pushRight(t *testing.T, a *station) {
	t.Helper()
	e := input{x: 1919, y: 540, dx: 10}
	if !a.capture.event(e) {
		t.Fatal("right edge not shared", a.view().Desk)
	}
}
func TestEightComputerGroupAndRevocation(t *testing.T) {
	h := groupComputer(t, true, "Desk")
	var peers []*station
	var ends []<-chan struct{}
	for i := range 7 {
		m := groupComputer(t, i%2 == 0, fmt.Sprintf("Device %d", i))
		ends = append(ends, addComputer(t, h, m))
		peers = append(peers, m)
	}
	until(t, "eight online", func() bool {
		for _, m := range peers {
			if len(m.view().Desk.Tiles) != 8 {
				return false
			}
		}
		return true
	})
	stranger := groupComputer(t, false, "Device 0")
	if _, err := h.reservePair("192.168.1.11", stranger.id); err == nil {
		t.Fatal("accepted ninth machine")
	}
	if err := h.forget(4); err != nil {
		t.Fatal(err)
	}
	finished(t, ends[2])
	until(t, "individual revocation", func() bool { return len(peers[0].view().Desk.Tiles) == 7 })
	if !peers[1].view().Online || peers[2].view().Online || len(h.view().Peers) != 6 {
		t.Fatal("wrong member revoked")
	}
	replacement := addComputer(t, h, stranger)
	if stranger.view().Self != 4 {
		t.Fatal("slot not reused safely")
	}
	h.close()
	finished(t, replacement)
	for _, done := range ends {
		finished(t, done)
	}
}
func TestAnyPlatformCanControlTheOtherOverTLS(t *testing.T) {
	for _, winA := range []bool{false, true} {
		for _, winB := range []bool{false, true} {
			t.Run(fmt.Sprint(winA, "-", winB), func(t *testing.T) {
				a, b := groupComputer(t, winA, "A"), groupComputer(t, winB, "B")
				var clicksA, clicksB atomic.Int32
				count := func(n *atomic.Int32) func([]mouseInput) error {
					return func(s []mouseInput) error {
						for _, v := range s {
							if v.Flags == 2 {
								n.Add(1)
							}
						}
						return nil
					}
				}
				a.inject = count(&clicksA)
				b.inject = count(&clicksB)
				done := addComputer(t, a, b)
				pushRight(t, a)
				a.capture.event(input{button: 1, down: true})
				a.capture.event(input{button: 1})
				until(t, "A controls B", func() bool { return clicksB.Load() == 1 })
				a.capture.event(input{dx: -24})
				until(t, "returned to A", func() bool { return !a.view().Remote && !b.view().Remote })
				e := input{x: 0, y: 300, dx: -20}
				if !b.capture.event(e) {
					t.Fatal("member cannot control manager")
				}
				b.capture.event(input{button: 1, down: true})
				b.capture.event(input{button: 1})
				until(t, "B controls A", func() bool { return clicksA.Load() == 1 })
				a.close()
				finished(t, done)
				if b.view().Remote {
					t.Fatal("manager loss did not restore B")
				}
			})
		}
	}
}
func TestMemberRelayLocalTakeoverAndLostMember(t *testing.T) {
	h := groupComputer(t, false, "Host")
	a := groupComputer(t, true, "A")
	b := groupComputer(t, false, "B")
	var release atomic.Bool
	b.inject = func(s []mouseInput) error {
		for _, v := range s {
			if v.Flags == 4 {
				release.Store(true)
			}
		}
		return nil
	}
	addComputer(t, h, a)
	done := addComputer(t, h, b)
	until(t, "shared layout", func() bool { return len(a.view().Desk.Tiles) == 3 })
	pushRight(t, a)
	a.capture.event(input{button: 1, down: true})
	until(t, "received drag", func() bool { b.mu.Lock(); defer b.mu.Unlock(); return b.dst.buttons == 1 })
	if b.capture.event(input{x: 123, y: 321, dx: 2}) {
		t.Fatal("local mouse blocked")
	}
	until(t, "physical input reclaimed control", func() bool { return release.Load() && !a.view().Remote && !b.view().Remote })
	b.close()
	finished(t, done)
	until(t, "lost member removed", func() bool { return len(a.view().Desk.Tiles) == 2 })
	if !a.view().Online || !h.view().Online {
		t.Fatal("unrelated session stopped")
	}
}
func TestReconnectionRestoresLayoutsForDifferentSets(t *testing.T) {
	h := groupComputer(t, true, "Host")
	a, b := groupComputer(t, false, "A"), groupComputer(t, true, "B")
	addComputer(t, h, a)
	edit := editBoard(h.view().Desk)
	edit.Places[1].Y = 50
	if err := h.changeLayout(edit); err != nil {
		t.Fatal(err)
	}
	done := addComputer(t, h, b)
	edit = editBoard(h.view().Desk)
	edit.Places[1].Y = 74
	if err := h.changeLayout(edit); err != nil {
		t.Fatal(err)
	}
	if err := b.pause(true); err != nil {
		t.Fatal(err)
	}
	finished(t, done)
	until(t, "restore saved pair", func() bool { return a.view().Desk.Tiles[1].Place.Y == 50 })
	if err := b.pause(false); err != nil {
		t.Fatal(err)
	}
	done, _ = startLink(t, h, b)
	until(t, "restore saved trio", func() bool { return b.view().Online && b.view().Desk.Tiles[1].Place.Y == 74 })
	b.close()
	finished(t, done)
}
func TestCancelledInviteKeepsOtherMachinesOnline(t *testing.T) {
	h, a, b := groupComputer(t, false, "H"), groupComputer(t, false, "A"), groupComputer(t, true, "B")
	addComputer(t, h, a)
	done := propose(t, h, b)
	h.cancelPairing()
	finished(t, done)
	if !a.view().Online || !h.view().Online || len(h.view().Peers) != 1 || len(b.view().Peers) != 0 {
		t.Fatal("invite changed the group")
	}
}
func TestPhysicalInputRejectsUninvitedTurn(t *testing.T) {
	a, b := groupComputer(t, true, "A"), groupComputer(t, true, "B")
	done := addComputer(t, a, b)
	b.capture.event(input{x: 400, y: 300, dx: 20})
	pushRight(t, a)
	until(t, "busy screen rejection", func() bool { return !a.view().Remote && !b.view().Remote })
	if !a.view().Online {
		t.Fatal("busy screen disconnected")
	}
	b.close()
	finished(t, done)
}
func TestMemberCannotInjectOutsideAnAuthorizedTurn(t *testing.T) {
	h := groupComputer(t, false, "Desk")
	b := groupComputer(t, false, "Other")
	var num atomic.Int32
	h.inject = func(s []mouseInput) error { num.Add(1); return nil }
	done := addComputer(t, h, b)
	h.mu.Lock()
	rev := h.desk.Revision
	for _, v := range []packet{
		{Type: "pointer", Seq: 1, To: 1, Buttons: 1, Revision: rev},
		{Type: "enter", Seq: 1, To: 1, From: 6, Revision: rev},
		{Type: "enter", Seq: 1, To: 1, Revision: rev - 1},
		{Type: "enter", Seq: 1, To: 1, X: 3000, Revision: rev},
		{Type: "enter", Seq: 1, To: 3, Revision: rev},
	} {
		h.routeLocked(2, v)
	}
	h.mu.Unlock()
	if num.Load() != 0 {
		t.Fatal("unsolicited input reached OS")
	}
	b.close()
	finished(t, done)
}
func TestMonitorChangeReleasesAndReconnects(t *testing.T) {
	h := groupComputer(t, true, "Desk")
	b := groupComputer(t, false, "B")
	done := addComputer(t, h, b)
	pushRight(t, h)
	until(t, "B active", func() bool { return b.view().Remote })
	b.displaysChanged([]monitor{fixtureMonitor("main", 0, 0, 2560, 1440, 600, 338), fixtureMonitor("two", 2560, 0, 1920, 1080, 530, 298)}, true)
	finished(t, done)
	if h.view().Remote || b.view().Remote {
		t.Fatal("cursor trapped")
	}
	done, _ = startLink(t, h, b)
	until(t, "hot plug", func() bool { return len(h.view().Desk.Tiles) == 3 && len(b.view().Desk.Tiles) == 3 })
	b.close()
	finished(t, done)
}

func TestCrossingBetweenMembersInAnEightComputerGroup(t *testing.T) {
	h := groupComputer(t, false, "Desk")
	group := []*station{h}
	for i := 1; i < 8; i++ {
		m := groupComputer(t, i%2 == 1, fmt.Sprintf("Screen%d", i+1))
		addComputer(t, h, m)
		group = append(group, m)
	}
	until(t, "all screens", func() bool {
		for _, n := range group {
			if len(n.view().Desk.Tiles) != 8 {
				return false
			}
		}
		return true
	})
	source := group[0]
	pushRight(t, source)
	for step, i := range []int{1, 2, 3, 4, 5, 6, 7, 6, 5, 4, 3, 2, 1, 0} {
		until(t, fmt.Sprint("visit ", i+1), func() bool {
			for j, n := range group {
				if n.view().Receiving != (i != 0 && j == i) {
					return false
				}
			}
			return source.view().Remote == (i != 0)
		})
		if i == 0 {
			break
		}
		dir := 2000
		if step >= 6 {
			dir = -2000
		}
		if !source.capture.event(input{dx: dir}) {
			t.Fatal("lost the source")
		}
	}
}
func TestLocalButtonHeldDuringLongDragKeepsPriority(t *testing.T) {
	c := capture{}
	c.arm(newPointer(exampleBoard(), 1), newPacketQueue(2), func() {})
	c.event(input{x: 100, y: 100, button: 1, down: true})
	c.mu.Lock()
	c.recent = time.Now().Add(-time.Second)
	c.mu.Unlock()
	if c.claim(packet{Type: "enter", Seq: 1}) {
		t.Fatal("another mouse stole a local drag")
	}
	c.event(input{x: 130, y: 100, button: 1})
	c.mu.Lock()
	c.recent = time.Now().Add(-time.Second)
	c.mu.Unlock()
	if !c.claim(packet{Type: "enter", Seq: 2}) {
		t.Fatal("released button still blocks control")
	}
}
func TestManagerWithoutInputPermissionCannotBlockOtherMembers(t *testing.T) {
	h := groupComputer(t, false, "Desk")
	a, b := groupComputer(t, true, "A"), groupComputer(t, true, "B")
	h.environment(h.local, false)
	addComputer(t, h, a)
	addComputer(t, h, b)
	until(t, "layout", func() bool { return len(a.view().Desk.Tiles) == 3 })
	e := input{x: 0, y: 350, dx: -8}
	for range 3 {
		if a.capture.event(e) {
			t.Fatal("mouse entered a host with no permission")
		}
	}
	pushRight(t, a)
	until(t, "other members still work", func() bool { return b.view().Receiving })
}
func TestHostAndMembersRecoverStoredBoardAfterFullRestart(t *testing.T) {
	h := groupComputer(t, false, "Host")
	b := groupComputer(t, true, "Peer")
	done := addComputer(t, h, b)
	u := editBoard(h.view().Desk)
	u.Places[1].X = -u.Places[1].W
	u.Places[1].Y = 30
	u.Rules.Dwell = 100
	u.Speeds[2] = 105
	if err := h.changeLayout(u); err != nil {
		t.Fatal(err)
	}
	h.close()
	b.close()
	finished(t, done)
	reopen := func(old *station) *station {
		s, err := openStore(old.dir)
		if err != nil {
			t.Fatal(err)
		}
		x := newStation(s, old.platform == "Windows", old.name, old.local)
		x.environment(old.local, true)
		t.Cleanup(x.close)
		return x
	}
	host, member := reopen(h), reopen(b)
	done, _ = startLink(t, host, member)
	until(t, "restored", func() bool { return member.view().Online })
	d := member.view().Desk
	if !member.view().Guest || d.Tiles[1].Speed != 105 || d.Tiles[1].Place.X != -533 || d.Tiles[1].Place.Y != 30 || d.Rules.Dwell != 100 {
		t.Fatal("lost layout or role on restart", d)
	}
	host.close()
	finished(t, done)
}

func TestWindowsRapidReentryInEitherRole(t *testing.T) {
	for _, windowsHost := range []bool{false, true} {
		t.Run(fmt.Sprintf("WindowsHost_%v", windowsHost), func(t *testing.T) {
			mac, win := groupComputer(t, false, "M"), groupComputer(t, true, "W")
			owner, member := mac, win
			if windowsHost {
				owner, member = win, mac
			}
			warp := make(chan point, 4)
			win.capture.cursor = func(hide bool, at point) {
				if !hide {
					warp <- at
				}
			}
			frames := make(chan point, 12)
			mac.inject = func(inputs []mouseInput) error {
				for _, v := range inputs {
					if v.Flags&1 != 0 {
						frames <- v.location(point{}, size{1920, 1080})
					}
				}
				return nil
			}
			next := func(c chan point) point {
				select {
				case pt := <-c:
					return pt
				case <-time.After(time.Second):
					t.Fatal("timeout waiting for action")
					return point{}
				}
			}
			done := addComputer(t, owner, member)
			if !windowsHost {
				edit := editBoard(owner.view().Desk)
				edit.Places[0], edit.Places[1] = edit.Places[1], edit.Places[0]
				if err := owner.changeLayout(edit); err != nil {
					t.Fatal(err)
				}
				until(t, "profile", func() bool { return member.view().Desk.Revision == owner.view().Desk.Revision })
			}
			var s winSource
			move := func(at, prev point) bool { return s.handle(&win.capture, 0x200, at, prev, 0, 0) }
			inside, edge := point{1918, 540}, point{1919, 540}
			mac.capture.event(input{x: 42, y: 24})
			if move(inside, point{1918, 539}) || !move(edge, edge) || next(frames).x != 6 {
				t.Fatal("clipped first contact did not reach Mac")
			}
			home := point{959, 539}
			s.reposition(inside, home, single(size{1920, 1080})[0], right)
			if !move(home, inside) || !move(point{924, 539}, home) {
				t.Fatal("missed return after delayed park notification")
			}
			pos := next(warp)
			if pos.x != 1890 { // 35 个像素中有 6 个用于离开 Mac。
				t.Fatalf("wrong return point %v", pos)
			}
			s.reposition(home, pos, monitor{}, 0)
			if !move(edge, pos) || next(frames).x != 1919 || next(frames).x != 6 {
				t.Fatal("wrong leave / re-entry sequence")
			}
			until(t, "Mac receiving again", func() bool { return mac.view().Receiving && win.view().Remote })
			checkCounts := func(a *station, started, returned, received int) {
				t.Helper()
				var v struct{ Crossings map[string]int }
				if err := json.Unmarshal([]byte(a.dispatch(`{"op":"state"}`)), &v); err != nil {
					t.Fatal(err)
				}
				n := v.Crossings
				if len(n) != 3 || n["started"] != started || n["returned"] != returned || n["received"] != received {
					t.Fatalf("unexpected session counters %v", n)
				}
			}
			checkCounts(win, 2, 1, 0)
			checkCounts(mac, 0, 0, 2)
			owner.close()
			finished(t, done)
		})
	}
}
