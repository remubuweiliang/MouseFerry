package main

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

func changeStep(t *testing.T, a *station, rev uint64, step string, wantErr bool) {
	t.Helper()
	var reply struct{ Error string }
	raw := a.dispatch(fmt.Sprintf(`{"op":"layout","layout":{"revision":%d,"step":"%s"}}`, rev, step))
	if err := json.Unmarshal([]byte(raw), &reply); err != nil || (reply.Error != "") != wantErr {
		t.Fatalf("step=%s err=%v app=%s", step, err, reply.Error)
	}
}
func sameLayout(t *testing.T, got, want board) {
	t.Helper()
	got.Revision = want.Revision
	if !reflect.DeepEqual(got, want) {
		t.Errorf("restored layout %+v, want %+v", editBoard(got), editBoard(want))
	}
}
func TestLayoutHistoryRestoresSettingsAfterReset(t *testing.T) {
	host, pc := groupComputer(t, false, "Mac"), groupComputer(t, true, "PC")
	done := addComputer(t, host, pc)
	original := host.view().Desk
	first := editBoard(original)
	first.Places[1].Y = 123
	first.Rules.FullEdge = true
	first.Speeds[2] = 135
	if err := host.changeLayout(first); err != nil {
		t.Fatal(err)
	}
	before := host.view().Desk
	reset := layoutEdit{Revision: before.Revision, Reset: true}
	if err := host.changeLayout(reset); err != nil {
		t.Fatal(err)
	}
	after := host.view().Desk
	sameLayout(t, after, original)
	changeStep(t, host, after.Revision, "undo", false)
	until(t, "undo delivered", func() bool { return pc.view().Desk.Revision == host.view().Desk.Revision })
	sameLayout(t, pc.view().Desk, before)
	stored, err := openStore(host.dir)
	if err != nil || !stored.Rules.FullEdge || stored.Trusted[0].Speed != 135 || stored.Trusted[0].Device.ID != pc.id {
		t.Fatal("restore was not persisted", err)
	}
	changeStep(t, host, host.view().Desk.Revision, "undo", false)
	sameLayout(t, host.view().Desk, original)
	changeStep(t, host, host.view().Desk.Revision, "undo", true)
	changeStep(t, host, host.view().Desk.Revision, "redo", false)
	sameLayout(t, host.view().Desk, before)
	changeStep(t, host, host.view().Desk.Revision, "redo", false)
	sameLayout(t, host.view().Desk, after)
	if !host.view().Online || !pc.view().Online {
		t.Fatal("history forced network reconnect")
	}
	host.close()
	finished(t, done)
}

func TestLayoutHistoryRejectsStaleRemoteAndChangedGroup(t *testing.T) {
	h, p := groupComputer(t, false, "M"), groupComputer(t, true, "W")
	done := addComputer(t, h, p)
	u := editBoard(h.view().Desk)
	u.Speeds[1] = 85
	if err := h.changeLayout(u); err != nil {
		t.Fatal(err)
	}
	rev := h.view().Desk.Revision
	until(t, "layout", func() bool { return p.view().Desk.Revision == rev })
	changeStep(t, h, u.Revision, "undo", true)
	changeStep(t, p, rev, "undo", true)
	pushRight(t, h)
	until(t, "pc receives", func() bool { return p.view().Receiving })
	changeStep(t, h, rev, "undo", true)
	h.capture.event(input{dx: -30})
	until(t, "pc releases", func() bool { return !p.view().Remote })
	changeStep(t, h, rev, "undo", false)
	newEdit := editBoard(h.view().Desk)
	newEdit.Rules.Reverse = true
	if err := h.changeLayout(newEdit); err != nil {
		t.Fatal(err)
	}
	changeStep(t, h, h.view().Desk.Revision, "redo", true)
	p.close()
	finished(t, done)
	changeStep(t, h, h.view().Desk.Revision, "undo", true)
}

func TestHistoryBoundAndInvalidSaveDoesNotConsumeUndo(t *testing.T) {
	a := groupComputer(t, true, "Desk")
	for i := 1; i <= 25; i++ {
		u := editBoard(a.view().Desk)
		u.Rules.Push = i
		if err := a.changeLayout(u); err != nil {
			t.Fatal(err)
		}
	}
	if !a.view().CanUndo || a.view().CanRedo {
		t.Fatal("missing history controls")
	}
	u := editBoard(a.view().Desk)
	u.Rules.Push = 0
	if err := a.changeLayout(u); err == nil {
		t.Fatal("accepted broken edit")
	}
	for i := 0; i < 20; i++ {
		changeStep(t, a, a.view().Desk.Revision, "undo", false)
	}
	if a.view().CanUndo || !a.view().CanRedo || a.view().Desk.Rules.Push != 5 {
		t.Fatal("history should contain the last 20 accepted edits")
	}
}
