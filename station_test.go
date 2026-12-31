package main

import (
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

func stations(t *testing.T) (*station, *station) {
	t.Helper()
	a := newStation(testStore(t), false, "Mac mini", size{1201, 801})
	b := newStation(testStore(t), true, "Office PC", size{1921, 1081})
	a.environment(size{1201, 801}, true)
	b.inject = func([]mouseInput) error { return nil }
	t.Cleanup(func() { a.close(); b.close() })
	return a, b
}

func startLink(t *testing.T, a, b *station) (<-chan struct{}, net.Conn) {
	t.Helper()
	client, server := net.Pipe()
	t.Cleanup(func() { client.Close(); server.Close() })
	done := make(chan struct{})
	var l *link
	var err error
	if b.view().Pairing {
		l, err = a.reservePair("192.168.1.11", b.id)
	} else {
		l, err = a.reserve("192.168.1.11", b.id)
	}
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); b.accept(server, "192.168.1.12") }()
		go func() { defer wg.Done(); a.connect(client, l) }()
		wg.Wait()
		close(done)
	}()
	return done, server
}

func until(t *testing.T, what string, pred func() bool) {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
		if pred() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s", what)
}
func finished(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(3 * time.Second):
		t.Fatal("connection did not close")
	}
}
func propose(t *testing.T, a, b *station) <-chan struct{} {
	t.Helper()
	if err := b.openPairing(); err != nil {
		t.Fatal(err)
	}
	done, _ := startLink(t, a, b)
	until(t, "pair code", func() bool { return a.view().Stage == "enter" && b.view().Stage == "show" })
	return done
}
func pairStations(t *testing.T, a, b *station) {
	t.Helper()
	done := propose(t, a, b)
	if a.view().Code != "" || len(b.view().Code) != 8 {
		t.Fatal("code must only be shown on invited computer initially")
	}
	if err := a.verify(a.view().Ticket, b.view().Code); err != nil {
		t.Fatal(err)
	}
	until(t, "approval", func() bool { return b.view().Stage == "approve" && a.view().Stage == "compare" })
	if a.view().Code != b.view().Code || len(a.view().Peers) != 0 || len(b.view().Peers) != 0 || b.view().Online {
		t.Fatal("trusted before local approval")
	}
	if err := b.approve(b.view().Ticket); err != nil {
		t.Fatal(err)
	}
	finished(t, done)
	if len(a.view().Peers) != 1 || len(b.view().Peers) != 1 || a.view().Peers[0].Device.ID != b.id || b.view().Peers[0].Device.ID != a.id {
		t.Fatal("missing trust", a.view(), b.view())
	}
}

func TestPairingIsOptInAndBothSidesMustApprove(t *testing.T) {
	a, b := stations(t)
	done, _ := startLink(t, a, b)
	finished(t, done)
	if len(a.view().Peers) != 0 || len(b.view().Peers) != 0 || b.view().Code != "" {
		t.Fatal("unsolicited pairing")
	}
	pairStations(t, a, b)
	if err := b.openPairing(); err == nil {
		t.Fatal("overwrote pairing without forgetting")
	}
	if err := b.forget(1); err != nil || len(b.view().Peers) != 0 {
		t.Fatal("forget", err)
	}
	done, _ = startLink(t, a, b)
	finished(t, done)
	if a.view().Online || b.view().Online {
		t.Fatal("revoked computer reconnected")
	}
}

func TestRejectWrongCodeStaleApprovalAndCancellation(t *testing.T) {
	a, b := stations(t)
	done := propose(t, a, b)
	if err := b.approve(b.view().Ticket); err == nil {
		t.Fatal("premature approval")
	}
	v := a.view()
	bad := "00000000"
	if b.view().Code == bad {
		bad = "11111111"
	}
	for range 3 {
		if err := a.verify(v.Ticket, bad); err == nil {
			t.Fatal("accepted wrong code")
		}
	}
	finished(t, done)
	if len(a.view().Peers) != 0 || len(b.view().Peers) != 0 {
		t.Fatal("trusted after wrong code")
	}
	done = propose(t, a, b)
	if a.verify(v.Ticket, b.view().Code) == nil {
		t.Fatal("stale ticket")
	}
	if err := a.verify(a.view().Ticket, b.view().Code); err != nil {
		t.Fatal(err)
	}
	until(t, "pending approval", func() bool { return b.view().Stage == "approve" })
	if b.approve("stale") == nil {
		t.Fatal("stale approval accepted")
	}
	b.cancelPairing()
	finished(t, done)
	if len(a.view().Peers) != 0 || len(b.view().Peers) != 0 || b.view().Code != "" {
		t.Fatal("paired despite refusal")
	}
}

func TestRealTLSMouseSessionAndNetworkFailure(t *testing.T) {
	a, b := stations(t)
	pairStations(t, a, b)
	var mu sync.Mutex
	var got []string
	record := func(s string) { mu.Lock(); defer mu.Unlock(); got = append(got, s) }
	a.capture.cursor = func(hidden bool, _ point) { record(fmt.Sprint("hidden=", hidden)) }
	b.inject = func(seq []mouseInput) error {
		for _, v := range seq {
			record(fmt.Sprintf("flag=%x", v.Flags))
		}
		return nil
	}
	events := func() string { mu.Lock(); defer mu.Unlock(); return strings.Join(got, ",") }
	done, wire := startLink(t, a, b)
	until(t, "ready", func() bool { return a.view().Online && b.view().Online })
	push := input{x: 1200, y: 400, dx: 8}
	if !a.capture.event(push) {
		t.Fatal("cannot cross")
	}
	if !a.capture.event(input{button: 1, down: true}) {
		t.Fatal("did not capture click")
	}
	until(t, "button down", func() bool { return strings.Contains(events(), "flag=2") })
	if !a.view().Remote || !b.view().Remote {
		t.Fatal("UI did not reflect remote mouse")
	}
	wire.Close()
	finished(t, done)
	s := events()
	for _, key := range []string{"hidden=true", "flag=8001", "flag=2", "flag=4", "hidden=false"} {
		if !strings.Contains(s, key) {
			t.Fatalf("lost %s on disconnect: %v", key, s)
		}
	}
	if a.view().Remote || a.view().Online || a.capture.event(push) {
		t.Fatal("still captured after link loss")
	}
	if len(a.view().Peers) == 0 || len(b.view().Peers) == 0 {
		t.Fatal("lost trusted peer")
	}
	// 模拟重新连上，按下暂停必须同时释放控制权并阻止新连接。
	done, _ = startLink(t, a, b)
	until(t, "reconnect", func() bool { return a.view().Online })
	if err := a.pause(true); err != nil {
		t.Fatal(err)
	}
	finished(t, done)
	if _, err := a.reserve("192.168.1.11", b.id); err == nil {
		t.Fatal("paused controller connected")
	}
}

func TestImmediateReconnectOnlyAfterUnexpectedLoss(t *testing.T) {
	a, b := stations(t)
	pairStations(t, a, b)
	done, wire := startLink(t, a, b)
	until(t, "ready", func() bool { return a.view().Online && b.view().Online })
	for _, s := range []*station{a, b} {
		select {
		case <-s.wake:
		default:
		}
	}
	wire.Close()
	finished(t, done)
	select {
	case <-a.wake:
	default:
		t.Fatal("manager is waiting for the next periodic scan after a broken connection")
	}
	select {
	case <-b.wake:
		t.Fatal("member should not initiate reconnects")
	default:
	}
	l, err := a.reserve("192.168.1.11", b.id)
	if err != nil {
		t.Fatal(err)
	}
	a.finish(l, net.ErrClosed)
	select {
	case <-a.wake:
		t.Fatal("an unsuccessful retry must wait for the normal scan interval")
	default:
	}
}

func TestBusyQueueFailsOpen(t *testing.T) {
	c := capture{}
	cancelled := false
	var hidden bool
	c.cursor = func(h bool, _ point) { hidden = h }
	c.arm(newPointer(exampleBoard(), 1), make(chan packet, 1), func() { cancelled = true })
	push := input{x: 2559, y: 106, dx: 10}
	if !c.event(push) || !hidden {
		t.Fatal("failed to engage")
	}
	c.event(input{button: 1, down: true})
	if !cancelled || hidden || c.event(push) {
		t.Fatal("backpressure trapped local mouse")
	}
}

func TestQuitWaitsForReleaseOfRemoteDrag(t *testing.T) {
	a, b := stations(t)
	pairStations(t, a, b)
	pressed := make(chan struct{})
	released := make(chan struct{})
	a.capture.cursor = func(bool, point) {}
	b.inject = func(events []mouseInput) error {
		for _, e := range events {
			switch e.Flags {
			case 2:
				close(pressed)
			case 4:
				time.Sleep(15 * time.Millisecond)
				close(released)
			}
		}
		return nil
	}
	done, _ := startLink(t, a, b)
	until(t, "connect", func() bool { return a.view().Online })
	push := input{x: 1200, y: 400, dx: 12}
	if !a.capture.event(push) {
		t.Fatal("unable to enter")
	}
	a.capture.event(input{button: 1, down: true})
	finished(t, pressed)
	b.close()
	select {
	case <-released:
	default:
		t.Error("application exited before sending button-up")
	}
	finished(t, done)
}

func TestForgetAndSuspendAreImmediateDuringPairing(t *testing.T) {
	a, b := stations(t)
	done := propose(t, a, b)
	b.suspend(1, true)
	finished(t, done)
	if b.view().Pairing || len(b.view().Peers) != 0 || b.view().Code != "" {
		t.Fatal("pairing still pending after lock")
	}
	b.suspend(1, false)
	if b.view().Pairing {
		t.Fatal("resumed unsolicited pairing")
	}
}

func TestScalingPersistsAndMemberCannotChangeGroupLayout(t *testing.T) {
	a, b := stations(t)
	pairStations(t, a, b)
	done, _ := startLink(t, a, b)
	until(t, "online", func() bool { return a.view().Online && b.view().Online })
	v := a.view()
	u := editBoard(v.Desk)
	u.Places[1].X = 0
	u.Places[1].Y = u.Places[0].H
	u.Speeds[2] = 175
	if b.changeLayout(u) == nil {
		t.Fatal("member changed group layout")
	}
	if err := a.changeLayout(u); err != nil {
		t.Fatal(err)
	}
	a.capture.cursor = func(bool, point) {}
	push := input{x: 450, y: 800, dy: 10}
	if !a.capture.event(push) {
		t.Fatal("ignored bottom layout")
	}
	if err := a.changeLayout(editBoard(a.view().Desk)); err == nil {
		t.Fatal("moved seam while sharing")
	}
	if err := a.forget(2); err != nil {
		t.Fatal(err)
	}
	finished(t, done)
	if a.capture.event(push) || len(a.view().Peers) != 0 || a.view().Remote {
		t.Fatal("control not revoked")
	}
}

func TestTrustedManualAddressStillRequiresPinnedPeer(t *testing.T) {
	a, b := stations(t)
	pairStations(t, a, b)
	other := testStore(t)
	if _, err := a.reserve("192.168.1.15", other.id); err == nil {
		t.Fatal("trusted someone with another key")
	}
	l, err := a.reserve("192.168.1.15", "")
	if err != nil {
		t.Fatal(err)
	}
	if l.expected != b.id || l.protocol != controlProtocol || a.view().Peers[0].Device.IP != "192.168.1.11" {
		t.Fatal("manual address bypassed pairing or overwrote verified address")
	}
	a.finish(l, nil)
}
func TestPairingDeadlineCannotBeReused(t *testing.T) {
	a, b := stations(t)
	done := propose(t, a, b)
	v := a.view()
	a.mu.Lock()
	a.active.deadline = time.Now().Add(-time.Second)
	a.mu.Unlock()
	if a.verify(v.Ticket, b.view().Code) == nil {
		t.Fatal("accepted expired pairing code")
	}
	a.cancelPairing()
	finished(t, done)
	if len(a.view().Peers) != 0 || len(b.view().Peers) != 0 {
		t.Fatal("expired session was trusted")
	}
}

func TestSameNameMacCannotTakeOverPairingOrControl(t *testing.T) {
	mac, pc := stations(t)
	other := newStation(testStore(t), false, mac.name, mac.local)
	t.Cleanup(other.close)
	first := propose(t, mac, pc)
	shown := pc.view()
	// 两个请求刻意使用相同的主机名和来源地址。
	second, _ := startLink(t, other, pc)
	finished(t, second)
	if v := pc.view(); v.Ticket != shown.Ticket || v.Code != shown.Code || v.Stage != "show" || len(other.view().Peers) > 0 {
		t.Fatal("second request displaced the current pairing")
	}
	if err := mac.verify(mac.view().Ticket, shown.Code); err != nil {
		t.Fatal(err)
	}
	until(t, "approval", func() bool { return pc.view().Stage == "approve" })
	if err := pc.approve(shown.Ticket); err != nil {
		t.Fatal(err)
	}
	finished(t, first)
	if v := pc.view(); len(v.Peers) != 1 || v.Peers[0].Device.ID != mac.id {
		t.Fatal("approved the wrong Mac")
	}
	// 即使另一台机器记住了同一台 PC，它也没有被接收端授权。
	other.Trusted = mac.view().Peers
	denied, _ := startLink(t, other, pc)
	finished(t, denied)
	if pc.view().Online || other.view().Online {
		t.Fatal("wrong Mac was allowed to control the PC")
	}
	valid, _ := startLink(t, mac, pc)
	until(t, "original device", func() bool { return mac.view().Online && pc.view().Online })
	pc.close()
	finished(t, valid)
}
