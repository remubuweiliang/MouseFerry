package main

import (
	"math"
	"math/bits"
	"time"
)

type winSource struct {
	buttons          uint8
	last             point
	before, position point
	tracked          bool
	origin           monitor
	side             int
}

// 归位点不算实体鼠标采样，也不能继承上一次向边缘的推力。
func (s *winSource) reposition(from, to point, origin monitor, side int) {
	*s = winSource{buttons: s.buttons, before: from, position: to, origin: origin, side: side}
}

func (s *winSource) parked() bool { return s.origin.Width != 0 }

// 归位期间，排队中的移动可能还相对旧位置。首个以中心为原点的报文到达后只使用新原点。
func (s *winSource) parkOrigin(at, prev point) point {
	if at == s.position {
		s.before = s.position
		return at
	}
	if s.before == s.position {
		return prev
	}
	// 只认刚跨过的那条边。沿边斜移时正交坐标可能已变，屏内的大幅移动仍以中心为原点。
	m := s.origin
	if at == s.before || s.side == right && at.x >= m.Left+m.Width-1 || s.side == left && at.x <= m.Left ||
		s.side == bottom && at.y >= m.Top+m.Height-1 || s.side == top && at.y <= m.Top {
		return s.before
	}
	s.before = s.position
	return s.position
}

func (s *winSource) handle(c *capture, msg uint32, at, prev point, data, flags uint32) bool {
	e, ok := s.decode(msg, at, prev, data, flags)
	if !ok || !c.event(e) {
		return false
	}
	// 钩子拦截后候选位置不会生效。归位执行前的下一条移动仍应相对系统指针计算。
	if !s.parked() {
		*s = winSource{buttons: s.buttons}
	}
	return true
}

// MSLLHOOKSTRUCT 包含系统加速后的目标位置。被拦截的移动以实际指针位置为基准。
func (s *winSource) decode(msg uint32, at, prev point, data, flags uint32) (input, bool) {
	if flags&3 != 0 {
		if msg == 0x0200 && !s.parked() {
			*s = winSource{buttons: s.buttons}
		}
		return input{}, false
	}
	e := input{x: at.x, y: at.y}
	switch msg {
	case 0x0200:
		if s.parked() {
			prev = s.parkOrigin(at, prev)
		} else {
			// 返回本机的归位回显不能解除防折返保护。
			if !s.tracked && s.before != s.position && at == s.position {
				return e, true
			}
			// 钩子坐标与 GetCursorPos 可能在某一轴上已经相同。用上一条本机坐标恢复该轴的真实移动。
			if s.tracked {
				if at.x == prev.x {
					prev.x = s.position.x
				}
				if at.y == prev.y {
					prev.y = s.position.y
				}
			}
			s.position, s.tracked = at, true
		}
		e.dx, e.dy = at.x-prev.x, at.y-prev.y
		e.knownStart = !s.parked() && at != prev
		// Windows 有时返回被桌面边界截断的位置。仅在连续的完全静止报文中延续向外推力。
		if !s.parked() && e.dx == 0 && e.dy == 0 {
			e.dx, e.dy = s.last.x, s.last.y
			e.edgeOnly = true
		} else {
			s.last = point{e.dx, e.dy}
		}
	case 0x0201, 0x0202:
		e.button, e.down = 1, msg == 0x0201
	case 0x0204, 0x0205:
		e.button, e.down = 2, msg == 0x0204
	case 0x0207, 0x0208:
		e.button, e.down = 3, msg == 0x0207
	case 0x020b, 0x020c:
		e.button, e.down = 3+int(data>>16), msg == 0x020b
		if e.button != 4 && e.button != 5 {
			return input{}, false
		}
	case 0x020a:
		e.wheelY = int(int16(data >> 16))
	case 0x020e:
		e.wheelX = int(int16(data >> 16))
	default:
		return input{}, false
	}
	if e.button != 0 {
		mask := uint8(1 << (e.button - 1))
		if e.down {
			s.buttons |= mask
		} else {
			s.buttons &^= mask
		}
		s.last = point{}
		if !s.parked() {
			s.position, s.tracked = at, true
		}
	}
	e.held = s.buttons != 0
	return e, true
}

const (
	mouseMove = iota
	mouseDown
	mouseUp
	mouseDrag
	mouseWheel
)

type macEvent struct {
	point
	kind, button, clicks int
	vertical, horizontal int
}
type macSource struct {
	at, pressed point
	buttons     uint8
	click       int
	lastButton  int
	lastClick   time.Time
}

func (e mouseInput) location(origin point, extent size) point {
	return point{origin.x + int(int64(e.DX)*int64(extent.Width)>>16), origin.y + int(int64(e.DY)*int64(extent.Height)>>16)}
}
func scrollPoints(d int32) int {
	if d == 0 {
		return 0
	}
	if d < 0 {
		return -max(1, int(math.Round(-float64(d)/3)))
	}
	return max(1, int(math.Round(float64(d)/3)))
}
func (s *macSource) translate(e mouseInput, origin point, extent size, now time.Time, interval time.Duration) macEvent {
	v := macEvent{point: s.at}
	switch {
	case e.Flags&1 != 0:
		s.at = e.location(origin, extent)
		v.point = s.at
		if s.buttons != 0 {
			v.kind, v.button, v.clicks = mouseDrag, bits.TrailingZeros8(s.buttons), s.click
		}
	case e.Flags == 0x800:
		v.kind, v.vertical = mouseWheel, scrollPoints(int32(e.Data))
	case e.Flags == 0x1000:
		v.kind, v.horizontal = mouseWheel, -scrollPoints(int32(e.Data))
	default:
		switch e.Flags {
		case 2, 4:
			v.button = 0
		case 8, 16:
			v.button = 1
		case 32, 64:
			v.button = 2
		case 128, 256:
			v.button = 2 + int(e.Data)
		}
		if e.Flags&(2|8|32|128) != 0 {
			v.kind = mouseDown
			if s.lastButton == v.button && now.Sub(s.lastClick) <= interval && math.Hypot(float64(s.at.x-s.pressed.x), float64(s.at.y-s.pressed.y)) <= 4 {
				s.click++
			} else {
				s.click = 1
			}
			s.lastClick, s.lastButton, s.pressed = now, v.button, s.at
			s.buttons |= 1 << v.button
		} else {
			v.kind = mouseUp
			s.buttons &^= 1 << v.button
		}
		v.clicks = s.click
	}
	return v
}
