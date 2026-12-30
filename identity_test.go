package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func testStore(t *testing.T) *store {
	t.Helper()
	s, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestIdentitySurvivesRestartAndForgettingRemovesTrust(t *testing.T) {
	dir := t.TempDir()
	s, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	d := device{ID: testStore(t).id, Name: "另一台", IP: "192.168.1.5"}
	cfg := s.settings
	cfg.Trusted = []member{{Device: d, Slot: 2, Speed: 140}}
	cfg.Paused = true
	if err := s.save(cfg); err != nil {
		t.Fatal(err)
	}
	s2, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := s2.settings
	if s2.id != s.id || len(s.id) != 64 || s.id == d.ID || got.Rules != cfg.Rules || !got.Paused || len(got.Trusted) != 1 || got.Trusted[0] != cfg.Trusted[0] {
		t.Fatalf("lost identity or pairing %+v", got)
	}
	path := filepath.Join(dir, "identity")
	if runtime.GOOS != "windows" {
		stat, err := os.Stat(path)
		if err != nil || stat.Mode().Perm()&0077 != 0 {
			t.Fatal("identity is not user-only", err)
		}
	}
	cfg.Trusted = nil
	if err := s2.save(cfg); err != nil {
		t.Fatal(err)
	}
	s3, err := openStore(dir)
	if err != nil || len(s3.Trusted) != 0 {
		t.Fatalf("forgotten device restored: %v", err)
	}
	broken := []byte("invalid key")
	if err := os.WriteFile(path, broken, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := openStore(dir); err == nil {
		t.Fatal("silently replaced damaged identity")
	}
	disk, _ := os.ReadFile(path)
	if !bytes.Equal(disk, broken) {
		t.Fatal("overwrote identity")
	}
}

func TestBadSettingsAreRejected(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"layout":{"side":"left"},"peer":{"id":"oops"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := openStore(dir); err == nil {
		t.Fatal("corrupt settings accepted")
	}
}

func negotiate(t *testing.T, client, server *tls.Config) (*tls.Conn, *tls.Conn, error) {
	t.Helper()
	a, b := net.Pipe()
	t.Cleanup(func() { a.Close(); b.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), time.Second*2)
	defer cancel()
	x, y := tls.Client(a, client), tls.Server(b, server)
	result := make(chan error, 1)
	go func() {
		err := y.HandshakeContext(ctx)
		if err != nil {
			b.Close()
		}
		result <- err
	}()
	err := x.HandshakeContext(ctx)
	if err != nil {
		a.Close()
	} else {
		// TLS 1.3 客户端完成自身握手后，服务端仍可能发送客户端身份拒绝告警。
		go io.Copy(io.Discard, x)
	}
	if e := <-result; err == nil {
		err = e
	}
	if errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("handshake stalled")
	}
	return x, y, err
}

func TestPairCodeIsBoundToTLSConnection(t *testing.T) {
	a, b := testStore(t), testStore(t)
	var last string
	for range 2 {
		x, y, err := negotiate(t, a.tlsConfig(false, pairProtocol, ""), b.tlsConfig(true, pairProtocol, ""))
		if err != nil {
			t.Fatal(err)
		}
		pin, err := pairCode(x)
		other, err2 := pairCode(y)
		if pin != other || len(pin) != 8 || err != nil || err2 != nil {
			t.Fatal("pairing codes disagree", err, err2)
		}
		if peerID(x.ConnectionState()) != b.id || peerID(y.ConnectionState()) != a.id {
			t.Fatal("wrong peer key")
		}
		if pin == last {
			t.Fatal("code reused")
		}
		last = pin
	}
}
func TestMutualPinning(t *testing.T) {
	a, b, other := testStore(t), testStore(t), testStore(t)
	for _, tc := range []struct {
		name, wantServer, wantClient, mode string
		ok                                 bool
	}{
		{"matched", b.id, a.id, controlProtocol, true},
		{"client changed", b.id, other.id, controlProtocol, false},
		{"server changed", other.id, a.id, controlProtocol, false},
		{"no client pin", b.id, "", controlProtocol, false},
		{"no server pin", "", a.id, controlProtocol, false},
		{"pairing as control", b.id, a.id, pairProtocol, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := negotiate(t, a.tlsConfig(false, tc.mode, tc.wantServer), b.tlsConfig(true, controlProtocol, tc.wantClient))
			if (err == nil) != tc.ok {
				t.Fatalf("unexpected handshake: %v", err)
			}
		})
	}
}

func TestUpgradeDoesNotExpandSingleDirectionTrust(t *testing.T) {
	dir := t.TempDir()
	s, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	raw := `{"layout":{"side":"right","speed":125,"scale":100},"language":"zh-Hant","peer":{"id":"` + testStore(t).id + `"},"paused":true}`
	if err = os.WriteFile(filepath.Join(dir, "settings.json"), []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	after, err := openStore(dir)
	if err != nil || !after.Upgrade || after.id != s.id || len(after.Trusted) > 0 || !after.Paused || after.Language != "zh-Hant" {
		t.Fatal("changed identity or granted group trust", err)
	}
}

func TestStoreRejectsOversizedRosterAndDuplicateSlots(t *testing.T) {
	s := testStore(t)
	cfg := s.settings
	for i := 2; i <= 9; i++ {
		cfg.Trusted = append(cfg.Trusted, member{Device: device{ID: testStore(t).id}, Slot: i, Speed: 100})
	}
	if s.save(cfg) == nil {
		t.Fatal("ninth machine")
	}
	cfg.Trusted = cfg.Trusted[:2]
	cfg.Trusted[1].Slot = 2
	if s.save(cfg) == nil {
		t.Fatal("duplicate slot")
	}
	cfg.Trusted[1].Slot = 3
	cfg.Trusted[1].Device = cfg.Trusted[0].Device
	if s.save(cfg) == nil {
		t.Fatal("duplicate pin")
	}
}
