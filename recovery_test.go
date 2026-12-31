package main

import (
	"context"
	"errors"
	"net"
	"runtime"
	"syscall"
	"testing"
)

func TestAddressChangeWakesOnlyKnownDisconnectedPeers(t *testing.T) {
	a, b := stations(t)
	pairStations(t, a, b)
	for len(a.wake) > 0 {
		<-a.wake
	}
	data := b.answer(discoveryPrefix + b.id)
	if !a.remember("192.168.1.31", data) {
		t.Fatal("address not seen")
	}
	select {
	case <-a.wake:
	default:
		t.Fatal("changed address left waiting for next full scan")
	}
	if !a.remember("192.168.1.31", data) || len(a.wake) > 0 {
		t.Fatal("same address caused retry loop")
	}
	l, err := a.reserve("192.168.1.31", b.id)
	if err != nil {
		t.Fatal(err)
	}
	a.remember("192.168.1.40", data)
	if len(a.wake) != 0 {
		t.Fatal("interrupted active dial")
	}
	a.finish(l, context.DeadlineExceeded)
	if len(a.wake) != 1 {
		t.Fatal("lost newer address during old attempt")
	}
	if a.view().Peers[0].Device.IP == "192.168.1.40" {
		t.Fatal("saved unverified address")
	}
}

func TestDirectLinkReportsRoundTripAndClearsOnDisconnect(t *testing.T) {
	h := groupComputer(t, false, "Mac")
	pc := groupComputer(t, true, "Windows")
	done := addComputer(t, h, pc)
	until(t, "measured authenticated heartbeats", func() bool {
		return h.view().Latency[2] > 0 && pc.view().Latency[1] > 0
	})
	if h.view().Latency[1] != 0 || pc.view().Latency[2] != 0 {
		t.Fatal("wrong slot")
	}
	if pc.pause(true) != nil {
		t.Fatal("pause")
	}
	finished(t, done)
	if len(h.view().Latency) != 0 || len(pc.view().Latency) != 0 {
		t.Fatal("stale latency")
	}
}
func TestListenerWorkerExitsSignalReopen(t *testing.T) {
	a, _ := stations(t)
	tcp, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	td := listenWorker(tcp, a.serve)
	tcp.Close()
	finished(t, td)
	t.Run("UDP", func(t *testing.T) {
		udp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		// Wine 10 未实现 Go 使用的 UDP WSAIoctl，该环境无法创建 UDP 套接字。
		if runtime.GOOS == "windows" && errors.Is(err, syscall.Errno(10045)) {
			t.Skipf("UDP unavailable: %v", err)
		}
		if err != nil {
			t.Fatal(err)
		}
		ud := listenWorker(udp, a.announce)
		udp.Close()
		finished(t, ud)
	})
}

func TestDeferredReleasesAreRetriedWhenDesktopIsAvailable(t *testing.T) {
	a, _ := keyComputer(t, false, "Mac")
	mouseUp, keyUp := 0, 0
	reject := true
	a.inject = func(seq []mouseInput) error {
		for _, e := range seq {
			if e.Flags == 4 {
				if reject {
					return errFrame
				}
				mouseUp++
			}
		}
		return nil
	}
	a.keyDst.send = func(k keyStroke) error {
		if !k.Down {
			if reject {
				return errFrame
			}
			keyUp++
		}
		return nil
	}
	a.mu.Lock()
	a.armLocked()
	a.dst.buttons = 1
	a.dst.active = true
	if err := a.keyDst.apply(packet{From: 2, Key: keyShift, Down: true}, "Windows", "macOS"); err != nil {
		a.mu.Unlock()
		t.Fatal(err)
	}
	a.releaseLocked()
	a.armLocked()
	a.mu.Unlock()
	reject = false
	a.environment(size{1920, 1080}, true)
	a.environment(size{1920, 1080}, true)
	if mouseUp != 1 || keyUp != 1 {
		t.Fatal("rejected button/key releases were lost or repeated", mouseUp, keyUp)
	}
}
