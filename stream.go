package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

type wire struct {
	net.Conn
	in    *bufio.Reader
	alive chan packet
	rtt   *atomic.Int64
}

func newWire(c net.Conn) *wire { return &wire{Conn: c, in: bufio.NewReaderSize(c, 65536)} }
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

func (w *wire) stream(out *packetQueue, handle func(packet) error, timeout time.Duration) error {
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
		if p.Type == "pointer" || p.Type == "enter" || p.Type == "leave" {
			buttons = p.Buttons
		}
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
			if p.Seq != 0 || p.Echo != 0 {
				select {
				case w.alive <- p:
				default:
				}
			}
			continue
		}
		select {
		case in <- p:
		case <-stop:
			return nil
		}
	}
}

func (w *wire) transmit(out *packetQueue, stop <-chan struct{}, timeout time.Duration) error {
	var ready <-chan struct{}
	if out != nil {
		ready = out.ready
	}
	heartbeat := time.NewTicker(timeout / 4)
	defer heartbeat.Stop()
	var buttons uint8
	var pending packet
	var flush <-chan time.Time
	var last time.Time
	var timer *time.Timer
	var pulse uint64
	var measured time.Time
	var awaiting uint64
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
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
			p := packet{Type: "alive"}
			// 复用心跳。只用本地单调时钟测量往返时间，旧版忽略序号。
			if w.rtt != nil && pulse%4 == 0 {
				if awaiting != 0 {
					w.rtt.Store(0)
				}
				awaiting = pulse + 1
				measured = time.Now()
				p.Seq = awaiting
			}
			pulse++
			if err := send(p); err != nil {
				return err
			}
		case p := <-w.alive:
			if p.Echo != 0 && p.Echo == awaiting {
				w.rtt.Store(max(1, time.Since(measured).Round(time.Millisecond).Milliseconds()))
				awaiting = 0
			}
			if p.Seq != 0 {
				if err := send(packet{Type: "alive", Echo: p.Seq}); err != nil {
					return err
				}
			}
		case <-flush:
			if err := send(pending); err != nil {
				return err
			}
			last = time.Now()
			flush = nil
		case <-ready:
			p := out.pop()
			// 只合并连续移动，点击、抬起和滚动要按原始顺序发送。
			move := p.movement(buttons) && (flush == nil || pending.sameRoute(p))
			const cadence = 4 * time.Millisecond
			if move && (flush != nil || time.Since(last) < cadence) {
				pending = p
				if flush == nil {
					delay := max(0, cadence-time.Since(last))
					if timer == nil {
						timer = time.NewTimer(delay)
					} else {
						timer.Reset(delay)
					}
					flush = timer.C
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
			// 进入、点击和滚动之后第一帧直接发送。只对连续移动限频。
			if move {
				last = time.Now()
			} else {
				last = time.Time{}
			}
			if p.Type == "pointer" || p.Type == "enter" || p.Type == "leave" {
				buttons = p.Buttons
			}
		}
	}
}
