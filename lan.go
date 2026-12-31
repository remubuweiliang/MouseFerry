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
	discoveryPrefix = "MouseFerry/2 "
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
	if a.active != nil {
		return nil
	}
	reply := device{ID: a.id}
	switch {
	case mode == pairProtocol && query == discoveryPrefix+"?":
		reply.Name, reply.Platform = a.name, a.platform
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
	if !a.available() || a.Guest {
		return false
	}
	for id, v := range a.devices {
		if time.Since(v.seen) > 8*time.Second {
			delete(a.devices, id)
		}
	}
	if d.Platform != "macOS" && d.Platform != "Windows" {
		d.Platform = ""
	}
	if _, ok := a.devices[d.ID]; !ok && len(a.devices) >= 64 {
		return false
	}
	// 仅新的、已配对设备的候选地址值得唤醒拨号。认证成功前不修改保存的地址。
	if i := a.find(d.ID); i >= 0 && a.links[d.ID] == nil && ip != a.Trusted[i].Device.IP && ip != a.devices[d.ID].IP {
		a.signal()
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
	if !onLAN(ip, interfaces()) {
		return errors.New("invalidIP")
	}
	l, err := a.reservePair(ip, id)
	if err != nil {
		return err
	}
	go a.dial(context.Background(), l, net.JoinHostPort(ip, servicePort))
	return nil
}
func (a *station) reconnect(ip string, slot int) error {
	if !onLAN(ip, interfaces()) {
		return errors.New("invalidIP")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.available() && !a.Guest {
		for _, m := range a.Trusted {
			if m.Slot != slot {
				continue
			}
			l := a.links[m.Device.ID]
			if l != nil && l.online {
				return errors.New("cannotJoin")
			}
			a.manual[m.Device.ID] = ip
			a.message = "checkingIP"
			if l != nil {
				l.cancel()
			} else {
				a.signal()
			}
			return nil
		}
	}
	return errors.New("cannotJoin")
}

// 仅在添加设备的面板请求时做一次通用发现。离线设备的定向查找不受影响。
func (a *station) requestScan() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.available() && !a.Guest && !a.scan && time.Since(a.lastScan) >= 750*time.Millisecond {
		a.scan = true
		a.signal()
	}
}
func (a *station) takeScanLocked() bool {
	if !a.scan {
		return false
	}
	a.scan = false
	a.lastScan = time.Now()
	return true
}

// 每条连接独立验证已保存的对端身份。广播和手填地址只能改变尝试连接的 IP。
func (a *station) search(ctx context.Context, bands []netip.Prefix) {
	a.mu.Lock()
	defer a.mu.Unlock()
	scan := a.takeScanLocked()
	if len(bands) == 0 || !a.available() || a.Guest || time.Now().Before(a.armed) {
		return
	}
	if scan && a.active == nil && len(a.Trusted) < maxMachines-1 {
		for _, p := range bands {
			go a.probe(ctx, p, "?")
		}
	}
	for _, m := range a.Trusted {
		id, ip := m.Device.ID, m.Device.IP
		if a.links[id] != nil {
			continue
		}
		if a.manual[id] != "" {
			ip = a.manual[id]
			delete(a.manual, id)
		} else if d, ok := a.devices[id]; ok && time.Since(d.seen) < 8*time.Second {
			ip = d.IP
		}
		for _, p := range bands {
			go a.probe(ctx, p, id)
		}
		if onLAN(ip, bands) {
			if l, err := a.reserveLocked(ip, id, false, false); err == nil {
				go a.dial(ctx, l, net.JoinHostPort(ip, servicePort))
			}
		}
	}
}

func listenWorker[T any](socket T, run func(T)) <-chan struct{} {
	done := make(chan struct{})
	go func() { defer close(done); run(socket) }()
	return done
}

func (a *station) network(ctx context.Context) {
	var tcp net.Listener
	var udp *net.UDPConn
	var tcpDone, udpDone <-chan struct{}
	stopListening := func() {
		tcpDone, udpDone = nil, nil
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
				message = "offline"
			}
		} else {
			if tcp == nil {
				tcp, _ = net.Listen("tcp4", ":"+servicePort)
				if tcp != nil {
					tcpDone = listenWorker(tcp, a.serve)
				}
			}
			if udp == nil && tcp != nil {
				udp, _ = net.ListenUDP("udp4", &net.UDPAddr{Port: discoveryPort})
				if udp != nil {
					udpDone = listenWorker(udp, a.announce)
				}
			}
			if tcp == nil {
				message = "portBusy"
			} else if udp == nil {
				message = "noDiscovery"
			}
		}
		a.search(ctx, bands)
		a.mu.Lock()
		a.networkError = message
		a.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-a.wake:
		case <-tcpDone:
			tcp.Close()
			tcp, tcpDone = nil, nil
		case <-udpDone:
			udp.Close()
			udp, udpDone = nil, nil
		case <-timer.C:
		}
	}
}
