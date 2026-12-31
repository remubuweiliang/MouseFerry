//go:build soak

package main

import (
	"fmt"
	"net"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// 在临时身份之间建立真实回环 TCP/TLS 连接。只测试输入回调，不触发桌面事件或局域网发现。
func loopbackSession(t *testing.T, host, member *station) <-chan struct{} {
	t.Helper()
	return connectLoopback(t, host, member, nil)
}

// 只在测试连接上推迟写入或模拟单向静默中断。正常的握手、心跳、超时和输入处理不变。
type testUplink struct {
	net.Conn
	delay atomic.Int64
	drop  atomic.Bool
}

func (c *testUplink) Write(data []byte) (int, error) {
	if c.drop.Load() {
		return len(data), nil
	}
	time.Sleep(time.Duration(c.delay.Load()))
	return c.Conn.Write(data)
}

func connectLoopback(t *testing.T, host, member *station, uplink *testUplink) <-chan struct{} {
	t.Helper()
	tcp, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close()
	client, err := net.DialTimeout("tcp4", tcp.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	server, err := tcp.Accept()
	if err != nil {
		client.Close()
		t.Fatal(err)
	}
	l, err := host.reserve("127.0.0.1", member.id)
	if err != nil {
		client.Close()
		server.Close()
		t.Fatal(err)
	}
	if uplink != nil {
		uplink.Conn, client = client, uplink
	}
	done := make(chan struct{})
	go func() {
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); member.accept(server, "127.0.0.1") }()
		go func() { defer wg.Done(); host.connect(client, l) }()
		wg.Wait()
		close(done)
	}()
	until(t, "loopback desktop", func() bool { return member.view().Online })
	return done
}

func TestSlowLinkAndSilentDisconnect(t *testing.T) {
	host, _ := keyComputer(t, false, "Mac")
	pc, keys := keyComputer(t, true, "PC")
	var downs, ups, wheels atomic.Int32
	pc.inject = func(seq []mouseInput) error {
		for _, m := range seq {
			switch m.Flags {
			case 2:
				downs.Add(1)
			case 4:
				ups.Add(1)
			case 0x800:
				wheels.Add(1)
			}
		}
		return nil
	}
	pairMember(t, host, pc)
	var path testUplink
	done := connectLoopback(t, host, pc, &path)
	approveKeys(t, host, pc)
	approveKeys(t, pc, host)
	ready := func() bool { return host.view().Keyboard.Mask == 2 && pc.view().Keyboard.Mask == 1 }
	until(t, "mutual keyboard", ready)
	path.delay.Store(int64(80 * time.Millisecond))
	until(t, "measured slowdown", func() bool { return host.view().Latency[2] >= 80 })
	pushRight(t, host)
	expectFocus(t, pc, 2)
	host.capture.event(input{button: 1, down: true})
	for j := 0; j < 16384; j++ {
		host.capture.event(input{dx: 1 - 2*(j%2)})
	}
	host.capture.event(input{button: 1})
	host.capture.event(input{wheelY: 120})
	until(t, "drag and wheel", func() bool { return wheels.Load() == 1 })
	if downs.Load() != 1 || ups.Load() != 1 || !pc.view().Receiving {
		t.Fatal("lost input on slow link")
	}
	path.delay.Store(0)
	host.capture.event(input{button: 1, down: true})
	host.capture.key(keyShift, true)
	expectKey(t, keys, keyShift, true)
	until(t, "second drag", func() bool { return downs.Load() == 2 })
	start := time.Now()
	path.drop.Store(true)
	finished(t, done)
	expectKey(t, keys, keyShift, false)
	if ups.Load() != 2 || host.view().Remote || pc.view().Remote || host.view().Health[2].Interruptions != 1 {
		t.Fatal("stuck button, pointer or interruption count after timeout")
	}
	t.Logf("held mouse and modifier released after %s of one-way silence", time.Since(start).Round(time.Millisecond))
	host.capture.key(keyShift, false)
	done = loopbackSession(t, host, pc)
	until(t, "revalidated grants", ready)
	pushRight(t, host)
	expectFocus(t, pc, 2)
	typeTestKey(t, host, keyC)
	expectKey(t, keys, keyC, true)
	expectKey(t, keys, keyC, false)
	if downs.Load() != 2 || ups.Load() != 2 || wheels.Load() != 1 {
		t.Fatal("input replay on reconnect")
	}
	host.close()
	finished(t, done)
}

func TestLongSession(t *testing.T) {
	length := os.Getenv("MF_SOAK_DURATION")
	if length == "" {
		length = "1m"
	}
	duration, err := time.ParseDuration(length)
	if err != nil || duration <= 0 {
		t.Fatal("set MF_SOAK_DURATION to a positive duration, e.g. 1h")
	}
	for _, n := range []int{2, 8} {
		t.Run(fmt.Sprintf("%d_devices", n), func(t *testing.T) {
			soakDesktop(t, n, duration)
		})
	}
}

func soakDesktop(t *testing.T, n int, duration time.Duration) {
	mac, macKeys := keyComputer(t, false, "Mac")
	pc, pcKeys := keyComputer(t, true, "PC")
	mac.displaysChanged([]monitor{windowsDesk().Tiles[0].Monitor}, true)
	pc.displaysChanged([]monitor{windowsDesk().Tiles[1].Monitor}, true)
	var clicks, scrolls atomic.Int64
	mac.inject = func(seq []mouseInput) error {
		for _, m := range seq {
			switch m.Flags {
			case 4:
				clicks.Add(1)
			case 0x800:
				scrolls.Add(1)
			}
		}
		return nil
	}
	members := []*station{pc}
	for i := 2; i < n; i++ {
		a, _ := keyComputer(t, i%2 == 0, fmt.Sprintf("member-%d", i))
		members = append(members, a)
	}
	ends := make([]<-chan struct{}, len(members))
	for i, m := range members {
		pairMember(t, mac, m)
		ends[i] = loopbackSession(t, mac, m)
	}
	edit := editBoard(mac.view().Desk)
	edit.Places[0].X = 346
	edit.Places[1].X = 0
	edit.Places[1].Y = 73
	edit.Rules.FullEdge = true
	if err := mac.changeLayout(edit); err != nil {
		t.Fatal(err)
	}
	until(t, "shared layout", func() bool { return pc.view().Desk.Revision == mac.view().Desk.Revision })
	approveKeys(t, mac, pc)
	approveKeys(t, pc, mac)
	ready := func() bool { return pc.view().Keyboard.Mask == 1 && mac.view().Keyboard.Mask == 2 }
	until(t, "grants", ready)
	start := time.Now()
	tick := time.NewTicker(min(2*time.Second, duration/75+time.Nanosecond))
	defer tick.Stop()
	workers := runtime.NumGoroutine()
	cycles, drops, extra := 0, 0, 0
	for time.Since(start) < duration {
		<-tick.C
		cycles++
		localPointer(pc)
		expectFocus(t, mac, 2)
		mac.capture.key(keyCommand, true)
		typeTestKey(t, mac, keyC)
		mac.capture.key(keyCommand, false)
		expectKey(t, pcKeys, keyCtrl, true)
		expectKey(t, pcKeys, keyC, true)
		expectKey(t, pcKeys, keyC, false)
		expectKey(t, pcKeys, keyCtrl, false)
		if !pc.capture.event(input{x: 1919, y: 8 + cycles*37%1064, dx: 1, knownStart: true}) {
			t.Fatal("missed edge", cycles)
		}
		expectFocus(t, pc, 1)
		pc.capture.key(keyShift, true)
		expectKey(t, macKeys, keyShift, true)
		pc.capture.event(input{button: 1, down: true})
		for j := 0; j < 256; j++ {
			pc.capture.event(input{dx: 1 - 2*(j%2)})
		}
		pc.capture.event(input{button: 1})
		pc.capture.event(input{wheelY: 120})
		until(t, "delivery", func() bool { return clicks.Load() == int64(cycles) && scrolls.Load() == int64(cycles) })
		if cycles%60 == 0 {
			pc.suspend(1, true)
			pc.keyboardReady(false)
			finished(t, ends[0])
			expectKey(t, macKeys, keyShift, false)
			if pc.view().Remote || mac.view().Remote {
				t.Fatal("stuck after disconnect")
			}
			pc.capture.key(keyShift, false)
			pc.suspend(1, false)
			ends[0] = loopbackSession(t, mac, pc)
			pc.keyboardReady(true)
			until(t, "restored", ready)
			drops++
		} else {
			pc.capture.event(input{dx: -40})
			expectFocus(t, pc, 2)
			expectFocus(t, mac, 2)
			expectKey(t, macKeys, keyShift, false)
			if !pc.capture.key(keyShift, false) {
				t.Fatal("stray release")
			}
		}
		view := mac.view()
		if len(view.Desk.Tiles) != n || view.Desk.FullEdgeReady != (n == 2) || view.Health[2].Interruptions != uint64(drops) {
			t.Fatal("unexpected reconnect or permissions", cycles)
		}
		for _, m := range members[1:] {
			if v := m.view(); !v.Online || v.Keyboard.Enabled {
				t.Fatal("other member changed")
			}
		}
		// 两台时反向穿越较高屏幕上方的非重叠区域。八台时其余成员依次经管理机互控。
		if cycles%3 == 1 {
			from, to, hit := mac, pc, input{x: 0, y: 80, dx: -5, knownStart: true}
			if n == 8 {
				i := 1 + extra%6
				j := i + 1
				hit = input{x: 1919, y: 540, dx: 5, knownStart: true}
				if j == len(members) {
					j, hit.x, hit.dx = i-1, 0, -5
				}
				from, to = members[i], members[j]
			}
			if !from.capture.event(hit) {
				t.Fatal("alternate source missed", cycles)
			}
			until(t, "alternate destination", func() bool { return to.view().Receiving })
			from.capture.event(input{dx: -hit.dx * 14, dy: 5})
			until(t, "alternate return", func() bool { return !from.view().Remote && !to.view().Remote })
			extra++
		}
		if cycles == 1 || cycles%450 == 0 || time.Since(start) >= duration {
			runtime.GC()
			var mem runtime.MemStats
			runtime.ReadMemStats(&mem)
			t.Logf("elapsed=%s cycles=%d motions=%d reconnections=%d alternate=%d workers=%d/%d heapKiB=%d", time.Since(start).Round(time.Second), cycles, cycles*256, drops, extra, runtime.NumGoroutine(), workers, mem.HeapAlloc/1024)
			if runtime.NumGoroutine() > workers+20 {
				t.Fatal("accumulating workers")
			}
		}
	}
	mac.close()
	for _, ch := range ends {
		finished(t, ch)
	}
}
