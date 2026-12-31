package main

import (
	"sync"
	"time"
)

// 仅供本机帮助页排障，进程退出即清零。
type crossingCounts struct {
	Started  uint64 `json:"started"`
	Returned uint64 `json:"returned"`
	Received uint64 `json:"received"`
}

// 系统回调只操作内存队列；任何网络、文件、设备注入均在回调之外执行。
type capture struct {
	mu      sync.Mutex
	p       *pointer
	out     chan<- packet
	cancel  func()
	cursor  func(bool, point)
	inbound packet
	recent  time.Time
	held    uint8
	counts  crossingCounts
}

func (c *capture) arm(p *pointer, out chan<- packet, cancel func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.p, c.out, c.cancel = p, out, cancel
}
func (c *capture) enqueue(f packet) bool {
	select {
	case c.out <- f:
		return true
	default:
		return false
	}
}
func (c *capture) event(e input) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.p == nil {
		return false
	}
	// 系统可能仅刷新指针位置。无实际位移的通知既不抢回控制，也不延长本机优先期。
	if e.dx == 0 && e.dy == 0 && e.button == 0 && e.wheelX == 0 && e.wheelY == 0 {
		return c.p.remote
	}
	now := time.Now()
	if !c.p.remote && e.button >= 1 && e.button <= 5 {
		mask := uint8(1 << (e.button - 1))
		if e.down {
			c.held |= mask
		} else {
			c.held &^= mask
		}
	}
	if c.inbound.Type != "" {
		// 原生输入优先，不吞掉触发收回的按键或第一段移动。
		r := c.inbound
		c.inbound = packet{}
		c.recent = now
		if !c.enqueue(packet{Type: "take", Seq: r.Seq, To: r.From, Revision: r.Revision}) {
			c.cancel()
			c.p = nil
		}
		return false
	}
	if !c.p.remote {
		c.recent = now
	}
	a := c.p.handle(e, now)
	if !a.eat {
		return false
	}
	if a.depart.Type != "" && !c.enqueue(a.depart) || !c.enqueue(a.frame) {
		if a.leave || !a.enter || a.depart.Type != "" {
			c.warp(false, c.p.home())
		}
		c.cancel()
		c.p = nil
		return true
	}
	if a.enter {
		c.recent = time.Time{}
	}
	if a.leave || a.enter && a.depart.Type == "" {
		if a.leave {
			c.counts.Returned++
		} else {
			c.counts.Started++
		}
		c.warp(a.enter, a.warp)
	}
	return true
}
func (c *capture) warp(hide bool, p point) {
	if c.cursor != nil {
		c.cursor(hide, p)
	}
}
func (c *capture) claim(p packet) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.p == nil || c.p.remote || c.held != 0 || c.inbound.Type != "" || time.Since(c.recent) < 250*time.Millisecond {
		return false
	}
	c.inbound = p
	c.counts.Received++
	return true
}
func (c *capture) snapshot() (remote, receiving bool, counts crossingCounts) {
	c.mu.Lock()
	defer c.mu.Unlock()
	receiving = c.inbound.Type != ""
	return receiving || c.p != nil && c.p.remote, receiving, c.counts
}

func (c *capture) receiving() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.inbound.Type != ""
}
func (c *capture) endInbound() {
	c.mu.Lock()
	c.inbound = packet{}
	c.mu.Unlock()
}
func (c *capture) restore(seq uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.p == nil || !c.p.remote || c.p.seq != seq {
		return
	}
	c.warp(false, c.p.home())
	c.p.remote = false
	c.p.buttons = 0
	c.p.cooldown = time.Now().Add(250 * time.Millisecond)
}
func (c *capture) disarm() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.p != nil && c.p.remote {
		c.warp(false, c.p.home())
	}
	c.p, c.out, c.cancel = nil, nil, nil
	c.held = 0
	c.inbound = packet{}
}
func (c *capture) remote() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.p != nil && c.p.remote
}
