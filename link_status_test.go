package main

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestHealthWindowHasNoStaleSamplesOrSharedStorage(t *testing.T) {
	var hist roundTrips
	hist.add(0)
	if got := hist.values(); len(got) != 0 {
		t.Fatal("no peer data yet", got)
	}
	for ms := 1; ms <= 40; ms++ {
		hist.add(ms)
	}
	v := hist.values()
	if len(v) != 30 || v[0] != 11 || v[29] != 40 {
		t.Fatal(v)
	}
	hist.add(0)
	hist.add(3)
	last := hist.values()
	if v[0] != 11 || v[29] != 40 || last[28] != 0 || last[29] != 3 {
		t.Fatal("missed heartbeat or changed old copy", v, last)
	}
}

func TestPeerHealthOnlyDescribesDirectSessions(t *testing.T) {
	host := groupComputer(t, true, "Desk")
	a, b := groupComputer(t, false, "Mac"), groupComputer(t, false, "Mac")
	done := addComputer(t, host, a)
	addComputer(t, host, b)
	until(t, "sample from both directions", func() bool {
		return len(host.view().Health[2].Samples) > 0 && len(host.view().Health[3].Samples) > 0 && len(a.view().Health[1].Samples) > 0
	})
	p := a.view().Health
	if len(p) != 1 || p[1].Version != buildVersion || p[1].Interruptions != 0 || len(p[3].Samples) != 0 {
		t.Errorf("non-direct info %#v", p)
	}
	a.pause(true)
	finished(t, done)
	v := host.view().Health
	if len(v[2].Samples) != 0 || v[2].Version != "" || v[2].Interruptions != 1 || v[3].Interruptions != 0 || a.view().Health[1].Interruptions != 0 {
		t.Fatalf("offline %+v", v)
	}
	a.pause(false)
	restarted, _ := startLink(t, host, a)
	until(t, "reconnected", func() bool { return a.view().Online })
	if host.view().Health[2].Interruptions != 1 {
		t.Fatal("lost session count")
	}
	if err := host.forget(2); err != nil {
		t.Fatal(err)
	}
	finished(t, restarted)
	c := groupComputer(t, false, "replacement")
	addComputer(t, host, c)
	if host.view().Health[2].Interruptions != 0 {
		t.Fatal("inherited prior computer's data")
	}
}

func TestPairedVersionIsOptionalAndBounded(t *testing.T) {
	for _, s := range []string{"dev", "0.5.0", "1.2.3-beta.4", "1.23.456+test"} {
		if peerVersion(s) != s {
			t.Fatalf("version removed %q", s)
		}
	}
	for _, s := range []string{"<tag>", "v\n0.5.0", "~~~", "0.5.0-012345678901234567890123456789"} {
		if peerVersion(s) != "" {
			t.Fatal("unsafe or overlong label", s)
		}
	}
	h, g := stations(t)
	done := propose(t, h, g)
	v, _ := json.Marshal(g.view())
	var offer struct {
		Health map[int]linkHealth `json:"health"`
	}
	if json.Unmarshal(v, &offer) != nil || len(offer.Health) != 0 {
		t.Fatal("untrusted session got peer stats")
	}
	h.cancelPairing()
	finished(t, done)
}

func TestBroadDiscoveryNeedsExplicitRequest(t *testing.T) {
	a, _ := stations(t)
	if a.takeScanLocked() {
		t.Fatal("broadcast at startup")
	}
	a.dispatch(`{"op":"refresh"}`)
	if !a.takeScanLocked() || a.takeScanLocked() {
		t.Fatal("did not consume one request")
	}
	a.dispatch(`{"op":"refresh"}`)
	if a.takeScanLocked() {
		t.Fatal("overlapping discovery")
	}
	a.lastScan = time.Now().Add(-time.Second)
	a.dispatch(`{"op":"refresh"}`)
	if !a.takeScanLocked() {
		t.Fatal("refresh did not recover")
	}
	a.lastScan = time.Time{}
	a.requestScan()
	a.pause(true)
	a.dispatch(`{"op":"refresh"}`)
	if a.takeScanLocked() {
		t.Fatal("discovery request survived pause")
	}
	a.pause(false)
	a.requestScan()
	a.search(context.Background(), nil)
	if a.takeScanLocked() {
		t.Fatal("offline request was deferred to a different network")
	}
}
