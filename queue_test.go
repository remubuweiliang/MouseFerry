package main

import "testing"

func TestBackpressurePreservesEdgesAndLatestPosition(t *testing.T) {
	q := newPacketQueue(16)
	push := func(p packet) {
		t.Helper()
		if !q.push(p) {
			t.Fatal("a slow writer disconnected the mouse")
		}
	}
	push(packet{Type: "enter", To: 2})
	for i := 1; i <= 10000; i++ {
		push(packet{Type: "pointer", To: 2, X: i})
	}
	push(packet{Type: "pointer", To: 2, X: 10001, Buttons: 1})
	for i := 10002; i <= 20000; i++ {
		push(packet{Type: "pointer", To: 2, X: i, Buttons: 1})
	}
	push(packet{Type: "pointer", To: 2, X: 20001, Buttons: 1, WheelY: 120})
	push(packet{Type: "pointer", To: 2, X: 20002})
	push(packet{Type: "leave", To: 2})
	push(packet{Type: "enter", To: 3})
	push(packet{Type: "pointer", To: 3, X: 20})
	var got []int
	for q.size > 0 {
		select {
		case <-q.ready:
		default:
			t.Fatal("consumer missed wake")
		}
		p := q.pop()
		if p.Type == "pointer" {
			got = append(got, p.X)
		}
	}
	if len(got) > 10 {
		t.Fatal("retained stale movement", got)
	}
	for _, x := range []int{1, 10000, 10001, 10002, 20000, 20001, 20002, 20} {
		for len(got) > 0 && got[0] != x {
			got = got[1:]
		}
		if len(got) == 0 {
			t.Fatal("lost input or reordered event", x)
		}
		got = got[1:]
	}
	select {
	case <-q.ready:
		t.Fatal("queue ready when empty")
	default:
	}
}

func TestBoundedQueueNeverDropsDistinctEvents(t *testing.T) {
	q := newPacketQueue(2)
	for i := 0; i < 1000; i++ {
		if !q.push(packet{Type: "key", Seq: uint64(i)}) || !q.push(packet{Type: "leave"}) || q.push(packet{Type: "pointer"}) {
			t.Fatal("silently lost an ordered event")
		}
		<-q.ready
		if q.pop().Seq != uint64(i) {
			t.Fatal("queue lost order")
		}
		<-q.ready
		if q.pop().Type != "leave" {
			t.Fatal("queue lost leave")
		}
	}
}

func takeTest(q *packetQueue) packet { <-q.ready; return q.pop() }
