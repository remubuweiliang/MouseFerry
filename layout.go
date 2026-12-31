package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"slices"
)

// 上报的屏幕和设备身份只能来自已认证的连接，界面只提交位置和偏好。
type layoutEdit struct {
	Step     string      `json:"step,omitempty"`
	Revision uint64      `json:"revision"`
	Places   []placement `json:"places"`
	Speeds   map[int]int `json:"speeds"`
	Rules    rules       `json:"rules"`
	Reset    bool        `json:"reset"`
}

// 仅保留当前屏幕组合的编辑记录。里面没有连接、身份和键盘授权。
type layoutHistory struct {
	undo, redo []layoutEdit
}

func (h *layoutHistory) change(u, before layoutEdit) (layoutEdit, error) {
	from, to := &h.undo, &h.redo
	switch u.Step {
	case "":
		h.redo = nil
		h.undo = append(h.undo, before)
		if len(h.undo) > 20 {
			h.undo = h.undo[1:]
		}
		return u, nil
	case "undo":
	case "redo":
		from, to = to, from
	default:
		return layoutEdit{}, errors.New("badRequest")
	}
	if len(*from) == 0 {
		return layoutEdit{}, errors.New("staleLayout")
	}
	i := len(*from) - 1
	u = (*from)[i]
	*from = (*from)[:i]
	*to = append(*to, before)
	return u, nil
}

func editBoard(d board) layoutEdit {
	u := layoutEdit{Revision: d.Revision, Rules: d.Rules, Speeds: map[int]int{}}
	for _, t := range d.Tiles {
		u.Places = append(u.Places, t.Place)
	}
	for _, n := range d.Nodes {
		u.Speeds[n.Slot] = n.Speed
	}
	return u
}

func (a *station) profileKey(d board) string {
	h := sha256.New()
	for _, t := range d.Tiles {
		id := a.id
		for _, m := range a.Trusted {
			if m.Slot == t.Slot {
				id = m.Device.ID
				break
			}
		}
		fmt.Fprintf(h, "%s/%q/%dx%d\n", id, t.Monitor.Key, t.Monitor.Width, t.Monitor.Height)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}
func setPlaces(d *board, places []placement) bool {
	if len(d.Tiles) != len(places) {
		return false
	}
	for i, t := range d.Tiles {
		w, h := t.Monitor.dimensions()
		p := places[i]
		if p.W < w/2 || p.W > w*2 || p.H < h/2 || p.H > h*2 {
			return false
		}
		d.Tiles[i].Place = p
	}
	return d.valid() && d.reachable()
}

// 默认保持同一系统各副屏相对主屏的方向。不同电脑的屏幕组从左到右紧靠。
func (d *board) appendMonitors(n node, ms []monitor) {
	x := 0
	for _, t := range d.Tiles {
		x = max(x, t.Place.X+t.Place.W)
	}
	start := len(d.Tiles)
	left := 0
	for i, m := range ms {
		w, h := m.dimensions()
		p := placement{W: w, H: h}
		if i > 0 {
			main := d.Tiles[start]
			switch {
			case m.Left+m.Width <= main.Monitor.Left:
				p.X = -w
			case m.Left >= main.Monitor.Left+main.Monitor.Width:
				p.X = main.Place.W
			case m.Top+m.Height <= main.Monitor.Top:
				p.Y = -h
			default:
				p.Y = main.Place.H
			}
			for _, other := range d.Tiles[start:] {
				if p.overlaps(other.Place) {
					// 同一侧存在多台屏幕时，顺序相接，确保没有重叠。
					p.Y = 0
					p.X = 0
					for _, s := range d.Tiles[start:] {
						p.X = max(p.X, s.Place.X+s.Place.W)
					}
					break
				}
			}
		}
		left = min(left, p.X)
		d.Tiles = append(d.Tiles, tile{Slot: n.Slot, Monitor: m, Place: p, Speed: n.Speed})
	}
	for i := start; i < len(d.Tiles); i++ {
		d.Tiles[i].Place.X += x - left
	}
}

func (a *station) makeDeskLocked() board {
	self := node{Slot: 1, Name: a.name, Platform: a.platform, Online: true, Ready: a.ready, Speed: a.Speed}
	if a.keyDst.send != nil {
		self.KeyID = a.id
	}
	d := board{Revision: a.revision, Rules: a.Rules, Nodes: []node{self}}
	d.appendMonitors(self, a.monitors)
	if a.Guest {
		return d
	}
	for _, m := range a.Trusted {
		l := a.links[m.Device.ID]
		n := node{Slot: m.Slot, Name: m.Device.Name, Platform: m.Device.Platform, Speed: m.Speed}
		if l != nil && l.online && l.ctx.Err() == nil {
			n.Online, n.Ready = true, l.ready
			if l.keys {
				n.KeyID = m.Device.ID
			}
			if n.Ready {
				d.appendMonitors(n, l.monitors)
				d.FullEdgeReady = l.fullEdge && len(a.Trusted) == 1 && len(d.Tiles) == 2 && a.ready
			}
		}
		d.Nodes = append(d.Nodes, n)
	}
	key := a.profileKey(d)
	for _, saved := range a.Profiles {
		if saved.Key != key {
			continue
		}
		copyDesk := d
		copyDesk.Tiles = slices.Clone(d.Tiles)
		if setPlaces(&copyDesk, saved.Places) {
			return copyDesk
		}
	}
	// 尚无专属布局时沿用上一次在线的屏幕位置，离线设备留下的空位可直接跨越。
	if len(a.desk.Tiles) > 0 {
		reused := d
		reused.Tiles = slices.Clone(d.Tiles)
		for i, t := range d.Tiles {
			for _, prev := range a.desk.Tiles {
				if prev.Slot == t.Slot && prev.Monitor == t.Monitor {
					reused.Tiles[i].Place = prev.Place
					break
				}
			}
		}
		if reused.valid() && reused.reachable() {
			return reused
		}
	}
	return d
}
func (a *station) changeLayout(u layoutEdit) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.Guest || u.Revision != a.desk.Revision {
		return errors.New("staleLayout")
	}
	if a.turn.Seq != 0 || a.capture.remote() || a.dst.active {
		return errors.New("returnLocal")
	}
	before := editBoard(a.desk)
	if u.Step == "" && !u.Reset && u.Rules == before.Rules && slices.Equal(u.Places, before.Places) && maps.Equal(u.Speeds, before.Speeds) {
		return nil
	}
	history := a.history
	u, err := history.change(u, before)
	if err != nil {
		return err
	}
	cfg := a.settings
	cfg.Trusted = slices.Clone(cfg.Trusted)
	cfg.Profiles = slices.Clone(cfg.Profiles)
	key := a.profileKey(a.desk)
	cfg.Profiles = slices.DeleteFunc(cfg.Profiles, func(p profile) bool { return p.Key == key })
	if !u.Reset {
		check := a.desk
		check.Tiles = slices.Clone(check.Tiles)
		if !setPlaces(&check, u.Places) || !u.Rules.valid() || len(u.Speeds) != len(cfg.Trusted)+1 {
			return errors.New("layoutInvalid")
		}
		cfg.Profiles = append(cfg.Profiles, profile{Key: key, Places: slices.Clone(u.Places)})
		if len(cfg.Profiles) > 64 {
			cfg.Profiles = cfg.Profiles[1:]
		}
		cfg.Rules, cfg.Speed = u.Rules, u.Speeds[1]
		for i, m := range cfg.Trusted {
			cfg.Trusted[i].Speed = u.Speeds[m.Slot]
		}
	} else {
		cfg.Rules, cfg.Speed = defaultRules(), 100
		for i := range cfg.Trusted {
			cfg.Trusted[i].Speed = 100
		}
	}
	if !cfg.valid() {
		return errors.New("layoutInvalid")
	}
	if err := a.save(cfg); err != nil {
		return errors.New("layoutSaveError")
	}
	if u.Reset {
		a.desk = board{}
	}
	a.rebuildLocked()
	a.history = history
	return nil
}
