//go:build linux && virtual_lan

package main

import (
	"os"
	"sync/atomic"
	"testing"
	"time"
)

// 由 tests/virtual-lan.sh 启动。A、B 各有一台管理机和一台同名成员。
// 共享临时目录模拟人手输入配对码和核对结果，设备通信仍走真实 UDP、TCP 和 TLS。
type lanTest struct{ *testing.T }

func (l lanTest) check(err error) {
	l.Helper()
	if err != nil {
		l.Fatal(err)
	}
}

func (l lanTest) write(name, value string) {
	l.Helper()
	path := "/data/" + name
	l.check(os.WriteFile(path+".tmp", []byte(value), 0600))
	l.check(os.Rename(path+".tmp", path))
}

func (l lanTest) read(name string) string {
	l.Helper()
	data, err := os.ReadFile("/data/" + name)
	if !os.IsNotExist(err) {
		l.check(err)
	}
	return string(data)
}

func (l lanTest) wait(name string) {
	l.Helper()
	l.until(name, func() bool { return l.read(name) != "" })
}

func (l lanTest) until(name string, ready func() bool) {
	l.Helper()
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); {
		if ready() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	l.Fatal("timeout waiting for", name)
}

func (l lanTest) discover(a *station, member string) {
	l.wait("open-A")
	l.wait("open-B")
	// 等待至少一个常规网络刷新周期，验证只有显式请求才触发通用发现。
	time.Sleep(2800 * time.Millisecond)
	if len(a.view().Devices) != 0 {
		l.Fatal("unexpected discovery before adding computers")
	}
	a.requestScan()
	until(l.T, "both members", func() bool { return len(a.view().Devices) == 2 })
	var remote device
	for _, d := range a.view().Devices {
		if d.Name != "Work PC" {
			l.Fatal("unexpected device")
		}
		if d.ID == l.read("id-"+member) && d.IP == l.read("ip-"+member) {
			remote = d
		}
	}
	if remote.ID == "" {
		l.Fatal("wrong member")
	}
	l.write("found-"+member, "yes")
	l.wait("found-A-member")
	l.wait("found-B-member")
	l.check(a.join(remote.IP, remote.ID))
	l.wait("code-" + member)
	until(l.T, "code prompt", func() bool { return a.view().Stage == "enter" })
	l.check(a.verify(a.view().Ticket, l.read("code-"+member)))
	l.check(os.Remove("/data/code-" + member))
}

func (l lanTest) invite(a *station, group, host, member string) {
	l.check(a.openPairing())
	l.write("open-"+group, "yes")
	l.until("pair prompt", func() bool { return a.view().Stage == "show" })
	v := a.view()
	if len(v.Code) != 8 || v.CandidateIP != l.read("ip-"+host) {
		l.Fatal("missing code or wrong host")
	}
	l.write("code-"+member, v.Code)
	until(l.T, "confirmation", func() bool { return a.view().Stage == "approve" })
	if len(a.view().Peers) != 0 {
		l.Fatal("joined before approval")
	}
	l.check(a.approve(a.view().Ticket))
}

// A 发一次点击和滚动并同步按键，B 发两次且不授权键盘。
func (l lanTest) sendInput(a *station, group string, count int32) {
	pushRight(l.T, a)
	for range count {
		a.capture.event(input{button: 1, down: true})
		a.capture.event(input{button: 1})
		a.capture.event(input{wheelY: 120})
	}
	if group == "A" {
		expectFocus(l.T, a, 2)
		typeTestKey(l.T, a, keyC)
	}
	l.wait("input-" + group)
	a.capture.event(input{dx: -42})
}

func (l lanTest) checkReconnect(a *station) {
	l.wait("new-ip")
	address := l.read("new-ip")
	l.until("updated member IP", func() bool {
		v := a.view()
		return v.Online && len(v.Peers) == 1 && v.Peers[0].Device.IP == address
	})
	if v := a.view(); v.Health[2].Interruptions != 1 || v.Keyboard.Mask != 0 {
		l.Fatal("interruption count or consent did not update")
	}
	pushRight(l.T, a)
	l.wait("received-again")
	a.capture.event(input{dx: -44})
	l.wait("returned-again")
	l.write("changed", "yes")
	l.wait("checked-B-host")
	l.wait("checked-B-member")
	l.write("finish", "yes")
}

func TestVirtualLAN(t *testing.T) {
	role := os.Getenv("MF_VIRTUAL_LAN")
	if role == "" {
		t.Skip("run bash tests/virtual-lan.sh in an isolated bridge")
	}
	address := map[string]string{"A-host": "10", "A-member": "11", "B-host": "12", "B-member": "13", "A-restart": "21"}[role]
	if nics := interfaces(); address == "" || len(nics) != 1 || nics[0].String() != "172.29.241."+address+"/24" {
		t.Fatal("expected an isolated test adapter")
	}
	l := lanTest{t}
	group := role[:1]
	host, restart := role == group+"-host", role == "A-restart"
	own, other, name := group+"-member", group+"-host", "Work PC"
	if host {
		own, other, name = other, own, "Desk"
	}
	root := "/data/store-" + own
	l.check(os.MkdirAll(root, 0700))
	s, err := openStore(root)
	l.check(err)
	windows := own == "A-member" || own == "B-host"
	a := newStation(s, windows, name, size{1920, 1080})
	a.environment(size{1920, 1080}, true)
	a.capture.cursor = func(bool, point) {}
	var clicks, wheels atomic.Int32
	a.inject = func(seq []mouseInput) error {
		for _, m := range seq {
			switch m.Flags {
			case 4:
				clicks.Add(1)
			case 0x800:
				wheels.Add(1)
			}
		}
		return nil
	}
	keys := make(chan keyStroke, 16)
	a.keyDst.send = func(k keyStroke) error { keys <- k; return nil }
	start := time.Now()
	stop := a.start()
	defer stop()
	until(t, "adapter", func() bool { return len(a.view().Addresses) == 1 })
	ip := a.view().Addresses[0]
	if restart {
		if a.id != l.read("id-"+own) || ip == l.read("ip-"+own) || a.view().Keyboard.Enabled {
			t.Fatal("identity, address or keyboard consent after restart")
		}
		l.write("new-ip", ip)
	} else {
		l.write("id-"+role, a.id)
		l.write("ip-"+role, ip)
		if host {
			l.discover(a, other)
		} else {
			l.invite(a, group, other, own)
		}
	}
	l.until("authenticated desktop", func() bool { return a.view().Desk.FullEdgeReady })
	if v := a.view(); !v.Online || !v.Desk.FullEdgeReady || len(v.Peers) != 1 || v.Peers[0].Device.ID != l.read("id-"+other) || v.Peers[0].Device.IP != l.read("ip-"+other) {
		t.Fatal("expected exactly one matching, online peer")
	}
	if restart {
		t.Log("reconnected with new IP after", time.Since(start).Round(time.Millisecond))
		l.until("after restart", func() bool { return a.view().Receiving })
		l.write("received-again", "yes")
		until(t, "return after restart", func() bool { return !a.view().Remote })
		l.write("returned-again", "yes")
		l.wait("finish")
		return
	}

	count := int32(2)
	if group == "A" {
		count = 1
		l.check(a.setKeyboard([]string{l.read("id-" + other)}))
		a.keyboardReady(true)
		until(t, "mutual consent", func() bool { return a.view().Keyboard.Mask != 0 })
	}
	l.write("ready-"+role, "yes")
	l.wait("ready-" + other)
	if host {
		l.sendInput(a, group, count)
	} else {
		until(t, "click and wheel", func() bool { return clicks.Load() == count && wheels.Load() == count })
		if group == "A" {
			expectKey(t, keys, keyC, true)
			expectKey(t, keys, keyC, false)
		}
		l.write("input-"+group, "yes")
		until(t, "local pointer", func() bool { return !a.view().Remote })
		l.write("returned-"+group, "yes")
	}
	l.wait("returned-A")
	l.wait("returned-B")
	switch role {
	case "A-member":
		return // 脚本将在另一地址启动同一份临时配置。
	case "A-host":
		l.checkReconnect(a)
	default:
		l.wait("changed")
		v := a.view()
		if !v.Online || len(v.Peers) != 1 || v.Health[v.Peers[0].Slot].Interruptions != 0 || len(keys) != 0 || v.Keyboard.Enabled || v.Keyboard.Mask != 0 {
			t.Fatal("second group interrupted or received keys")
		}
		if !host && (clicks.Load() != count || wheels.Load() != count) {
			t.Fatal("input crossed between groups")
		}
		l.write("checked-"+role, "yes")
		l.wait("finish")
	}
}
