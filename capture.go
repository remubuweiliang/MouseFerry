package main

import (
	"sync"
	"time"
)

type capture struct {
	mu     sync.Mutex
	p      *pointer
	out    chan<- packet
	cancel func()
	cursor func(bool, point)
}

func (c *capture) arm(p *pointer, out chan<- packet, cancel func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.p, c.out, c.cancel = p, out, cancel
}

// 系统事件回调里不能等待网络或磁盘，拥塞时直接归还鼠标。
func (c *capture) event(e input) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.p == nil {
		return false
	}
	a := c.p.handle(e, time.Now())
	if !a.eat {
		return false
	}
	select {
	case c.out <- a.frame:
		if a.enter || a.leave {
			c.cursor(a.enter, a.warp)
		}
	default:
		if a.leave || c.p.remote && !a.enter {
			c.restore()
		}
		c.cancel()
		c.p = nil
	}
	return true
}
func (c *capture) restore() {
	b := c.p.local
	c.cursor(false, b.xy(b.depth/2, b.span/2))
}
func (c *capture) disarm() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.p != nil && c.p.remote {
		c.restore()
	}
	c.p, c.out, c.cancel = nil, nil, nil
}
func (c *capture) remote() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.p != nil && c.p.remote
}
func (c *capture) update(l layout, local, peer size) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.p == nil {
		return true
	}
	if c.p.remote {
		return false
	}
	c.p = newPointer(l, local, peer)
	return true
}
