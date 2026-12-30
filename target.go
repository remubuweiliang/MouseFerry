package main

import "errors"

// Windows x64/ARM64 的 INPUT + MOUSEINPUT 布局。程序只发送鼠标事件。
type mouseInput struct {
	Kind              uint32
	_                 uint32
	DX, DY            int32
	Data, Flags, Time uint32
	Extra             uintptr
}
type target struct {
	screen  size
	send    func([]mouseInput) error
	active  bool
	buttons uint8
}

// 使用像素中心，避免 4K 屏幕右、下边缘的取整偏差。
func absolute(pixel, extent int) int32 { return int32((int64(pixel)*65536 + 32768) / int64(extent)) }

func buttonEvents(events []mouseInput, from, to uint8) []mouseInput {
	for i, flags := range [...]uint32{0x02, 0x08, 0x20, 0x80, 0x80} {
		mask := uint8(1 << i)
		if (from^to)&mask == 0 {
			continue
		}
		if to&mask == 0 {
			flags <<= 1
		}
		var data uint32
		if i >= 3 {
			data = uint32(i - 2)
		}
		events = append(events, mouseInput{Flags: flags, Data: data})
	}
	return events
}

func (t *target) move(x, y int) mouseInput {
	return mouseInput{Flags: 0x8001, DX: absolute(x, t.screen.Width), DY: absolute(y, t.screen.Height)}
}

func (t *target) apply(p packet) error {
	if p.Type == "leave" && t.active {
		if err := t.release(); err != nil {
			return err
		}
		// 回到 Mac 时收起第二个箭头。避免全局隐藏 Windows 指针，保留本地鼠标控制。
		return t.send([]mouseInput{t.move(t.screen.Width-1, t.screen.Height/2)})
	}
	if !(p.Type == "enter" && !t.active && p.Buttons == 0 && p.WheelX == 0 && p.WheelY == 0 || p.Type == "pointer" && t.active) ||
		p.X < 0 || p.X >= t.screen.Width || p.Y < 0 || p.Y >= t.screen.Height || p.Buttons > 31 ||
		p.WheelX < -32767 || p.WheelX > 32767 || p.WheelY < -32767 || p.WheelY > 32767 {
		return errors.New("无效的鼠标事件")
	}
	seq := make([]mouseInput, 1, 8)
	seq[0] = t.move(p.X, p.Y)
	seq = buttonEvents(seq, t.buttons, p.Buttons)
	if p.WheelY != 0 {
		seq = append(seq, mouseInput{Flags: 0x0800, Data: uint32(p.WheelY)})
	}
	if p.WheelX != 0 {
		seq = append(seq, mouseInput{Flags: 0x1000, Data: uint32(p.WheelX)})
	}
	t.active = true
	// SendInput 可能只处理部分事件，失败后的清理须涵盖新、旧两组按键。
	t.buttons |= p.Buttons
	if err := t.send(seq); err != nil {
		return err
	}
	t.buttons = p.Buttons
	return nil
}
func (t *target) release() error {
	t.active = false
	if t.buttons != 0 {
		if err := t.send(buttonEvents(nil, t.buttons, 0)); err != nil {
			return err
		}
		t.buttons = 0
	}
	return nil
}
