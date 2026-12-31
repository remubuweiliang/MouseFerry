package main

// 仅在共享期间跟踪尚未松开的键。按下和松开必须在同一台电脑，
// 跨屏时系统自动重复的按键不能落到下一台电脑。
type keySource struct {
	watch, here bool
	to          int
	epoch       uint64
	held        [256]uint8
}

const (
	keySent    = 1
	keyUntilUp = 2
	keyLocal   = 3
)

func (k *keySource) local() {
	if k.to != 0 {
		for i, v := range k.held {
			if v == keySent {
				k.held[i] = keyUntilUp
			}
		}
	}
	k.to = 0
	k.here = true
}
func (k *keySource) focus(self, to int, watch bool, epoch uint64) {
	k.local()
	k.watch = watch
	k.here = to == self
	k.epoch = epoch
	if watch && to != self {
		k.to = to
	}
}
func (c *capture) focus(self, to int, watch bool, epoch uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.keys.focus(self, to, watch, epoch)
}
func (c *capture) key(k uint8, down bool) bool {
	if !validKey(k) {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	s := &c.keys
	if state := s.held[k]; state == keyUntilUp || state == keyLocal {
		if !down {
			s.held[k] = 0
		}
		return state == keyUntilUp
	}
	if c.p != nil && s.watch && s.to == 0 && down {
		s.held[k] = keyLocal
		return false
	}
	if c.p == nil || s.to == 0 || !down && s.held[k] != keySent {
		return false
	}
	// 远端控制时 Ctrl + Option/Alt + M 也必须能在来源机暂停。
	if down && k == keyM && (s.held[keyCtrl] == keySent || s.held[keyRCtrl] == keySent) && (s.held[keyAlt] == keySent || s.held[keyRAlt] == keySent) {
		s.local()
		s.held[k] = keyUntilUp
		if c.emergency != nil {
			c.emergency()
		}
		return true
	}
	if !c.enqueue(packet{Type: "key", Revision: c.p.desk.Revision, Seq: s.epoch, To: s.to, Key: k, Down: down}) {
		s.local()
		c.cancel()
		return true
	}
	if down {
		s.held[k] = keySent
	} else {
		s.held[k] = 0
	}
	return true
}
