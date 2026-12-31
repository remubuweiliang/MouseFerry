package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"
	"unsafe"
)

func TestWindowsInputOnlyMovesOnValidFrames(t *testing.T) {
	if unsafe.Sizeof(mouseInput{}) != 40 {
		t.Fatal("INPUT size for x64 / ARM64")
	}
	var events []mouseInput
	dst := target{screen: size{1920, 1080}, send: func(seq []mouseInput) error { events = append(events, seq...); return nil }}
	for _, v := range []packet{{Type: "pointer", Buttons: 1}, {Type: "enter", X: 1920}, {Type: "enter", Y: -1}, {Type: "enter", Buttons: 1}, {Type: "key"}, {Type: "pointer", WheelY: 1 << 24}} {
		if dst.apply(v) == nil {
			t.Fatalf("accepted invalid event %+v", v)
		}
	}
	if len(events) != 0 {
		t.Fatal("injected input before enter")
	}
	for _, v := range []packet{{Type: "enter", X: 1919, Y: 1079}, {Type: "pointer", X: 101, Y: 205, Buttons: 1}, {Type: "pointer", X: 501, Y: 600, Buttons: 1}, {Type: "pointer", X: 501, Y: 600, Buttons: 0, WheelY: -120}, {Type: "leave"}} {
		if err := dst.apply(v); err != nil {
			t.Fatal(err)
		}
	}
	want := []uint32{0x8001, 0x8001, 2, 0x8001, 0x8001, 4, 0x0800, 0x8001}
	if len(events) != len(want) {
		t.Fatalf("events %+v", events)
	}
	for i, e := range events {
		if e.Kind != 0 || e.Flags != want[i] {
			t.Fatalf("input %d: %+v", i, e)
		}
	}
	if events[0].DX != 65518 || events[0].DY != 65505 || int32(events[6].Data) != -120 {
		t.Fatalf("DPI or scroll error %+v", events)
	}
	if dst.apply(packet{Type: "pointer"}) == nil {
		t.Fatal("move after leave")
	}
}

func TestReceiverReleasesEveryHeldButton(t *testing.T) {
	var events []mouseInput
	dst := target{screen: size{800, 600}, send: func(seq []mouseInput) error { events = append(events, seq...); return nil }}
	for _, p := range []packet{{Type: "enter"}, {Type: "pointer", Buttons: 31}} {
		if err := dst.apply(p); err != nil {
			t.Fatal(err)
		}
	}
	events = nil
	dst.release()
	dst.release()
	if len(events) != 5 || events[0].Flags != 4 || events[1].Flags != 16 || events[2].Flags != 64 || events[3].Flags != 256 || events[4].Flags != 256 || events[3].Data != 1 || events[4].Data != 2 {
		t.Fatalf("stuck buttons %+v", events)
	}
}

func TestReceiverReleasesAfterPartialInjection(t *testing.T) {
	var events []mouseInput
	dst := target{screen: size{800, 600}, send: func(seq []mouseInput) error {
		events = append(events, seq...)
		if len(seq) > 1 {
			return io.ErrShortWrite
		}
		return nil
	}}
	if err := dst.apply(packet{Type: "enter"}); err != nil {
		t.Fatal(err)
	}
	if err := dst.apply(packet{Type: "pointer", Buttons: 2}); err == nil {
		t.Fatal("ignored SendInput failure")
	}
	dst.release()
	if events[len(events)-1].Flags != 16 {
		t.Fatal("no right-up after failure")
	}
}

func TestWireBoundaries(t *testing.T) {
	for _, bad := range []string{"{}", strings.Repeat("a", 8192) + "\n", "{\"type\":\"enter\",\"x\":true}\n", "{}{}\n"} {
		if _, err := readPacket(bufio.NewReaderSize(strings.NewReader(bad), 2048)); err == nil {
			t.Fatal("invalid frame")
		}
	}
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(packet{Type: "pointer", X: 52, Buttons: 6, WheelX: -120}); err != nil {
		t.Fatal(err)
	}
	if p, err := readPacket(bufio.NewReader(&buf)); err != nil || p.Type != "pointer" || p.X != 52 || p.Buttons != 6 || p.WheelX != -120 {
		t.Fatalf("valid frame %+v: %v", p, err)
	}
}

func TestStreamTimesOutAndStopsWriter(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	w := newWire(a)
	defer w.Close()
	go io.Copy(io.Discard, b)
	start := time.Now()
	err := w.stream(nil, nil, 120*time.Millisecond)
	if err == nil || time.Since(start) > time.Second {
		t.Fatal("peer failed silently", err)
	}
}

func TestStreamPreservesButtonsAndStopsAtDisconnect(t *testing.T) {
	c, s := net.Pipe()
	a, b := newWire(c), newWire(s)
	defer a.Close()
	defer b.Close()
	out := newPacketQueue(64)
	out.push(packet{Type: "enter"})
	for i := 0; i < 32; i++ {
		out.push(packet{Type: "pointer", Buttons: uint8(i % 2), X: i})
	}
	out.push(packet{Type: "leave"})
	done := make(chan error, 1)
	go func() { done <- a.stream(out, nil, time.Second) }()
	var got []string
	err := b.stream(nil, func(p packet) error {
		if p.Type == "leave" {
			return io.EOF
		}
		if p.Type == "pointer" {
			got = append(got, fmt.Sprintf("%d/%d", p.X, p.Buttons))
		}
		return nil
	}, time.Second)
	if err != io.EOF || len(got) != 32 || got[0] != "0/0" || got[31] != "31/1" {
		t.Fatalf("lost a click %v %v", err, got)
	}
	b.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("sender still active")
	}
}

func TestGracefulReturnParksReceiverCursorAtRightEdge(t *testing.T) {
	var last mouseInput
	dst := target{screen: size{1920, 1080}, send: func(seq []mouseInput) error { last = seq[len(seq)-1]; return nil }}
	for _, p := range []packet{{Type: "enter", X: 10, Y: 100}, {Type: "leave"}} {
		if err := dst.apply(p); err != nil {
			t.Fatal(err)
		}
	}
	if last.Flags != 0x8001 || last.DX != 65518 || last.DY < 30000 || last.DY > 36000 {
		t.Fatalf("second cursor remained on desktop %+v", last)
	}
}

func TestIncompleteOrOutOfBoundsPacketsRejectedWhileActive(t *testing.T) {
	dst := target{screen: size{1920, 1080}, send: func([]mouseInput) error { return nil }}
	if err := dst.apply(packet{Type: "enter"}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []packet{{Type: "enter"}, {Type: "pointer", Buttons: 32}, {Type: "pointer", X: -1}, {Type: "pointer", Y: 1080}, {Type: "pointer", WheelX: 1 << 20}, {Type: "key"}} {
		if err := dst.apply(bad); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}

func TestNoDuplicateClicksWhenMovesCoalesce(t *testing.T) {
	c, s := net.Pipe()
	a, b := newWire(c), newWire(s)
	defer a.Close()
	defer b.Close()
	out := newPacketQueue(520)
	out.push(packet{Type: "enter", X: 1, Y: 1})
	out.push(packet{Type: "pointer", Buttons: 1, X: 1, Y: 1})
	for i := 2; i <= 500; i++ {
		out.push(packet{Type: "pointer", Buttons: 1, X: i, Y: 1})
	}
	out.push(packet{Type: "pointer", Buttons: 1, X: 500, WheelX: 120, WheelY: -240})
	out.push(packet{Type: "pointer", X: 500})
	out.push(packet{Type: "leave"})
	sent := make(chan error, 1)
	go func() { sent <- a.stream(out, nil, 2*time.Second) }()
	var clicks []uint32
	var lastDrag int
	dst := target{screen: size{1920, 1080}, send: func(seq []mouseInput) error {
		for _, event := range seq {
			if event.Flags != 0x8001 {
				clicks = append(clicks, event.Flags)
			}
		}
		return nil
	}}
	err := b.stream(nil, func(p packet) error {
		if p.Buttons == 1 && p.WheelX == 0 {
			lastDrag = p.X
		}
		if err := dst.apply(p); err != nil {
			return err
		}
		if p.Type == "leave" {
			return io.EOF
		}
		return nil
	}, 2*time.Second)
	if err != io.EOF || lastDrag != 500 || fmt.Sprint(clicks) != "[2 2048 4096 4]" {
		t.Fatalf("drag dropped or duplicate click: %d %v %v", lastDrag, clicks, err)
	}
	<-sent
}

// 模拟 Wi-Fi 恢复后到达的一批移动。使用心跳作屏障，确保最后一个事件已经被接收。
func TestStreamSkipsStaleMotionWithoutMovingClicks(t *testing.T) {
	left, right := net.Pipe()
	a, b := newWire(left), newWire(right)
	defer a.Close()
	defer b.Close()
	resume := make(chan struct{})
	result := make(chan error, 1)
	var events []string
	go func() {
		result <- b.stream(nil, func(p packet) error {
			switch p.Type {
			case "enter":
				<-resume
			case "leave":
				return io.EOF
			default:
				events = append(events, fmt.Sprintf("%d:%d:%d", p.X, p.Buttons, p.WheelY))
			}
			return nil
		}, 2*time.Second)
	}()
	send := func(p packet) {
		t.Helper()
		if err := a.write(p); err != nil {
			close(resume)
			<-result
			t.Fatal("receiver stopped reading during stall", err)
		}
	}
	a.SetWriteDeadline(time.Now().Add(time.Second))
	send(packet{Type: "enter"})
	for x := 1; x <= 40; x++ {
		send(packet{Type: "pointer", X: x})
	}
	send(packet{Type: "pointer", X: 41, Buttons: 1})
	for x := 42; x <= 48; x++ {
		send(packet{Type: "pointer", X: x, Buttons: 1})
	}
	send(packet{Type: "key", Key: keyShift, Down: true})
	send(packet{Type: "pointer", X: 49})
	send(packet{Type: "pointer", X: 50})
	send(packet{Type: "pointer", X: 51, WheelY: 120})
	send(packet{Type: "pointer", X: 52, Seq: 1})
	send(packet{Type: "pointer", X: 53, Seq: 2})
	send(packet{Type: "leave"})
	send(packet{Type: "alive"})
	close(resume)
	if err := <-result; err != io.EOF {
		t.Fatal(err)
	}
	if fmt.Sprint(events) != "[40:0:0 41:1:0 48:1:0 0:0:0 49:0:0 50:0:0 51:0:120 52:0:0 53:0:0]" {
		t.Fatalf("stale movement or changed click sequence %v", events)
	}
}
