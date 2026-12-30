package main

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"strings"
	"time"
	"unicode"
)

// TLS 握手后才占用接收端的唯一会话，未通过固定公钥校验的连接无法抢占。
func (a *station) accept(raw net.Conn, ip string) {
	defer raw.Close()
	a.mu.Lock()
	mode, pin := a.modeLocked()
	busy := a.active != nil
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
	l, err := a.reserve(ip, id)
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
	if a.active != l {
		return
	}
	wasOnline := a.online
	if err != nil && l.ctx.Err() == nil {
		if l.protocol == pairProtocol {
			a.message = "配对未完成，请确认对方已开启配对并重试"
		} else if wasOnline {
			a.message = "连接已中断，正在等待重新连接"
		} else if !a.receiver {
			a.message = "暂时无法连接，请检查 Windows 端和网络"
		}
	}
	a.online = false
	a.receiving.Store(false)
	a.capture.disarm()
	l.cancel()
	a.active = nil
	close(l.finished)
	if l.protocol == pairProtocol || a.manualIP != "" {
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
	local := a.local
	a.mu.Unlock()
	hello := packet{Type: "hello", Name: a.name, Screen: &local}
	// TLS 1.3 客户端握手返回时，对端可能还在验证客户端身份。先等接收端确认。
	if a.receiver {
		if err := w.write(hello); err != nil {
			return err
		}
	}
	who, err := w.read("hello")
	if err != nil {
		return err
	}
	if who.Screen == nil || !who.Screen.valid() {
		return errors.New("屏幕信息无效")
	}
	if !a.receiver {
		if err := w.write(hello); err != nil {
			return err
		}
	}
	peer := device{ID: id, Name: cleanName(who.Name), IP: l.ip}
	if l.protocol == pairProtocol {
		code, err := pairCode(c)
		if err != nil {
			return err
		}
		return a.pair(l, w, peer, code)
	}
	return a.share(l, w, peer, *who.Screen)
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
	if a.receiver {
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
	if a.receiver {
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
	if !a.receiver {
		if err := w.write(packet{Type: "match"}); err != nil {
			return err
		}
		if <-events != "accepted" {
			return errors.New("接收端未确认")
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if l.ctx.Err() != nil || time.Now().After(deadline) || a.Peer != nil || a.Paused {
		return errors.New("配对已失效")
	}
	cfg := a.settings
	cfg.Peer = &peer
	if err := a.save(cfg); err != nil {
		return err
	}
	a.message = ""
	clear(a.devices)
	if a.receiver {
		return w.write(packet{Type: "accepted"})
	}
	return nil
}

func (a *station) share(l *link, w *wire, peer device, screen size) error {
	a.mu.Lock()
	if l.ctx.Err() != nil || a.Peer == nil || a.Peer.ID != peer.ID || a.Paused {
		a.mu.Unlock()
		return errors.New("已取消连接")
	}
	a.other = screen
	a.message = ""
	if *a.Peer != peer {
		cfg := a.settings
		cfg.Peer = &peer
		if a.save(cfg) != nil {
			a.message = "连接正常，但未能保存新地址"
		}
	}
	a.online = true
	local := a.local
	if a.receiver {
		a.mu.Unlock()
		dst := target{screen: local, send: a.inject}
		defer dst.release()
		return w.stream(nil, func(p packet) error {
			if err := l.ctx.Err(); err != nil {
				return err
			}
			if err := dst.apply(p); err != nil {
				return err
			}
			a.receiving.Store(dst.active)
			return nil
		}, 2200*time.Millisecond)
	}
	out := make(chan packet, 256)
	if a.ready {
		a.capture.arm(newPointer(a.Layout, local, screen), out, l.cancel)
	}
	a.mu.Unlock()
	return w.stream(out, nil, 2200*time.Millisecond)
}
