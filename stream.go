package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"sync"
	"time"
)

type wire struct {
	net.Conn
	in *bufio.Reader
}

func newWire(c net.Conn) *wire { return &wire{c, bufio.NewReaderSize(c, 65536)} }
func readPacket(r *bufio.Reader) (packet, error) {
	data, err := r.ReadSlice('\n')
	if err != nil {
		return packet{}, err
	}
	var p packet
	if err = json.Unmarshal(data, &p); err != nil {
		return packet{}, err
	}
	return p, nil
}
func (w *wire) read(kind string) (packet, error) {
	p, err := readPacket(w.in)
	if err == nil && p.Type != kind {
		err = errors.New("消息顺序不正确")
	}
	return p, err
}
func (w *wire) write(p packet) error { return json.NewEncoder(w.Conn).Encode(p) }

func (p packet) movement(buttons uint8) bool {
	return p.Type == "pointer" && p.Buttons == buttons && p.WheelX == 0 && p.WheelY == 0
}

func (p packet) sameRoute(q packet) bool {
	return p.Revision == q.Revision && p.Seq == q.Seq && p.From == q.From && p.To == q.To
}

func (w *wire) stream(out <-chan packet, handle func(packet) error, timeout time.Duration) error {
	stop := make(chan struct{})
	in := make(chan packet, 64)
	var workers sync.WaitGroup
	workers.Add(2)
	go func() {
		defer workers.Done()
		if w.transmit(out, stop, timeout) != nil {
			w.Close()
		}
	}()
	var readErr error
	go func() {
		defer workers.Done()
		defer close(in)
		readErr = w.readFrames(in, stop, timeout)
	}()
	defer func() { close(stop); w.Close(); workers.Wait() }()

	var buttons uint8
	var pending packet
	for p := range in {
		if handle == nil {
			return errors.New("控制端不接受输入事件")
		}
		// 只合并已经积压的同一路径绝对坐标。按下、抬起和滚轮的位置必须单独送达。
		move := p.movement(buttons)
		if pending.Type != "" && (!move || !pending.sameRoute(p)) {
			if err := handle(pending); err != nil {
				return err
			}
		}
		if move && len(in) > 0 {
			pending = p
			continue
		}
		pending = packet{}
		if err := handle(p); err != nil {
			return err
		}
		buttons = p.Buttons
	}
	return readErr
}

func (w *wire) readFrames(in chan<- packet, stop <-chan struct{}, timeout time.Duration) error {
	for {
		if err := w.SetReadDeadline(time.Now().Add(timeout)); err != nil {
			return err
		}
		p, err := readPacket(w.in)
		if err != nil {
			return err
		}
		if p.Type == "alive" {
			continue
		}
		select {
		case in <- p:
		case <-stop:
			return nil
		}
	}
}

func (w *wire) transmit(out <-chan packet, stop <-chan struct{}, timeout time.Duration) error {
	heartbeat := time.NewTicker(timeout / 4)
	defer heartbeat.Stop()
	var buttons uint8
	var pending packet
	var flush <-chan time.Time
	var last time.Time
	send := func(p packet) error {
		if err := w.SetWriteDeadline(time.Now().Add(timeout / 2)); err != nil {
			return err
		}
		return w.write(p)
	}
	for {
		select {
		case <-stop:
			return nil
		case <-heartbeat.C:
			if err := send(packet{Type: "alive"}); err != nil {
				return err
			}
		case <-flush:
			if err := send(pending); err != nil {
				return err
			}
			last = time.Now()
			flush = nil
		case p := <-out:
			// 只合并连续移动，点击、抬起和滚动要按原始顺序发送。
			move := p.movement(buttons) && (flush == nil || pending.sameRoute(p))
			if move && (flush != nil || time.Since(last) < 4*time.Millisecond) {
				pending = p
				if flush == nil {
					flush = time.After(max(0, 4*time.Millisecond-time.Since(last)))
				}
				continue
			}
			if flush != nil {
				if err := send(pending); err != nil {
					return err
				}
				flush = nil
			}
			if err := send(p); err != nil {
				return err
			}
			last = time.Now()
			buttons = p.Buttons
		}
	}
}
