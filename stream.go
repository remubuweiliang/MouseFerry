package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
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

func (w *wire) stream(out <-chan packet, handle func(packet) error, timeout time.Duration) error {
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		if w.transmit(out, stop, timeout) != nil {
			w.Close()
		}
	}()
	defer func() { close(stop); w.Close(); <-done }()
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
		if handle == nil {
			return errors.New("控制端不接受输入事件")
		}
		if err := handle(p); err != nil {
			return err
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
			move := p.Type == "pointer" && p.WheelX == 0 && p.WheelY == 0 && p.Buttons == buttons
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
