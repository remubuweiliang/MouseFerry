package main

import (
	"errors"
	"reflect"
	"testing"
)

func TestKeyMapsRoundTrip(t *testing.T) {
	seen := 0
	for id := 1; id < 256; id++ {
		k := uint8(id)
		if !validKey(k) {
			continue
		}
		seen++
		if fromMac(macCode(k)) != k || fromWin(winCode(k)) != k {
			t.Fatal("key not reversible", id)
		}
	}
	if seen < 85 || fromMac(8) != keyC || fromWin(0x2e) != keyC || fromWin(0x9d) != keyRCtrl || validKey(0) || validKey(57) || validKey(255) || fromWin(0) != 0 {
		t.Fatal("invalid or incomplete key table", seen)
	}
}

func TestCommonShortcutsAcrossSystems(t *testing.T) {
	for _, tc := range []struct {
		from, to       string
		mod, key, want uint8
	}{
		{"macOS", "Windows", keyCommand, keyC, keyCtrl},
		{"macOS", "Windows", keyRCommand, keyV, keyRCtrl},
		{"Windows", "macOS", keyCtrl, keyC, keyCommand},
		{"Windows", "macOS", keyRCtrl, keyV, keyRCommand},
		{"Windows", "macOS", keyCtrl, 80, keyCtrl},
		{"macOS", "macOS", keyCommand, keyV, keyCommand},
		{"Windows", "Windows", keyCtrl, keyV, keyCtrl},
	} {
		var got []int
		dst := keyboardTarget{send: func(k keyStroke) error {
			v := int(k.Key)
			if !k.Down {
				v = -v
			}
			got = append(got, v)
			return nil
		}}
		for _, k := range []int{int(tc.mod), int(tc.key), -int(tc.key), -int(tc.mod)} {
			if err := dst.apply(packet{From: 2, Key: uint8(max(k, -k)), Down: k > 0}, tc.from, tc.to); err != nil {
				t.Fatal(err)
			}
		}
		if !reflect.DeepEqual(got, []int{int(tc.want), int(tc.key), -int(tc.key), -int(tc.want)}) {
			t.Fatal("incorrect shortcut mapping", tc, got)
		}
	}
}

func TestKeyboardReleasesOnFailureAndIgnoresStrayUps(t *testing.T) {
	var got []keyStroke
	failure := true
	dst := keyboardTarget{send: func(k keyStroke) error {
		if k.Key == keyC && failure {
			failure = false
			return errors.New("test")
		}
		got = append(got, k)
		return nil
	}}
	hit := func(from int, key uint8, down bool) error {
		return dst.apply(packet{From: from, Key: key, Down: down}, "macOS", "Windows")
	}
	if hit(1, keyC, false) != nil || len(got) != 0 {
		t.Fatal("stray release")
	}
	if hit(1, keyCommand, true) != nil || hit(2, keyV, true) != nil || len(got) != 1 {
		t.Fatal("interleaved two senders")
	}
	if hit(1, keyC, true) == nil {
		t.Fatal("ignored injection failure")
	}
	if err := dst.release(); err != nil || len(got) != 2 || got[1].Down || got[1].Key != keyCtrl {
		t.Fatal("modifier stuck", got, err)
	}
	if hit(2, keyV, true) != nil || hit(2, keyV, true) != nil || dst.release() != nil || len(got) != 5 || !got[3].Repeat || got[4].Down {
		t.Fatal("repeat or reset", got)
	}
	if hit(1, 255, true) == nil {
		t.Fatal("accepted unsupported key")
	}
}

func TestShortcutThenArrowWithSamePhysicalControl(t *testing.T) {
	var dst keyboardTarget
	var arrowMods uint8
	dst.send = func(k keyStroke) error {
		if k.Key == 80 && k.Down {
			arrowMods = k.Mods
		}
		return nil
	}
	for _, key := range []int{224, 6, -6, 80, -80, -224} {
		if err := dst.apply(packet{From: 1, Key: uint8(max(key, -key)), Down: key > 0}, "Windows", "macOS"); err != nil {
			t.Fatal(err)
		}
	}
	if arrowMods != 1 {
		t.Fatal("Ctrl+Left inherited Command from Ctrl+C", arrowMods)
	}
}
