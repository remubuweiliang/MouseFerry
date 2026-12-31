package main

// 协议只传物理键的 USB HID 编号。字符、输入法和剪贴板都由目标系统处理。
// Windows 扫描码高位标记 E0 扩展键。锁定键、系统电源键和媒体键保留在本机。
const (
	keyC        uint8 = 6
	keyM        uint8 = 16
	keyV        uint8 = 25
	keyCtrl     uint8 = 224
	keyShift    uint8 = 225
	keyAlt      uint8 = 226
	keyCommand  uint8 = 227
	keyRCtrl    uint8 = 228
	keyRShift   uint8 = 229
	keyRAlt     uint8 = 230
	keyRCommand uint8 = 231
)

var codes = [256]struct{ mac, win uint8 }{
	// A–Z
	4: {0x00, 0x1e}, {0x0b, 0x30}, {0x08, 0x2e}, {0x02, 0x20}, {0x0e, 0x12}, {0x03, 0x21},
	{0x05, 0x22}, {0x04, 0x23}, {0x22, 0x17}, {0x26, 0x24}, {0x28, 0x25}, {0x25, 0x26},
	{0x2e, 0x32}, {0x2d, 0x31}, {0x1f, 0x18}, {0x23, 0x19}, {0x0c, 0x10}, {0x0f, 0x13},
	{0x01, 0x1f}, {0x11, 0x14}, {0x20, 0x16}, {0x09, 0x2f}, {0x0d, 0x11}, {0x07, 0x2d},
	{0x10, 0x15}, {0x06, 0x2c},
	// 1–0、回车、Esc、退格、Tab、空格、标点
	30: {0x12, 0x02}, {0x13, 0x03}, {0x14, 0x04}, {0x15, 0x05}, {0x17, 0x06},
	{0x16, 0x07}, {0x1a, 0x08}, {0x1c, 0x09}, {0x19, 0x0a}, {0x1d, 0x0b},
	40: {0x24, 0x1c}, {0x35, 0x01}, {0x33, 0x0e}, {0x30, 0x0f}, {0x31, 0x39},
	{0x1b, 0x0c}, {0x18, 0x0d}, {0x21, 0x1a}, {0x1e, 0x1b}, {0x2a, 0x2b},
	51: {0x29, 0x27}, {0x27, 0x28}, {0x32, 0x29}, {0x2b, 0x33}, {0x2f, 0x34}, {0x2c, 0x35},
	// F1–F12、导航、方向键
	58: {0x7a, 0x3b}, {0x78, 0x3c}, {0x63, 0x3d}, {0x76, 0x3e}, {0x60, 0x3f}, {0x61, 0x40},
	{0x62, 0x41}, {0x64, 0x42}, {0x65, 0x43}, {0x6d, 0x44}, {0x67, 0x57}, {0x6f, 0x58},
	73: {0x72, 0xd2}, {0x73, 0xc7}, {0x74, 0xc9}, {0x75, 0xd3}, {0x77, 0xcf}, {0x79, 0xd1},
	{0x7c, 0xcd}, {0x7b, 0xcb}, {0x7d, 0xd0}, {0x7e, 0xc8},
	// 数字键盘及左右修饰键
	84: {0x4b, 0xb5}, {0x43, 0x37}, {0x4e, 0x4a}, {0x45, 0x4e}, {0x4c, 0x9c},
	{0x53, 0x4f}, {0x54, 0x50}, {0x55, 0x51}, {0x56, 0x4b}, {0x57, 0x4c},
	{0x58, 0x4d}, {0x59, 0x47}, {0x5b, 0x48}, {0x5c, 0x49}, {0x52, 0x52}, {0x41, 0x53},
	100: {0x0a, 0x56},
	224: {0x3b, 0x1d}, {0x38, 0x2a}, {0x3a, 0x38}, {0x37, 0xdb},
	{0x3e, 0x9d}, {0x3c, 0x36}, {0x3d, 0xb8}, {0x36, 0xdc},
}
var macToKey, winToKey [256]uint8

func init() {
	for i, c := range codes {
		if c.win != 0 {
			macToKey[c.mac] = uint8(i)
			winToKey[c.win] = uint8(i)
		}
	}
}
func validKey(k uint8) bool    { return codes[k].win != 0 }
func fromMac(code uint8) uint8 { return macToKey[code] }
func fromWin(code uint8) uint8 { return winToKey[code] }
func macCode(k uint8) uint8    { return codes[k].mac }
func winCode(k uint8) uint8    { return codes[k].win }

type keyStroke struct {
	Key, Mods    uint8
	Down, Repeat bool
}

type keyboardTarget struct {
	send  func(keyStroke) error
	owner int
	mods  uint8
	held  [256]uint8
	sent  [256]bool
}

func (t *keyboardTarget) emit(k uint8, down bool) error {
	var mods uint8
	for m := keyCtrl; m <= keyRCommand; m++ {
		if m == k && down || m != k && t.sent[m] {
			mods |= 1 << (m - keyCtrl)
		}
	}
	err := t.send(keyStroke{Key: k, Down: down, Mods: mods, Repeat: down && t.sent[k]})
	if err == nil {
		t.sent[k] = down
		t.mods = mods
	}
	return err
}

// Windows 的 Ctrl 在编辑快捷键中对应 Command，配合方向键等仍保留 Ctrl。
func editShortcut(k uint8) bool {
	switch k {
	case 4, 5, 6, 9, 12, 14, 15, 17, 18, 19, 21, 22, 23, 24, 25, 26, 27, 29: // A B C F I K L N O P R S T U V W X Z
		return true
	}
	return false
}

const deferredCtrl = 255

func (t *keyboardTarget) anyRegularKey() bool {
	for _, v := range t.held[:keyCtrl] {
		if v != 0 {
			return true
		}
	}
	return false
}
func (t *keyboardTarget) flushCtrl(shortcut bool) error {
	for _, k := range []uint8{keyCtrl, keyRCtrl} {
		current := t.held[k]
		if current == 0 {
			continue
		}
		out := k
		if shortcut {
			out += keyCommand - keyCtrl
		}
		if current == out {
			continue
		}
		if current != deferredCtrl {
			// 按住 Ctrl 连用不同组合键时，只在上一组普通键已松开后切换修饰键。
			if t.anyRegularKey() {
				continue
			}
			if current == k || t.held[current] == 0 {
				if err := t.emit(current, false); err != nil {
					return err
				}
			}
		}
		if !t.sent[out] {
			if err := t.emit(out, true); err != nil {
				return err
			}
		}
		t.held[k] = out
	}
	return nil
}
func (t *keyboardTarget) apply(p packet, from, to string) error {
	k := p.Key
	if !validKey(k) || t.send == nil {
		return errFrame
	}
	if t.owner == 0 && t.sent != [256]bool{} {
		if err := t.release(); err != nil {
			return err
		}
	}
	if t.owner != 0 && p.From != t.owner {
		return nil
	}
	if !p.Down {
		out := t.held[k]
		if out == 0 {
			return nil
		}
		t.held[k] = 0
		if t.held == [256]uint8{} {
			t.owner = 0
		}
		if out == deferredCtrl {
			return nil
		}
		for _, other := range t.held {
			if other == out {
				return nil
			}
		}
		return t.emit(out, false)
	}
	if out := t.held[k]; out != 0 {
		if k >= keyCtrl {
			return nil
		}
		return t.emit(out, true)
	}
	t.owner = p.From
	out := k
	if from == "Windows" && to == "macOS" {
		if k == keyCtrl || k == keyRCtrl {
			t.held[k] = deferredCtrl
			return nil
		}
		if k < keyCtrl {
			if err := t.flushCtrl(editShortcut(k)); err != nil {
				return err
			}
		}
	}
	if from == "macOS" && to == "Windows" && (k == keyCommand || k == keyRCommand) {
		out -= keyCommand - keyCtrl
	}
	if !t.sent[out] {
		if err := t.emit(out, true); err != nil {
			return err
		}
	}
	t.held[k] = out
	return nil
}
func (t *keyboardTarget) release() error {
	t.owner = 0
	clear(t.held[:])
	var first error
	// 先松普通键，最后松修饰键。注入失败后保留未释放的状态，下一次清理继续尝试。
	for k, held := range t.sent {
		if held {
			if err := t.emit(uint8(k), false); err != nil && first == nil {
				first = err
			}
		}
	}
	return first
}
