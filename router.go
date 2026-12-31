package main

import (
	"errors"
	"slices"
)

var errFrame = errors.New("无效的鼠标会话")

// 管理机维护一份布局。拓扑改变时终止旧一轮控制，迟到的事件不能发给复用该编号的新设备。
func (a *station) rebuildLocked() {
	a.releaseLocked()
	// 设备或显示器改变时旧位置不再适用。布局编辑成功后由调用方恢复本次历史。
	a.history = layoutHistory{}
	a.revision++
	a.self = 1
	a.desk = a.makeDeskLocked()
	if a.Guest || !a.available() {
		return
	}
	var connected bool
	for _, l := range a.links {
		if l.online && l.ctx.Err() == nil {
			snapshot := a.desk
			l.send(packet{Type: "board", To: l.slot, Desk: &snapshot})
			connected = true
		}
	}
	if connected && a.ready {
		a.armLocked()
	}
	if connected {
		a.updateGrantsLocked()
	}
}
func (a *station) armLocked() {
	origin, extent := bounds(a.monitors)
	// 锁屏期间系统可能拒绝抬键，重建布局也要保留尚未释放的键。
	a.dst = target{screen: extent, origin: origin, monitors: a.monitors, send: a.inject, buttons: a.dst.buttons}
	var links []*link
	for _, l := range a.links {
		links = append(links, l)
	}
	a.generation = a.capture.arm(newPointer(a.desk, a.self), a.localPackets, func() {
		for _, l := range links {
			l.cancel()
		}
	})
}
func (a *station) releaseLocked() {
	a.capture.disarm()
	a.generation = 0
	a.releaseKeysLocked()
	a.keyFocus, a.keyEpoch = 0, 0
	a.keyMasks = [maxMachines + 1]uint8{}
	if err := a.dst.release(); err != nil {
		a.message = "inputFailed"
	}
	a.turn = packet{}
}
func (d board) node(slot int) (node, bool) {
	for _, n := range d.Nodes {
		if n.Slot == slot {
			return n, true
		}
	}
	return node{}, false
}
func (d board) live(slot int) bool {
	n, ok := d.node(slot)
	return ok && n.Online && n.Ready
}
func (a *station) installBoardLocked(l *link, p packet) error {
	d := p.Desk
	if d == nil || !d.valid() || p.To < 2 || p.To > maxMachines || len(d.Nodes) < 2 || len(d.Nodes) > maxMachines || l.online && d.Revision <= a.desk.Revision {
		return errFrame
	}
	var self []monitor
	seen := [maxMachines + 1]bool{}
	ids := map[string]bool{}
	for _, n := range d.Nodes {
		if n.Slot < 1 || n.Slot > maxMachines || seen[n.Slot] || len(n.Name) > 192 || n.Speed < 50 || n.Speed > 300 {
			return errFrame
		}
		if n.KeyID != "" {
			if !l.keys || !validID(n.KeyID) || ids[n.KeyID] || n.Slot == 1 && n.KeyID != l.expected || n.Slot == p.To && n.KeyID != a.id {
				return errFrame
			}
			ids[n.KeyID] = true
		}
		seen[n.Slot] = true
	}
	if !seen[1] || !seen[p.To] {
		return errFrame
	}
	for _, t := range d.Tiles {
		if !seen[t.Slot] {
			return errFrame
		}
		if t.Slot == p.To {
			self = append(self, t.Monitor)
		}
	}
	if a.ready && (!d.live(p.To) || !slices.Equal(self, a.monitors)) {
		return errFrame
	}
	a.releaseLocked()
	a.self, a.desk, l.online = p.To, *d, true
	if a.ready {
		a.armLocked()
	}
	if l.keys && a.keyReady {
		a.syncKeyboardLocked()
	}
	return nil
}
func (l *link) send(p packet) bool {
	if l == nil || !l.online || l.ctx.Err() != nil {
		return false
	}
	if l.out.push(p) {
		return true
	}
	l.cancel()
	return false
}
func (a *station) dispatchMouse() {
	for {
		select {
		case <-a.done:
			return
		case <-a.localPackets.ready:
			p := a.localPackets.pop()
			a.mu.Lock()
			if a.available() && a.desk.Revision == p.Revision && p.generation == a.generation {
				if p.Type == "take" {
					a.dst.release()
				}
				if a.Guest {
					if !a.links[a.Trusted[0].Device.ID].send(p) && p.Type != "key" {
						a.capture.restore(p.Seq)
					}
				} else if err := a.routeLocked(1, p); err != nil && p.Type != "key" {
					a.capture.restore(p.Seq)
				}
			}
			a.mu.Unlock()
		}
	}
}
func (a *station) sendToLocked(slot int, p packet) bool {
	if slot == 1 {
		return a.receiveLocked(p) == nil
	}
	for _, l := range a.links {
		if l.slot == slot && l.ctx.Err() == nil {
			return l.send(p)
		}
	}
	return false
}
func (a *station) stopTurnLocked(turn packet) {
	a.turn = packet{}
	a.publishFocusLocked(0, false)
	a.sendToLocked(turn.From, packet{Type: "stop", To: turn.From, From: turn.To, Seq: turn.Seq, Revision: turn.Revision})
}

// 来源只由认证连接决定。单组同一时刻只允许一个来源和一个目标，转移前必须先 leave。
func (a *station) routeLocked(from int, p packet) error {
	if p.Revision != a.desk.Revision {
		return nil
	}
	switch p.Type {
	case "keyPrefs", "here", "arrived", "key":
		return a.routeKeyboardLocked(from, p)
	}
	if p.From != 0 || !a.desk.live(from) || p.Seq == 0 || p.To == from || !a.desk.live(p.To) {
		return errFrame
	}
	p.From = from
	r := a.turn
	switch p.Type {
	case "take":
		if r.Seq == p.Seq && r.To == from && r.From == p.To {
			// 拒绝进入也会发 take。只有已确认接收过鼠标的设备才能凭 take 收回键盘。
			accepted := a.turnAccepted
			a.stopTurnLocked(r)
			if accepted {
				a.publishFocusLocked(from, false)
			}
		}
		return nil
	case "enter", "pointer":
		if a.desk.at(p.To, p.X, p.Y) < 0 || !validMouse(p) {
			return errFrame
		}
		if p.Type == "enter" {
			if r.Seq != 0 {
				a.sendToLocked(from, packet{Type: "stop", To: from, From: p.To, Seq: p.Seq, Revision: p.Revision})
				return nil
			}
			a.turn = p
			a.turnAccepted = false
			a.publishFocusLocked(0, false)
		}
	case "leave":
	default:
		return errFrame
	}
	// 目标刚刚用实体鼠标收回控制时，较早发出的移动或抬键可能仍在路上。
	if a.turn.From != from || a.turn.To != p.To || a.turn.Seq != p.Seq {
		return nil
	}
	if !a.sendToLocked(p.To, p) {
		a.stopTurnLocked(p)
	}
	if p.Type == "leave" {
		a.turn = packet{}
		a.publishFocusLocked(from, false)
	} else if a.turn.Seq != 0 {
		if p.Type == "enter" && p.To == 1 {
			a.turnAccepted = true
		}
		if a.turnAccepted && a.keyFocus == 0 && a.keyMasks[p.To] != 0 {
			a.publishFocusLocked(p.To, false)
		}
	}
	return nil
}
func (a *station) receiveLocked(p packet) error {
	if p.Revision != a.desk.Revision {
		return nil
	}
	if p.Type == "focus" {
		return a.acceptFocusLocked(p)
	}
	if p.To != a.self || p.From == a.self || !a.desk.live(p.From) || p.Seq == 0 {
		return errFrame
	}
	if p.Type == "key" {
		return a.receiveKeyLocked(p)
	}
	if p.Type == "stop" {
		a.capture.restore(p.Seq)
		return nil
	}
	if !a.ready || a.inject == nil {
		return errFrame
	}
	if p.Type == "enter" {
		if !a.capture.claim(p) {
			if a.Guest {
				a.links[a.Trusted[0].Device.ID].send(packet{Type: "take", Seq: p.Seq, To: p.From, Revision: p.Revision})
				return nil
			}
			return errFrame
		}
	} else if !a.capture.receiving() {
		return nil
	}
	if p.Buttons != 0 && a.keyDst.flushCtrl(false) != nil {
		a.releaseKeysLocked()
		a.message = "inputFailed"
	}
	if err := a.dst.apply(p); err != nil {
		a.dst.release()
		a.capture.endInbound()
		a.message = "inputFailed"
		return err
	}
	if p.Type == "enter" && a.Guest && len(a.keyPeers) != 0 && a.links[a.Trusted[0].Device.ID].keys {
		a.links[a.Trusted[0].Device.ID].send(packet{Type: "arrived", To: p.From, Seq: p.Seq, Revision: p.Revision})
	}
	if p.Type == "leave" {
		a.capture.endInbound()
	}
	return nil
}
