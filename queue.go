package main

import "sync"

// 每条输入链路只有一个消费者。唤醒信号只表示有数据，不占用事件队列的空间。
type packetQueue struct {
	mu         sync.Mutex
	ready      chan struct{}
	buf        []packet
	head, size int
}

func newPacketQueue(n int) *packetQueue {
	return &packetQueue{buf: make([]packet, n), ready: make(chan struct{}, 1)}
}
func (q *packetQueue) push(p packet) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	n := len(q.buf)
	tail := (q.head + q.size) % n
	// 已有两段连续移动才覆盖末尾，保留按键变化的位置和其后的第一帧。
	if q.size >= 3 && p.movement(p.Buttons) {
		last := &q.buf[(tail+n-1)%n]
		prev := &q.buf[(tail+n-2)%n]
		before := &q.buf[(tail+n-3)%n]
		if last.movement(p.Buttons) && prev.movement(p.Buttons) && before.Buttons == p.Buttons && p.sameRoute(*last) && p.sameRoute(*prev) && p.sameRoute(*before) {
			*last = p
			return true
		}
	}
	if q.size == n {
		return false
	}
	q.buf[tail] = p
	q.size++
	if q.size == 1 {
		q.ready <- struct{}{}
	}
	return true
}

// 调用方先从 ready 取走一次唤醒。
func (q *packetQueue) pop() packet {
	q.mu.Lock()
	defer q.mu.Unlock()
	p := q.buf[q.head]
	q.buf[q.head] = packet{}
	q.head = (q.head + 1) % len(q.buf)
	q.size--
	if q.size > 0 {
		q.ready <- struct{}{}
	}
	return p
}
