package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"time"
)

const (
	servicePort     = "49836"
	discoveryPort   = 49837
	discoveryPrefix = "MouseFerry/1 "
)

func interfaces() []netip.Prefix {
	nics, _ := net.Interfaces()
	var bands []netip.Prefix
	for _, n := range nics {
		if n.Flags&net.FlagUp == 0 || n.Flags&net.FlagBroadcast == 0 || n.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		addrs, _ := n.Addrs()
		for _, addr := range addrs {
			p, err := netip.ParsePrefix(addr.String())
			if err == nil && privateIPv4(p.Addr()) && p.Bits() > 0 && p.Bits() < 31 {
				bands = append(bands, p)
			}
		}
	}
	return bands
}
func privateIPv4(ip netip.Addr) bool { return ip.Is4() && (ip.IsPrivate() || ip.IsLinkLocalUnicast()) }
func broadcast(p netip.Prefix) netip.Addr {
	b := p.Addr().As4()
	binary.BigEndian.PutUint32(b[:], binary.BigEndian.Uint32(b[:])|(^uint32(0)>>p.Bits()))
	return netip.AddrFrom4(b)
}
func onLAN(ip string, bands []netip.Prefix) bool {
	addr, err := netip.ParseAddr(ip)
	if err != nil || !privateIPv4(addr) {
		return false
	}
	allowed := false
	for _, p := range bands {
		if addr == p.Addr() || addr == p.Masked().Addr() || addr == broadcast(p) {
			return false
		}
		if p.Contains(addr) {
			allowed = true
		}
	}
	return allowed
}

// 发现结果只是地址提示。主机名和广播都不能代替 TLS 设备身份。
func (a *station) answer(query string) []byte {
	a.mu.Lock()
	defer a.mu.Unlock()
	mode, _ := a.modeLocked()
	if !a.receiver || a.active != nil {
		return nil
	}
	reply := device{ID: a.id}
	switch {
	case mode == pairProtocol && query == discoveryPrefix+"?":
		reply.Name = a.name
	case mode == controlProtocol && query == discoveryPrefix+a.id:
	default:
		return nil
	}
	data, _ := json.Marshal(reply)
	return data
}
func (a *station) remember(ip string, data []byte) bool {
	var d device
	if len(data) > 768 || json.Unmarshal(data, &d) != nil || !validID(d.ID) || d.ID == a.id {
		return false
	}
	d.IP, d.Name = ip, cleanName(d.Name)
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.Paused || a.closed || a.Peer != nil && a.Peer.ID != d.ID {
		return false
	}
	if _, ok := a.devices[d.ID]; !ok && len(a.devices) >= 64 {
		return false
	}
	a.devices[d.ID] = found{d, time.Now()}
	return true
}
func (a *station) probe(ctx context.Context, p netip.Prefix, id string) {
	client, err := net.ListenUDP("udp4", &net.UDPAddr{IP: p.Addr().AsSlice()})
	if err != nil {
		return
	}
	defer client.Close()
	stop := context.AfterFunc(ctx, func() { client.Close() })
	defer stop()
	client.SetDeadline(time.Now().Add(750 * time.Millisecond))
	dst := &net.UDPAddr{IP: broadcast(p).AsSlice(), Port: discoveryPort}
	if _, err = client.WriteToUDP([]byte(discoveryPrefix+id), dst); err != nil {
		return
	}
	var buf [769]byte
	for {
		n, src, err := client.ReadFromUDP(buf[:])
		if err != nil {
			return
		}
		ip := src.IP.String()
		if src.Port == discoveryPort && onLAN(ip, []netip.Prefix{p}) && a.remember(ip, buf[:n]) && id != "?" {
			return
		}
	}
}
func (a *station) announce(conn *net.UDPConn) {
	// Windows 接收缓冲区过小时会返回 WSAEMSGSIZE，先收完整报文再过滤长度。
	var buf [65535]byte
	for {
		n, src, err := conn.ReadFromUDP(buf[:])
		if err != nil {
			return
		}
		if n != len(discoveryPrefix)+1 && n != len(discoveryPrefix)+64 {
			continue
		}
		reply := a.answer(string(buf[:n]))
		if reply != nil && onLAN(src.IP.String(), interfaces()) {
			conn.WriteToUDP(reply, src)
		}
	}
}

func (a *station) serve(tcp net.Listener) {
	slots := make(chan struct{}, 6)
	for {
		conn, err := tcp.Accept()
		if err != nil {
			return
		}
		ip, _, err := net.SplitHostPort(conn.RemoteAddr().String())
		if err != nil || !onLAN(ip, interfaces()) {
			conn.Close()
			continue
		}
		select {
		case slots <- struct{}{}:
			go func() { defer func() { <-slots }(); a.accept(conn, ip) }()
		default:
			conn.Close()
		}
	}
}

func (a *station) dial(ctx context.Context, l *link, addr string) {
	cancel := context.AfterFunc(ctx, l.cancel)
	defer cancel()
	dialer := net.Dialer{Timeout: 1800 * time.Millisecond}
	conn, err := dialer.DialContext(l.ctx, "tcp4", addr)
	if err != nil {
		a.finish(l, err)
		return
	}
	a.connect(conn, l)
}

func (a *station) join(ip, id string) error {
	if a.receiver || !onLAN(ip, interfaces()) {
		return errors.New("请填写同一局域网内 Windows 电脑的 IPv4 地址")
	}
	a.mu.Lock()
	if a.Peer != nil && !a.online && !a.Paused && !a.closed {
		// 抢在自动重连前试一次用户输入的地址。只有认证通过后才更新持久化地址。
		a.manualIP = ip
		a.message = "正在验证新地址…"
		if a.active != nil {
			a.active.cancel()
		} else {
			a.signal()
		}
		a.mu.Unlock()
		return nil
	}
	a.mu.Unlock()
	l, err := a.reserve(ip, id)
	if err != nil {
		return err
	}
	go a.dial(context.Background(), l, net.JoinHostPort(ip, servicePort))
	return nil
}

// 配对完成后仅寻找已固定身份的电脑。网络改址后也要重新通过双向认证。
func (a *station) search(ctx context.Context, bands []netip.Prefix) {
	a.mu.Lock()
	mode, pin := a.modeLocked()
	if mode == "" || a.active != nil {
		a.mu.Unlock()
		return
	}
	ip := ""
	if a.Peer != nil {
		ip = a.Peer.IP
		if a.manualIP != "" {
			ip = a.manualIP
			a.manualIP = ""
		} else if d, ok := a.devices[pin]; ok && time.Since(d.seen) < 8*time.Second {
			ip = d.IP
		}
	}
	a.mu.Unlock()
	if mode == pairProtocol {
		pin = "?"
	}
	for _, p := range bands {
		go a.probe(ctx, p, pin)
	}
	if mode == controlProtocol && onLAN(ip, bands) {
		if l, err := a.reserve(ip, pin); err == nil {
			go a.dial(ctx, l, net.JoinHostPort(ip, servicePort))
		}
	}
}

func (a *station) network(ctx context.Context) {
	var tcp net.Listener
	var udp *net.UDPConn
	stopListening := func() {
		if tcp != nil {
			tcp.Close()
			tcp = nil
		}
		if udp != nil {
			udp.Close()
			udp = nil
		}
	}
	defer stopListening()
	timer := time.NewTicker(2400 * time.Millisecond)
	defer timer.Stop()
	for {
		bands := interfaces()
		ips := make([]string, 0, len(bands))
		for _, p := range bands {
			ips = append(ips, p.Addr().String())
		}
		a.mu.Lock()
		a.addresses = ips
		mode, _ := a.modeLocked()
		closed := a.closed
		a.mu.Unlock()
		if closed || ctx.Err() != nil {
			return
		}
		message := ""
		if mode == "" || len(bands) == 0 {
			stopListening()
			if len(bands) == 0 {
				message = "未检测到局域网 IPv4，请检查 Wi-Fi 或网线"
			}
		} else if a.receiver {
			if tcp == nil {
				tcp, _ = net.Listen("tcp4", ":"+servicePort)
				if tcp != nil {
					go a.serve(tcp)
				}
			}
			if udp == nil && tcp != nil {
				udp, _ = net.ListenUDP("udp4", &net.UDPAddr{Port: discoveryPort})
				if udp != nil {
					go a.announce(udp)
				}
			}
			if tcp == nil {
				message = "无法监听 TCP 49836，请检查端口占用"
			} else if udp == nil {
				message = "自动发现不可用，可在 Mac 手动输入 IP"
			}
		} else {
			a.search(ctx, bands)
		}
		a.mu.Lock()
		a.networkError = message
		a.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-a.wake:
		case <-timer.C:
		}
	}
}
