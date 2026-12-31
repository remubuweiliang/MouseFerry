package main

import (
	"math"
	"time"
)

type input struct {
	x, y, dx, dy   int
	button         int
	down, held     bool
	knownStart     bool
	edgeOnly       bool
	wheelX, wheelY int
}
type packet struct {
	generation uint64    // 仅本机队列使用，重连后拒绝上一条连接的残留事件。
	Type       string    `json:"type"`
	Echo       uint64    `json:"echo,omitempty"`
	Keys       bool      `json:"keys,omitempty"`
	KeyPeers   []string  `json:"key_peers,omitempty"`
	KeyMask    uint8     `json:"key_mask,omitempty"`
	Key        uint8     `json:"key,omitempty"`
	Down       bool      `json:"down,omitempty"`
	Name       string    `json:"name,omitempty"`
	Platform   string    `json:"platform,omitempty"`
	Displays   []monitor `json:"displays,omitempty"`
	Ready      bool      `json:"ready,omitempty"`
	Desk       *board    `json:"desk,omitempty"`
	Revision   uint64    `json:"revision,omitempty"`
	Seq        uint64    `json:"seq,omitempty"`
	From       int       `json:"from,omitempty"`
	To         int       `json:"to,omitempty"`
	X          int       `json:"x,omitempty"`
	Y          int       `json:"y,omitempty"`
	Buttons    uint8     `json:"buttons,omitempty"`
	WheelX     int       `json:"wheel_x,omitempty"`
	WheelY     int       `json:"wheel_y,omitempty"`
}
type action struct {
	eat, enter, leave bool
	warp              point
	depart, frame     packet
}

type pointer struct {
	desk                    board
	self, origin, current   int
	remote                  bool
	fallback                point
	x, y                    float64
	buttons                 uint8
	contact, last, cooldown time.Time
	push, edge, source      int
	seq                     uint64
}

func newPointer(d board, self int) *pointer {
	return &pointer{desk: d, self: self, origin: -1, current: -1}
}

func touching(m monitor, e input) (int, int, float64, int) {
	x, y := e.x-m.Left, e.y-m.Top
	switch {
	case x == m.Width-1 && e.dx > 0:
		return right, e.dx, float64(y) / float64(m.Height-1), min(y, m.Height-1-y)
	case x == 0 && e.dx < 0:
		return left, -e.dx, float64(y) / float64(m.Height-1), min(y, m.Height-1-y)
	case y == m.Height-1 && e.dy > 0:
		return bottom, e.dy, float64(x) / float64(m.Width-1), min(x, m.Width-1-x)
	case y == 0 && e.dy < 0:
		return top, -e.dy, float64(x) / float64(m.Width-1), min(x, m.Width-1-x)
	}
	return -1, 0, 0, 0
}
func edgePoint(m monitor, side int, f float64, inset int) point {
	x := int(math.Round(f * float64(m.Width-1)))
	y := int(math.Round(f * float64(m.Height-1)))
	switch side {
	case right:
		x = inset
	case left:
		x = m.Width - 1 - inset
	case bottom:
		y = inset
	case top:
		y = m.Height - 1 - inset
	}
	return point{m.Left + x, m.Top + y}
}
func (p *pointer) home() point {
	m := p.desk.Tiles[p.origin].Monitor
	return point{m.Left + (m.Width-1)/2, m.Top + (m.Height-1)/2}
}

func (p *pointer) handle(e input, now time.Time) action {
	if p.remote {
		return p.move(e, now)
	}
	rawX, rawY := e.x, e.y
	fromX, fromY := e.x-e.dx, e.y-e.dy
	i := p.desk.at(p.self, e.x, e.y)
	// 低级鼠标钩子可能先收到越界的候选位置。只有位移起点确实落在本机时才投影回边缘。
	if i < 0 {
		i = p.desk.at(p.self, fromX, fromY)
		if i >= 0 {
			m := p.desk.Tiles[i].Monitor
			e.x = min(m.Left+m.Width-1, max(m.Left, e.x))
			e.y = min(m.Top+m.Height-1, max(m.Top, e.y))
		}
	}
	if i < 0 || e.held || e.button != 0 {
		p.contact = time.Time{}
		return action{}
	}
	m := p.desk.Tiles[i].Monitor
	if now.Before(p.cooldown) {
		// Windows 可能从归位点一步越过边界。仅真实的屏内起点可以解除保护，静止时复用的位移不算。
		inside := func(x, y int) bool {
			return x > m.Left && x < m.Left+m.Width-1 && y > m.Top && y < m.Top+m.Height-1
		}
		startedInside := e.knownStart && inside(fromX, fromY)
		if (e.dx == 0 && e.dy == 0) || !(inside(e.x, e.y) || startedInside) {
			return action{}
		}
		p.cooldown = time.Time{}
	}
	side, push, f, corner := touching(m, e)
	r := p.desk.Rules
	if side < 0 || corner < min(r.Corner, min(m.Width, m.Height)/4) {
		p.contact = time.Time{}
		return action{}
	}
	j, pos := p.desk.next(i, side, f)
	if j < 0 || p.desk.Tiles[j].Slot == p.self {
		p.contact = time.Time{}
		return action{}
	}
	// Windows 到边界时可能只报告最后一个像素。首帧也要计入推力。
	if p.contact.IsZero() || p.edge != side || p.source != i || now.Sub(p.last) > max(180*time.Millisecond, time.Duration(r.Dwell+150)*time.Millisecond) {
		p.contact, p.edge, p.source, p.push = now, side, i, 0
	}
	p.last = now
	p.push += push
	if p.push < r.Push || now.Sub(p.contact) < time.Duration(r.Dwell)*time.Millisecond {
		return action{}
	}
	p.contact = time.Time{}
	p.origin = i
	p.fallback = edgePoint(m, side^1, f, 10)
	// Windows 有时直接给出边界外的候选位置。只保留可验证的越界距离，不能把屏内的整段位移算两遍。
	inset := 6
	if e.knownStart && (rawX != e.x || rawY != e.y) {
		t := p.desk.Tiles[j]
		dx, dy := scaledDelta(p.desk.Tiles[i], t, rawX-e.x, rawY-e.y)
		if side < bottom {
			inset = max(inset, min(t.Monitor.Width-1, int(math.Round(math.Abs(dx)))))
		} else {
			inset = max(inset, min(t.Monitor.Height-1, int(math.Round(math.Abs(dy)))))
		}
	}
	return p.cross(j, side, pos, inset, now)
}

func (p *pointer) cross(j, side int, f float64, inset int, now time.Time) action {
	t := p.desk.Tiles[j]
	if t.Slot == p.self {
		a := action{eat: true, leave: true, warp: edgePoint(t.Monitor, side, f, 10), frame: p.position("leave")}
		p.remote = false
		p.cooldown = now.Add(150 * time.Millisecond)
		return a
	}
	a := action{eat: true, enter: true}
	if p.remote {
		if p.desk.Tiles[p.current].Slot != t.Slot {
			a.depart = p.position("leave")
		} else {
			a.enter = false
		}
	} else {
		a.warp = p.home()
	}
	if a.enter {
		p.seq++
	}
	at := edgePoint(t.Monitor, side, f, inset)
	p.remote, p.current = true, j
	p.x, p.y = float64(at.x-t.Monitor.Left), float64(at.y-t.Monitor.Top)
	if a.enter {
		a.frame = p.position("enter")
	} else {
		a.frame = p.position("pointer")
	}
	return a
}
func (p *pointer) position(kind string) packet {
	t := p.desk.Tiles[p.current]
	return packet{Type: kind, To: t.Slot, Revision: p.desk.Revision, Seq: p.seq, X: t.Monitor.Left + int(math.Round(p.x)), Y: t.Monitor.Top + int(math.Round(p.y)), Buttons: p.buttons}
}

// 先转成毫米，再换算成目标桌面坐标。小数保留到发包时才取整。
func scaledDelta(s, t tile, x, y int) (float64, float64) {
	k := float64(t.Speed) / 100
	dx := float64(x) * float64(s.Place.W) * float64(t.Monitor.Width) / (float64(s.Monitor.Width) * float64(t.Place.W)) * k
	dy := float64(y) * float64(s.Place.H) * float64(t.Monitor.Height) / (float64(s.Monitor.Height) * float64(t.Place.H)) * k
	return dx, dy
}
func (p *pointer) move(e input, now time.Time) action {
	if e.button >= 1 && e.button <= 5 {
		mask := uint8(1 << (e.button - 1))
		if e.down {
			p.buttons |= mask
		} else {
			p.buttons &^= mask
		}
	}
	s, t := p.desk.Tiles[p.origin], p.desk.Tiles[p.current]
	dx, dy := scaledDelta(s, t, e.dx, e.dy)
	x, y := p.x+dx, p.y+dy
	w, h := float64(t.Monitor.Width-1), float64(t.Monitor.Height-1)
	p.x, p.y = min(w, max(0, x)), min(h, max(0, y))
	if p.buttons == 0 && e.button == 0 {
		side, f := -1, 0.0
		switch {
		case dx < 0 && x <= 0:
			side, f = left, p.y/h
		case dx > 0 && x >= w:
			side, f = right, p.y/h
		case dy < 0 && y <= 0:
			side, f = top, p.x/w
		case dy > 0 && y >= h:
			side, f = bottom, p.x/w
		}
		if side >= 0 {
			if j, pos := p.desk.next(p.current, side, f); j >= 0 {
				return p.cross(j, side, pos, 6, now)
			}
		}
	}
	f := p.position("pointer")
	f.WheelX, f.WheelY = e.wheelX, e.wheelY
	if p.desk.Rules.Reverse {
		f.WheelX, f.WheelY = -f.WheelX, -f.WheelY
	}
	return action{eat: true, frame: f}
}
