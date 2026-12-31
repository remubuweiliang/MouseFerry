package main

import (
	"encoding/json"
	"testing"
	"time"
)

func keyComputer(t *testing.T, windows bool, name string) (*station, chan keyStroke) {
	t.Helper()
	a := groupComputer(t, windows, name)
	recv := make(chan keyStroke, 128)
	a.keyDst.send = func(k keyStroke) error { recv <- k; return nil }
	return a, recv
}
func approveKeys(t *testing.T, a *station, peers ...*station) {
	t.Helper()
	var ids []string
	for _, p := range peers {
		ids = append(ids, p.id)
	}
	if err := a.setKeyboard(ids); err != nil {
		t.Fatal(err)
	}
	a.keyboardReady(true)
}
func expectKey(t *testing.T, ch chan keyStroke, k uint8, down bool) {
	t.Helper()
	select {
	case got := <-ch:
		if got.Key != k || got.Down != down {
			t.Fatal("unexpected test stroke", got, k, down)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("missing test stroke", k, down)
	}
}
func localPointer(a *station) { a.capture.event(input{x: 900, y: 540, dx: 3}) }
func expectFocus(t *testing.T, a *station, to int) {
	t.Helper()
	until(t, "keyboard destination", func() bool { return a.view().Keyboard.Focus == to })
}
func typeTestKey(t *testing.T, a *station, key uint8) {
	t.Helper()
	if !a.capture.key(key, true) || !a.capture.key(key, false) {
		t.Fatal("routed key leaked locally")
	}
}

func TestSplitKeyboardFollowsWindowsUSBFromFirstLocalMotion(t *testing.T) {
	mac, macIn := keyComputer(t, false, "Mac")
	win, winIn := keyComputer(t, true, "PC")
	addComputer(t, mac, win)
	if mac.view().Keyboard.Enabled || win.view().Keyboard.Enabled || mac.keyboardWanted() {
		t.Fatal("keyboard on by default")
	}
	if err := mac.setKeyboard([]string{testStore(t).id}); err == nil {
		t.Fatal("silently added unseen peer")
	}
	approveKeys(t, mac, win)
	localPointer(win)
	if mac.capture.key(keyC, true) || mac.view().Keyboard.Mask != 0 || len(winIn) > 0 {
		t.Fatal("one-sided consent forwarded keys")
	}
	approveKeys(t, win, mac)
	until(t, "mutual keyboard consent", func() bool { return win.view().Keyboard.Mask != 0 && mac.view().Keyboard.Mask != 0 })
	if mac.capture.key(keyC, true) || mac.capture.key(keyC, false) {
		t.Fatal("sent before mouse focus")
	}
	localPointer(win)
	expectFocus(t, mac, 2)
	if !mac.capture.key(keyCommand, true) {
		t.Fatal("command not forwarded")
	}
	typeTestKey(t, mac, keyC)
	if !mac.capture.key(keyCommand, false) {
		t.Fatal("lost modifier release")
	}
	expectKey(t, winIn, keyCtrl, true)
	expectKey(t, winIn, keyC, true)
	expectKey(t, winIn, keyC, false)
	expectKey(t, winIn, keyCtrl, false)
	if !win.capture.event(input{x: 0, y: 540, dx: -4}) {
		t.Fatal("Windows -> Mac failed")
	}
	expectFocus(t, win, 1)
	if mac.capture.key(keyV, true) || mac.capture.key(keyV, false) {
		t.Fatal("Mac keyboard should be local")
	}
	typeTestKey(t, win, keyV)
	expectKey(t, macIn, keyV, true)
	expectKey(t, macIn, keyV, false)
	win.capture.event(input{dx: 35})
	expectFocus(t, mac, 2)
	if !mac.capture.key(keyShift, true) {
		t.Fatal("shift did not follow return")
	}
	expectKey(t, winIn, keyShift, true)
	if err := win.setKeyboard(nil); err != nil {
		t.Fatal(err)
	}
	expectKey(t, winIn, keyShift, false)
	until(t, "revocation", func() bool { return mac.view().Keyboard.Mask == 0 })
	if !mac.capture.key(keyShift, false) || mac.capture.key(keyC, true) || !win.view().Online {
		t.Fatal("revocation changed mouse or leaked release")
	}
}
func TestKeyboardHandoffReleasesOldTargetAndDropsStaleTraffic(t *testing.T) {
	host, _ := keyComputer(t, false, "Mac")
	a, aIn := keyComputer(t, true, "A")
	b, bIn := keyComputer(t, true, "B")
	addComputer(t, host, a)
	approveKeys(t, host, a)
	approveKeys(t, a, host)
	until(t, "keyboard pair", func() bool { return a.view().Keyboard.Mask != 0 })
	addComputer(t, host, b)
	approveKeys(t, b, host, a)
	if b.view().Keyboard.Mask != 0 {
		t.Fatal("new member inherited consent")
	}
	approveKeys(t, host, a, b)
	until(t, "two peers", func() bool { return b.view().Keyboard.Mask != 0 && a.view().Keyboard.Mask != 0 })
	localPointer(a)
	expectFocus(t, host, 2)
	if !host.capture.key(keyShift, true) {
		t.Fatal("modifier not sent")
	}
	expectKey(t, aIn, keyShift, true)
	host.mu.Lock()
	stale := packet{Type: "key", Revision: host.desk.Revision, Seq: host.keyEpoch, To: 2, Key: keyC, Down: true}
	host.mu.Unlock()
	localPointer(b)
	expectFocus(t, host, 3)
	expectKey(t, aIn, keyShift, false)
	if !host.capture.key(keyShift, true) || !host.capture.key(keyShift, false) {
		t.Fatal("orphan repeated key escaped")
	}
	host.mu.Lock()
	err := host.routeLocked(1, stale)
	host.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	typeTestKey(t, host, keyV)
	expectKey(t, bIn, keyV, true)
	expectKey(t, bIn, keyV, false)
	if len(aIn) != 0 || len(bIn) != 0 {
		t.Fatal("stale or repeated key reached wrong target")
	}
}
func TestKeyboardBetweenGuestsAndLostLink(t *testing.T) {
	h, _ := keyComputer(t, false, "Manager")
	a, in := keyComputer(t, false, "A")
	b, _ := keyComputer(t, true, "B")
	addComputer(t, h, a)
	done := addComputer(t, h, b)
	approveKeys(t, a, b)
	approveKeys(t, b, a)
	until(t, "members agreed", func() bool { return a.view().Keyboard.Mask != 0 && b.view().Keyboard.Mask != 0 })
	localPointer(a)
	expectFocus(t, b, 2)
	if h.capture.key(keyC, true) {
		t.Fatal("manager joined keyboard without consent")
	}
	if !b.capture.key(keyShift, true) {
		t.Fatal("member keyboard not routed")
	}
	expectKey(t, in, keyShift, true)
	b.suspend(1, true)
	finished(t, done)
	expectKey(t, in, keyShift, false)
	if b.capture.key(keyV, true) || !a.view().Online {
		t.Fatal("loss did not return input locally")
	}
}
func TestKeyboardLegacyPeerAndMissingLocalSupport(t *testing.T) {
	h, _ := keyComputer(t, false, "Mac")
	old := groupComputer(t, true, "legacy")
	addComputer(t, h, old)
	if h.setKeyboard([]string{old.id}) == nil || old.setKeyboard([]string{h.id}) == nil {
		t.Fatal("enabled keyboard without capability")
	}
	pushRight(t, h)
	until(t, "mouse still enters legacy", func() bool { return old.view().Receiving })
	if h.capture.key(keyC, true) {
		t.Fatal("intercepted a key for a legacy target")
	}
}

func TestRemoteMouseCannotEnableKeyboard(t *testing.T) {
	h, _ := keyComputer(t, false, "Mac")
	a, _ := keyComputer(t, true, "PC")
	addComputer(t, h, a)
	pushRight(t, h)
	until(t, "incoming remote mouse", func() bool { return a.view().Receiving })
	if a.setKeyboard([]string{h.id}) == nil || a.view().Keyboard.Enabled {
		t.Fatal("remote mouse can enable keyboard")
	}
}

func TestRevocationAndReadinessDoNotRequireMouseReconnect(t *testing.T) {
	h, _ := keyComputer(t, false, "Mac")
	pc, _ := keyComputer(t, true, "PC")
	addComputer(t, h, pc)
	approveKeys(t, h, pc)
	approveKeys(t, pc, h)
	until(t, "consent", func() bool { return pc.view().Keyboard.Mask != 0 })
	localPointer(pc)
	expectFocus(t, h, 2)
	if enabled, slot, label := h.keyboardMenu(); !enabled || slot != 2 || label == "" {
		t.Fatal("missing keyboard tray destination")
	}
	pc.keyboardReady(false)
	until(t, "unavailable", func() bool { return h.view().Keyboard.Mask == 0 })
	if _, slot, label := h.keyboardMenu(); slot != 0 || label != "" || !pc.view().Online || h.capture.key(keyC, true) {
		t.Fatal("forwarding despite unavailable keyboard")
	}
	pc.keyboardReady(true)
	until(t, "online again", func() bool { return pc.view().Keyboard.Mask != 0 })
	if h.capture.key(keyC, true) {
		t.Fatal("implicitly restored previous destination")
	}
	if err := pc.setKeyboard([]string{h.id}); err != nil {
		t.Fatal(err)
	}
	if pc.view().Keyboard.Mask == 0 {
		t.Fatal("a repeated grant lost the destination")
	}
}

func TestKeyboardErrorDoesNotSeverMouseSession(t *testing.T) {
	h, _ := keyComputer(t, false, "Mac")
	pc, _ := keyComputer(t, true, "PC")
	pc.keyDst.send = func(k keyStroke) error { return errFrame }
	addComputer(t, h, pc)
	approveKeys(t, h, pc)
	approveKeys(t, pc, h)
	until(t, "consent", func() bool { return pc.view().Keyboard.Mask != 0 })
	localPointer(pc)
	expectFocus(t, h, 2)
	typeTestKey(t, h, keyC)
	until(t, "failed keyboard is disabled", func() bool { return !pc.view().Keyboard.Ready })
	if pc.view().Keyboard.Enabled || !pc.view().Online || !h.view().Online {
		t.Fatal("key injection failure affected mouse or retained access")
	}
}

func TestEmergencyPauseWhenKeyboardIsRemote(t *testing.T) {
	h, _ := keyComputer(t, false, "Mac")
	pc, in := keyComputer(t, true, "PC")
	done := addComputer(t, h, pc)
	approveKeys(t, h, pc)
	approveKeys(t, pc, h)
	until(t, "keys", func() bool { return pc.view().Keyboard.Mask != 0 })
	localPointer(pc)
	expectFocus(t, h, 2)
	for _, k := range []uint8{keyCtrl, keyAlt} {
		if !h.capture.key(k, true) {
			t.Fatal("missed modifier")
		}
		expectKey(t, in, k, true)
	}
	if !h.capture.key(keyM, true) {
		t.Fatal("emergency key leaked")
	}
	finished(t, done)
	expectKey(t, in, keyCtrl, false)
	expectKey(t, in, keyAlt, false)
	if !h.view().Paused || len(in) > 0 {
		t.Fatal("pause did not stay local")
	}
}

func TestRejectedMouseEntryNeverGrantsKeyboardFocus(t *testing.T) {
	h, _ := keyComputer(t, false, "Mac")
	pc, _ := keyComputer(t, true, "Windows")
	addComputer(t, h, pc)
	approveKeys(t, h, pc)
	approveKeys(t, pc, h)
	until(t, "keyboard ready", func() bool { return pc.view().Keyboard.Mask != 0 })
	pc.capture.event(input{x: 300, y: 240, button: 1, down: true})
	expectFocus(t, h, 2)
	localPointer(h)
	expectFocus(t, pc, 1)
	pushRight(t, h)
	until(t, "refused", func() bool { return !h.view().Remote })
	if h.capture.key(keyV, true) || h.view().Keyboard.Focus == 2 {
		t.Fatal("keyboard followed rejected entry")
	}
	localPointer(h)
	expectFocus(t, pc, 1)
}

func TestKeyboardRecoveryDuringRemoteMouseNeedsNewMotion(t *testing.T) {
	h, _ := keyComputer(t, false, "Mac")
	pc, in := keyComputer(t, true, "Windows")
	addComputer(t, h, pc)
	approveKeys(t, h, pc)
	approveKeys(t, pc, h)
	until(t, "keyboard ready", func() bool { return pc.view().Keyboard.Mask != 0 })
	pushRight(t, h)
	expectFocus(t, h, 2)
	h.keyboardReady(false)
	until(t, "temporary unavailability", func() bool { return pc.view().Keyboard.Mask == 0 })
	h.keyboardReady(true)
	until(t, "restored", func() bool { return pc.view().Keyboard.Mask != 0 })
	if h.capture.key(keyV, true) || h.capture.key(keyV, false) {
		t.Fatal("old focus resumed without mouse movement")
	}
	h.capture.event(input{dx: 12})
	expectFocus(t, h, 2)
	typeTestKey(t, h, keyV)
	expectKey(t, in, keyV, true)
	expectKey(t, in, keyV, false)
}

func TestKeyboardFirstPressAfterListenerWasRemoved(t *testing.T) {
	h, _ := keyComputer(t, false, "Mac")
	pc, in := keyComputer(t, true, "Win")
	addComputer(t, h, pc)
	approveKeys(t, h, pc)
	approveKeys(t, pc, h)
	until(t, "enabled", func() bool { return pc.view().Keyboard.Mask != 0 })
	localPointer(pc)
	expectFocus(t, h, 2)
	if !h.capture.key(keyV, true) {
		t.Fatal("not sent")
	}
	expectKey(t, in, keyV, true)
	h.keyboardReady(false)
	expectKey(t, in, keyV, false)
	// 按键在系统监听器已移除时松开，本机收不到这一条抬键事件。
	h.keyboardReady(true)
	until(t, "reenabled", func() bool { return pc.view().Keyboard.Mask != 0 })
	localPointer(pc)
	expectFocus(t, h, 2)
	typeTestKey(t, h, keyV)
	expectKey(t, in, keyV, true)
	expectKey(t, in, keyV, false)
}

func TestHeldLocalKeyNeverRepeatsOnOtherDesktop(t *testing.T) {
	mac, _ := keyComputer(t, false, "Mac")
	pc, in := keyComputer(t, true, "PC")
	addComputer(t, mac, pc)
	approveKeys(t, mac, pc)
	approveKeys(t, pc, mac)
	until(t, "mutual grants", func() bool { return mac.view().Keyboard.Mask != 0 && pc.view().Keyboard.Mask != 0 })
	localPointer(mac)
	expectFocus(t, pc, 1)
	if mac.capture.key(keyV, true) {
		t.Fatal("local press swallowed")
	}
	localPointer(pc)
	expectFocus(t, mac, 2)
	if mac.capture.key(keyV, true) || mac.capture.key(keyV, false) {
		t.Fatal("a repeat or release crossed to the wrong desktop")
	}
	typeTestKey(t, mac, keyC)
	expectKey(t, in, keyC, true)
	expectKey(t, in, keyC, false)
	typeTestKey(t, mac, keyV)
	expectKey(t, in, keyV, true)
	expectKey(t, in, keyV, false)
}

func TestKeyboardConsentListDoesNotFollowSlotReuse(t *testing.T) {
	h, _ := keyComputer(t, false, "Mac")
	pc, _ := keyComputer(t, true, "PC")
	other, _ := keyComputer(t, false, "Other")
	done := addComputer(t, h, pc)
	addComputer(t, h, other)
	approveKeys(t, h, pc, other)
	approveKeys(t, pc, h)
	until(t, "one confirmed", func() bool { return h.view().Keyboard.Mask == slotBit(2) })
	chosen := func() int {
		var reply struct {
			Keyboard struct {
				Selected int `json:"selected"`
			} `json:"keyboard"`
		}
		if err := json.Unmarshal([]byte(h.dispatch(`{"op":"state"}`)), &reply); err != nil {
			t.Fatal(err)
		}
		return reply.Keyboard.Selected
	}
	if chosen() != int(slotBit(2)|slotBit(3)) {
		t.Fatal("local approval not shown independently of peer consent")
	}
	if err := h.forget(2); err != nil {
		t.Fatal(err)
	}
	finished(t, done)
	next, _ := keyComputer(t, true, "Next")
	addComputer(t, h, next)
	if chosen() != int(slotBit(3)) || h.view().Keyboard.Mask != 0 {
		t.Fatal("new computer inherited a selection")
	}
	h.dispatch(`{"op":"keyboard","key_peers":[]}`)
	if h.view().Keyboard.Enabled || chosen() != 0 || !h.view().Online {
		t.Fatal("quick disable changed mouse or kept keyboard")
	}
}
