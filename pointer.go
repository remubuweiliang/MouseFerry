package main

import (
	"math"
	"time"
)

type size struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}
type point struct{ x, y int }

// Offset 是两块屏幕中心沿接缝方向的偏移，占 Mac 对应边长的百分比。
type layout struct {
	Side    string `json:"side"`
	Offset  int    `json:"offset"`
	Scale   int    `json:"scale"`
	Speed   int    `json:"speed"`
	Reverse bool   `json:"reverse"`
}
type input struct {
	x, y, dx, dy   int
	button         int
	down, held     bool
	wheelX, wheelY int
}
type packet struct {
	Type    string `json:"type"`
	Name    string `json:"name,omitempty"`
	Screen  *size  `json:"screen,omitempty"`
	X       int    `json:"x,omitempty"`
	Y       int    `json:"y,omitempty"`
	Buttons uint8  `json:"buttons,omitempty"`
	WheelX  int    `json:"wheel_x,omitempty"`
	WheelY  int    `json:"wheel_y,omitempty"`
}
type action struct {
	eat, enter, leave bool
	warp              point
	frame             packet
}

func (s size) valid() bool {
	return s.Width >= 100 && s.Height >= 100 && s.Width <= 32768 && s.Height <= 32768
}
func defaultLayout() layout { return layout{Side: "right", Scale: 100, Speed: 125} }
func (l layout) valid() bool {
	switch l.Side {
	case "left", "top", "right", "bottom":
	default:
		return false
	}
	// 至少保留 12% 的公共边，避免拖动后鼠标无法回程。
	limit := (100+l.Scale)/2 - 12
	return l.Scale >= 50 && l.Scale <= 160 && l.Offset >= -limit && l.Offset <= limit && l.Speed >= 50 && l.Speed <= 300
}

func (l layout) start() float64 { return float64(100-l.Scale+2*l.Offset) / 200 }
func unit(f float64) (float64, bool) {
	return max(0, min(1, f)), f >= -1e-9 && f <= 1+1e-9
}
func (l layout) toPeer(f float64) (float64, bool) {
	return unit((f - l.start()) * 100 / float64(l.Scale))
}
func (l layout) toLocal(f float64) (float64, bool) { return unit(l.start() + f*float64(l.Scale)/100) }

// 统一成从 Mac 指向 Windows 的纵深，以及沿接缝从上到下或从左到右的位置。
type basis struct {
	vertical, flip bool
	depth, span    int
}

func (l layout) basis(s size) basis {
	b := basis{l.Side == "top" || l.Side == "bottom", l.Side == "top" || l.Side == "left", s.Width - 1, s.Height - 1}
	if b.vertical {
		b.depth, b.span = b.span, b.depth
	}
	return b
}
func (b basis) axes(x, y int) (int, int) {
	if b.vertical {
		x, y = y, x
	}
	if b.flip {
		x = b.depth - x
	}
	return x, y
}
func (b basis) delta(dx, dy int) (int, int) {
	if b.vertical {
		dx, dy = dy, dx
	}
	if b.flip {
		dx = -dx
	}
	return dx, dy
}
func (b basis) center() point { return b.xy(b.depth/2, b.span/2) }
func (b basis) xy(d, u int) point {
	if b.flip {
		d = b.depth - d
	}
	if b.vertical {
		return point{u, d}
	}
	return point{d, u}
}

type pointer struct {
	layout
	local, peer       basis
	remote            bool
	depth, along      float64
	buttons           uint8
	contact, cooldown time.Time
	push              int
}

func newPointer(l layout, local, peer size) *pointer {
	return &pointer{layout: l, local: l.basis(local), peer: l.basis(peer)}
}

func (p *pointer) handle(e input, now time.Time) action {
	dd, du := p.local.delta(e.dx, e.dy)
	if !p.remote {
		d, u := p.local.axes(e.x, e.y)
		v, shared := p.toPeer(float64(u) / float64(p.local.span))
		if !shared || d < p.local.depth-1 || d > p.local.depth+1 || u < 0 || u > p.local.span || dd <= 0 || e.held || e.button != 0 || now.Before(p.cooldown) {
			p.contact = time.Time{}
			return action{}
		}
		// 首次触边仍可操作菜单、滚动条或 Dock，继续向外推才接管。
		if p.contact.IsZero() || now.Sub(p.contact) > 180*time.Millisecond {
			p.contact = now
			p.push = 0
			return action{}
		}
		p.push += dd
		if p.push < 4 {
			return action{}
		}
		p.contact = time.Time{}
		p.remote = true
		p.depth, p.along = 6, v*float64(p.peer.span)
		return action{eat: true, enter: true, warp: p.local.center(), frame: p.position("enter")}
	}
	if e.button >= 1 && e.button <= 5 {
		mask := uint8(1 << (e.button - 1))
		if e.down {
			p.buttons |= mask
		} else {
			p.buttons &^= mask
		}
	}
	speed := float64(p.Speed) / 100
	p.along = max(0, min(float64(p.peer.span), p.along+float64(du)*speed))
	p.depth += float64(dd) * speed
	if p.depth < 0 && p.buttons == 0 && e.button == 0 {
		if v, shared := p.toLocal(p.along / float64(p.peer.span)); shared {
			p.remote = false
			p.cooldown = now.Add(150 * time.Millisecond)
			return action{eat: true, leave: true, warp: p.local.xy(p.local.depth-10, int(math.Round(v*float64(p.local.span)))), frame: packet{Type: "leave"}}
		}
	}
	p.depth = max(0, min(float64(p.peer.depth), p.depth))
	f := p.position("pointer")
	f.WheelX, f.WheelY = e.wheelX, e.wheelY
	if p.Reverse {
		f.WheelX, f.WheelY = -f.WheelX, -f.WheelY
	}
	return action{eat: true, frame: f}
}

func (p *pointer) position(kind string) packet {
	xy := p.peer.xy(int(math.Round(p.depth)), int(math.Round(p.along)))
	return packet{Type: kind, X: xy.x, Y: xy.y, Buttons: p.buttons}
}
