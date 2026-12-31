package main

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"slices"
	"strings"
	"time"
	"unicode"
)

// TLS 握手后才占用接收端的唯一会话，未通过固定公钥校验的连接无法抢占。
func (a *station) accept(raw net.Conn, ip string) {
	defer raw.Close()
	a.mu.Lock()
	mode, pin := a.modeLocked()
	busy := mode == pairProtocol && a.active != nil || mode == controlProtocol && a.links[pin] != nil
	a.mu.Unlock()
	if mode == "" || busy {
		return
	}
	c := tls.Server(raw, a.tlsConfig(true, mode, pin))
	raw.SetDeadline(time.Now().Add(4 * time.Second))
	if err := c.Handshake(); err != nil {
		return
	}
	id := peerID(c.ConnectionState())
	a.mu.Lock()
	current, pinned := a.modeLocked()
	if mode != current || pin != pinned {
		a.mu.Unlock()
		return
	}
	l, err := a.reserveLocked(ip, id, mode == pairProtocol, true)
	a.mu.Unlock()
	if err != nil {
		return
	}
	if l.protocol != mode {
		a.finish(l, errors.New("配对状态已改变"))
		return
	}
	stop := context.AfterFunc(l.ctx, func() { raw.Close() })
	defer stop()
	a.finish(l, a.runSession(c, l, id))
}
func (a *station) connect(raw net.Conn, l *link) {
	defer raw.Close()
	stop := context.AfterFunc(l.ctx, func() { raw.Close() })
	defer stop()
	pin := ""
	if l.protocol == controlProtocol {
		pin = l.expected
	}
	c := tls.Client(raw, a.tlsConfig(false, l.protocol, pin))
	raw.SetDeadline(time.Now().Add(4 * time.Second))
	if err := c.HandshakeContext(l.ctx); err != nil {
		a.finish(l, err)
		return
	}
	id := peerID(c.ConnectionState())
	if l.expected != "" && id != l.expected {
		a.finish(l, errors.New("设备身份已变化"))
		return
	}
	a.finish(l, a.runSession(c, l, id))
}
func (a *station) finish(l *link, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	failed := err != nil && l.ctx.Err() == nil
	l.cancel()
	close(l.finished)
	if l.protocol == pairProtocol {
		if a.active == l {
			a.active = nil
			if failed {
				a.message = "pairFailed"
			}
			a.signal()
		}
		return
	}
	if a.links[l.expected] != l {
		return
	}
	delete(a.links, l.expected)
	if l.online {
		if failed {
			a.message = "linkLost"
			a.interruptions[l.slot]++
		}
		a.rebuildLocked()
	}
	// 在线连接意外断开时让管理机马上重试一次，拨号失败仍等下一轮扫描。
	d, seen := a.devices[l.expected]
	changed := seen && d.IP != l.ip && time.Since(d.seen) < 8*time.Second
	if a.manual[l.expected] != "" || (l.online || changed) && failed && !a.Guest {
		a.signal()
	}
}
func cleanName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" {
		return "MouseFerry"
	}
	r := []rune(name)
	return string(r[:min(len(r), 48)])
}
func (a *station) runSession(c *tls.Conn, l *link, id string) error {
	w := newWire(c)
	a.mu.Lock()
	local, ready := a.monitors, a.ready
	a.mu.Unlock()
	hello := packet{Type: "hello", Name: a.name, Displays: local, Ready: ready, Platform: a.platform}
	if l.protocol == controlProtocol {
		hello.Keys, hello.FullEdge = a.keyDst.send != nil, true
		hello.Version = buildVersion
	}
	// TLS 1.3 客户端握手返回时，对端可能还在验证客户端身份。先等接收端确认。
	if l.incoming {
		if err := w.write(hello); err != nil {
			return err
		}
	}
	who, err := w.read("hello")
	if err != nil {
		return err
	}
	if !validMonitors(who.Displays) || who.Platform != "macOS" && who.Platform != "Windows" {
		return errors.New("屏幕信息无效")
	}
	if !l.incoming {
		if err := w.write(hello); err != nil {
			return err
		}
	}
	peer := device{ID: id, Name: cleanName(who.Name), IP: l.ip, Platform: who.Platform}
	if l.protocol == pairProtocol {
		code, err := pairCode(c)
		if err != nil {
			return err
		}
		return a.pair(l, w, peer, code)
	}
	return a.share(l, w, peer, who)
}

func (a *station) pair(l *link, w *wire, peer device, code string) error {
	deadline := time.Now().Add(90 * time.Second)
	w.SetDeadline(deadline)
	a.mu.Lock()
	if l.ctx.Err() != nil {
		a.mu.Unlock()
		return l.ctx.Err()
	}
	l.code, l.name, l.deadline = code, peer.Name, deadline
	if l.incoming {
		l.stage = "show"
		a.armed = time.Time{}
	} else {
		l.stage = "enter"
	}
	a.mu.Unlock()

	// 等待人在本机操作时仍监听对方撤销或断网，绝不自动同意请求。
	events := make(chan string, 1)
	go func() {
		defer close(events)
		for {
			p, err := readPacket(w.in)
			if err != nil {
				return
			}
			select {
			case events <- p.Type:
			case <-l.ctx.Done():
				return
			}
		}
	}()
	if l.incoming {
		if <-events != "match" {
			return errors.New("主控端未验证")
		}
		a.mu.Lock()
		l.stage = "approve"
		a.mu.Unlock()
	}
	select {
	case <-l.advance:
	case <-events:
		return errors.New("对方中断配对")
	case <-l.ctx.Done():
		return l.ctx.Err()
	}
	if !l.incoming {
		if err := w.write(packet{Type: "match"}); err != nil {
			return err
		}
		if <-events != "accepted" {
			return errors.New("接收端未确认")
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if l.ctx.Err() != nil || time.Now().After(deadline) || a.active != l || a.Paused || a.Guest || a.find(peer.ID) >= 0 || len(a.Trusted) >= maxMachines-1 || l.incoming && len(a.Trusted) > 0 {
		return errors.New("配对已失效")
	}
	cfg := a.settings
	cfg.Upgrade = false
	slot := cfg.nextSlot()
	if l.incoming {
		slot = 1
		cfg.Guest = true
	}
	cfg.Trusted = append(slices.Clone(cfg.Trusted), member{Device: peer, Slot: slot, Speed: 100})
	if err := a.save(cfg); err != nil {
		return err
	}
	a.message = ""
	delete(a.devices, peer.ID)
	a.rebuildLocked()
	if l.incoming {
		return w.write(packet{Type: "accepted"})
	}
	return nil
}

func (a *station) share(l *link, w *wire, peer device, hello packet) error {
	a.mu.Lock()
	i := a.find(peer.ID)
	if l.ctx.Err() != nil || i < 0 || a.links[peer.ID] != l || !a.available() {
		a.mu.Unlock()
		return errors.New("已取消连接")
	}
	a.message = ""
	if a.Trusted[i].Device != peer {
		cfg := a.settings
		cfg.Trusted = slices.Clone(cfg.Trusted)
		cfg.Trusted[i].Device = peer
		if a.save(cfg) != nil {
			a.message = "addressSaveError"
		}
	}
	l.ready, l.monitors, l.keys = hello.Ready, hello.Displays, hello.Keys
	l.fullEdge = hello.FullEdge
	l.version = peerVersion(hello.Version)
	if !a.Guest {
		l.online = true
		a.rebuildLocked()
	}
	a.mu.Unlock()
	w.rtt = &l.rtt
	w.alive = make(chan packet, 4)
	return w.stream(l.out, func(p packet) error {
		a.mu.Lock()
		defer a.mu.Unlock()
		if l.ctx.Err() != nil || a.links[peer.ID] != l || !a.available() {
			return errors.New("已断开连接")
		}
		if a.Guest {
			if p.Type == "board" {
				return a.installBoardLocked(l, p)
			}
			if !l.online {
				return errors.New("未收到布局")
			}
			return a.receiveLocked(p)
		}
		return a.routeLocked(l.slot, p)
	}, 2200*time.Millisecond)
}
