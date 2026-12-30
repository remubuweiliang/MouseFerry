package main

import (
	"context"
	"encoding/json"
	"net"
	"net/netip"
	"testing"
	"time"
)

func TestDirectedBroadcastAndLANFilter(t *testing.T) {
	bands := []netip.Prefix{netip.MustParsePrefix("192.168.12.8/23"), netip.MustParsePrefix("10.8.4.173/28")}
	if broadcast(bands[0]).String() != "192.168.13.255" || broadcast(bands[1]).String() != "10.8.4.175" {
		t.Fatal("bad broadcast address")
	}
	for _, ip := range []string{"127.0.0.1", "192.168.12.8", "10.8.4.175", "192.168.12.0", "1.1.1.1", "10.7.4.2", "172.16.0.3", "192.168.1.25:443", "example.com", "::1", "169.254.0.1", "10.8.4.160"} {
		if onLAN(ip, bands) {
			t.Errorf("allowed %s", ip)
		}
	}
	for _, ip := range []string{"192.168.13.3", "10.8.4.161"} {
		if !onLAN(ip, bands) {
			t.Errorf("rejected %s", ip)
		}
	}
}

func TestDiscoveryIsScopedAndDoesNotTrustAddressesInData(t *testing.T) {
	a, b := stations(t)
	other := testStore(t)
	if b.answer("MouseFerry/2 ?") != nil {
		t.Fatal("announced an idle PC")
	}
	if err := b.openPairing(); err != nil {
		t.Fatal(err)
	}
	data := b.answer("MouseFerry/2 ?")
	if data == nil || b.answer("nonsense") != nil || b.answer("MouseFerry/2 "+other.id) != nil {
		t.Fatal("unsolicited discovery response")
	}
	if !a.remember("192.168.1.11", data) || len(a.view().Devices) != 1 {
		t.Fatal("discovery")
	}
	spoof, _ := json.Marshal(device{ID: b.id, IP: "10.111.1.3", Name: "Desk\nPC"})
	if !a.remember("192.168.1.12", spoof) {
		t.Fatal("missing device")
	}
	devices := a.view().Devices
	if len(devices) != 1 || devices[0].IP != "192.168.1.12" || devices[0].Name != "DeskPC" {
		t.Fatalf("spoofed address: %v", devices)
	}
	if a.remember("192.168.1.13", []byte(`{"id":"abc"}`)) {
		t.Fatal("short identity")
	}
	pairStations(t, a, b)
	if b.answer("MouseFerry/2 ?") != nil || b.answer("MouseFerry/2 "+other.id) != nil || b.answer("MouseFerry/2 "+b.id) == nil {
		t.Fatal("trusted peer not isolated")
	}
	if !a.remember("192.168.1.26", []byte(`{"id":"`+other.id+`","name":"Office PC"}`)) || a.view().Peers[0].Device.ID != b.id {
		t.Fatal("accepted other device as reconnect target")
	}
	if err := b.pause(true); err != nil || b.answer("MouseFerry/2 "+b.id) != nil {
		t.Fatal("paused discovery", err)
	}
}
func TestLoopbackPairAndReconnectOnRealSockets(t *testing.T) {
	a, b := stations(t)
	tcp, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close()
	if err := b.openPairing(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	for phase := range 2 {
		l, err := a.reserve("127.0.0.1", b.id)
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() { defer close(done); a.dial(ctx, l, tcp.Addr().String()) }()
		tcp.(*net.TCPListener).SetDeadline(time.Now().Add(2 * time.Second))
		raw, err := tcp.Accept()
		if err != nil {
			t.Fatal(err)
		}
		ended := make(chan struct{})
		go func() { defer close(ended); b.accept(raw, "127.0.0.1") }()
		if phase == 0 {
			until(t, "code", func() bool { return a.view().Stage == "enter" && b.view().Stage == "show" })
			if err := a.verify(a.view().Ticket, b.view().Code); err != nil {
				t.Fatal(err)
			}
			until(t, "confirm", func() bool { return b.view().Stage == "approve" })
			if err := b.approve(b.view().Ticket); err != nil {
				t.Fatal(err)
			}
		} else {
			until(t, "connected", func() bool { return a.view().Online && b.view().Online })
			b.close()
		}
		finished(t, done)
		finished(t, ended)
	}
}
