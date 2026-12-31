package main

import (
	"errors"
	"slices"
)

// 授权只保存在本次进程内，以已配对的设备身份为准，不能由以后复用相同槽位的电脑继承。
type keyboardStatus struct {
	Enabled  bool  `json:"enabled"`
	Ready    bool  `json:"ready"`
	Mask     uint8 `json:"mask"`
	Selected uint8 `json:"selected"`
	Focus    int   `json:"focus"`
}

func slotBit(slot int) uint8 {
	if slot < 1 || slot > maxMachines {
		return 0
	}
	return 1 << (slot - 1)
}
func (a *station) keyboardStatusLocked() keyboardStatus {
	mask := a.keyMasks[a.self]
	v := keyboardStatus{Enabled: len(a.keyPeers) > 0, Ready: a.keyReady, Mask: mask}
	for _, n := range a.desk.Nodes {
		if n.KeyID != "" && slices.Contains(a.keyPeers, n.KeyID) {
			v.Selected |= slotBit(n.Slot)
		}
	}
	if mask != 0 && (a.keyFocus == a.self || mask&slotBit(a.keyFocus) != 0) {
		v.Focus = a.keyFocus
	}
	return v
}
func (a *station) keyboardMenu() (enabled bool, slot int, label string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	v := a.keyboardStatusLocked()
	if v.Focus == 0 || v.Focus == a.self {
		return v.Enabled, 0, ""
	}
	n, _ := a.desk.node(v.Focus)
	return v.Enabled, v.Focus, tr(a.localeLocked(), "keyboardTo") + " · " + n.Name
}
func (a *station) keyboardWanted() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.keyDst.send == nil || !a.available() || !a.ready || len(a.keyPeers) == 0 {
		return false
	}
	for _, n := range a.desk.Nodes {
		if n.Slot != a.self && n.Online && n.Ready && slices.Contains(a.keyPeers, n.KeyID) {
			return true
		}
	}
	return false
}
func (a *station) setKeyboard(ids []string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if remote, _, _, _ := a.capture.snapshot(); len(ids) > 0 && remote {
		return errors.New("keyboardLocalOnly")
	}
	if len(ids) > maxMachines-1 {
		return errors.New("keyboardChanged")
	}
	for i, id := range ids {
		if !a.available() || !a.ready || a.keyDst.send == nil || !validID(id) || slices.Contains(ids[:i], id) ||
			!slices.ContainsFunc(a.desk.Nodes, func(n node) bool { return n.Slot != a.self && n.Online && n.Ready && n.KeyID == id }) {
			return errors.New("keyboardChanged")
		}
	}
	if slices.Equal(ids, a.keyPeers) {
		return nil
	}
	a.keyPeers = slices.Clone(ids)
	if len(ids) == 0 {
		a.keyReady = false
	}
	a.syncKeyboardLocked()
	return nil
}

// 系统钩子成功安装后才宣告就绪。未授权、旧版或系统拒绝时，单独使用鼠标不受影响。
func (a *station) keyboardReady(ready bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	ready = ready && a.keyDst.send != nil && len(a.keyPeers) > 0 && a.available() && a.ready
	if a.keyReady == ready {
		return
	}
	if ready {
		// 监听器移除期间可能错过实体抬键，重新安装时不能吞掉首次敲击。
		a.capture.mu.Lock()
		clear(a.capture.keys.held[:])
		a.capture.mu.Unlock()
	}
	a.keyReady = ready
	a.syncKeyboardLocked()
}
func (a *station) syncKeyboardLocked() {
	if !a.Guest {
		a.updateGrantsLocked()
		return
	}
	if !a.keyReady || len(a.keyPeers) == 0 {
		a.setLocalFocusLocked(0, 0, a.keyEpoch)
	} else if a.keyMasks[a.self] != 0 {
		for _, n := range a.desk.Nodes {
			if a.keyMasks[a.self]&slotBit(n.Slot) != 0 && !slices.Contains(a.keyPeers, n.KeyID) {
				a.setLocalFocusLocked(0, 0, a.keyEpoch)
				break
			}
		}
	}
	if len(a.Trusted) == 0 {
		return
	}
	l := a.links[a.Trusted[0].Device.ID]
	if l == nil || !l.online || !l.keys {
		return
	}
	var ids []string
	if a.keyReady {
		ids = a.keyPeers
	}
	l.send(packet{Type: "keyPrefs", KeyPeers: ids, Revision: a.desk.Revision})
}

func (a *station) grantsLocked(n node) []string {
	if !n.Online || !n.Ready || n.KeyID == "" {
		return nil
	}
	if n.Slot == 1 {
		if a.keyReady {
			return a.keyPeers
		}
	} else if l := a.links[n.KeyID]; l != nil && l.keys && l.ctx.Err() == nil {
		return l.keyPeers
	}
	return nil
}
func (a *station) updateGrantsLocked() {
	var masks [maxMachines + 1]uint8
	for _, n := range a.desk.Nodes {
		ids := a.grantsLocked(n)
		for _, other := range a.desk.Nodes {
			if n.Slot != other.Slot && slices.Contains(ids, other.KeyID) && slices.Contains(a.grantsLocked(other), n.KeyID) {
				masks[n.Slot] |= slotBit(other.Slot)
			}
		}
	}
	old := a.keyMasks
	a.keyMasks = masks
	if old != masks {
		a.publishFocusLocked(0, true)
	}
}
func (a *station) releaseKeysLocked() {
	if a.keyDst.release() != nil {
		a.message = "inputFailed"
	}
}
func (a *station) setLocalFocusLocked(to int, mask uint8, epoch uint64) {
	a.releaseKeysLocked()
	a.keyMasks[a.self] = mask
	a.keyFocus, a.keyEpoch = to, epoch
	if mask&slotBit(to) == 0 && to != a.self {
		to = 0
	}
	a.capture.focus(a.self, to, mask != 0, epoch)
}

// 管理机为每次焦点切换分配新序号，来自旧焦点的按键一律丢弃。
func (a *station) publishFocusLocked(to int, force bool) {
	if !force && (to == a.keyFocus || a.keyMasks == [maxMachines + 1]uint8{}) {
		return
	}
	epoch := a.keyEpoch + 1
	a.setLocalFocusLocked(to, a.keyMasks[1], epoch)
	for _, l := range a.links {
		if !l.online || !l.keys {
			continue
		}
		mask := a.keyMasks[l.slot]
		dest := to
		if mask == 0 || dest != l.slot && mask&slotBit(dest) == 0 {
			dest = 0
		}
		l.send(packet{Type: "focus", To: dest, Revision: a.desk.Revision, Seq: epoch, KeyMask: mask})
	}
}
func (a *station) acceptFocusLocked(p packet) error {
	if !a.Guest || p.Seq == 0 || p.From != 0 || p.To != 0 && !a.desk.live(p.To) {
		return errFrame
	}
	if p.Seq <= a.keyEpoch {
		return nil
	}
	var mask uint8
	if a.keyReady {
		for _, n := range a.desk.Nodes {
			if n.Slot != a.self && n.Ready && n.Online && slices.Contains(a.keyPeers, n.KeyID) {
				mask |= slotBit(n.Slot)
			}
		}
	}
	a.setLocalFocusLocked(p.To, p.KeyMask&mask, p.Seq)
	return nil
}

func (a *station) routeKeyboardLocked(from int, p packet) error {
	if p.From != 0 || !a.desk.live(from) {
		return errFrame
	}
	switch p.Type {
	case "keyPrefs":
		n, _ := a.desk.node(from)
		l := a.links[n.KeyID]
		if l == nil || !l.keys || len(p.KeyPeers) >= maxMachines {
			return errFrame
		}
		for _, id := range p.KeyPeers {
			if !validID(id) || id == n.KeyID {
				return errFrame
			}
		}
		l.keyPeers = p.KeyPeers
		a.updateGrantsLocked()
	case "here":
		if a.keyMasks[from] != 0 && a.turn.Seq == 0 {
			a.publishFocusLocked(from, false)
		}
	case "arrived":
		if from == a.turn.To && p.Seq == a.turn.Seq && p.To == a.turn.From {
			a.turnAccepted = true
			if a.keyMasks[from] != 0 {
				a.publishFocusLocked(from, false)
			}
		}
	case "key":
		if !validKey(p.Key) || p.To == from {
			return errFrame
		}
		if a.keyEpoch != p.Seq || p.To != a.keyFocus || a.keyMasks[from]&slotBit(p.To) == 0 {
			return nil
		}
		// 重建最小报文，收件方只能看到认证连接对应的来源和所需的按键信息。
		if !a.sendToLocked(p.To, packet{Type: "key", From: from, To: p.To, Revision: p.Revision, Seq: p.Seq, Key: p.Key, Down: p.Down}) {
			a.publishFocusLocked(0, false)
		}
	default:
		return errFrame
	}
	return nil
}
func (a *station) receiveKeyLocked(p packet) error {
	n, ok := a.desk.node(p.From)
	if !ok || !validKey(p.Key) {
		return errFrame
	}
	if !a.keyReady || a.keyFocus != a.self || p.Seq != a.keyEpoch || a.keyMasks[a.self]&slotBit(p.From) == 0 || !slices.Contains(a.keyPeers, n.KeyID) {
		return nil
	}
	if err := a.keyDst.apply(p, n.Platform, a.platform); err != nil {
		a.message = "inputFailed"
		a.keyPeers = nil
		a.keyReady = false
		a.syncKeyboardLocked()
		return nil
	}
	return nil
}
