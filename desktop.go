package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type request struct {
	KeyPeers []string   `json:"key_peers"`
	Language *string    `json:"language"`
	Op       string     `json:"op"`
	IP       string     `json:"ip"`
	ID       string     `json:"id"`
	Code     string     `json:"code"`
	Ticket   string     `json:"ticket"`
	Slot     int        `json:"slot"`
	Layout   layoutEdit `json:"layout"`
}

func (a *station) dispatch(raw string) string {
	var r request
	var err error
	if len(raw) > 32768 || json.Unmarshal([]byte(raw), &r) != nil {
		err = errors.New("badRequest")
	} else {
		switch r.Op {
		case "state":
		case "refresh":
			a.requestScan()
		case "pause":
			err = a.pause(true)
		case "resume":
			err = a.pause(false)
		case "open":
			err = a.openPairing()
		case "cancel":
			a.cancelPairing()
		case "join":
			err = a.join(r.IP, r.ID)
		case "reconnect":
			err = a.reconnect(r.IP, r.Slot)
		case "verify":
			err = a.verify(r.Ticket, r.Code)
		case "approve":
			err = a.approve(r.Ticket)
		case "forget":
			err = a.forget(r.Slot)
		case "language":
			if r.Language == nil {
				err = errors.New("invalidLanguage")
			} else {
				err = a.changeLanguage(*r.Language)
			}
		case "keyboard":
			err = a.setKeyboard(r.KeyPeers)
		case "layout":
			err = a.changeLayout(r.Layout)
		default:
			err = errors.New("unsupportedAction")
		}
	}
	reply := struct {
		status
		Error string `json:"error,omitempty"`
	}{status: a.view()}
	if err != nil {
		reply.Error = tr(reply.Locale, err.Error())
	}
	data, _ := json.Marshal(reply)
	return string(data)
}

// 睡眠、锁屏和切换用户可以重叠。全部恢复后才能重新建立会话。
func (a *station) suspend(mask int, on bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if on {
		a.suspended |= mask
		a.stopLocked()
	} else {
		a.suspended &^= mask
		a.signal()
	}
}
func wheelDelta(continuous bool, lines, pixels int) int {
	delta := lines * 120
	if continuous {
		delta = pixels * 3
	}
	return min(32767, max(-32767, delta))
}

func desktop(dir string, windows bool, screen size) (*station, error) {
	s, err := openStore(filepath.Join(dir, "MouseFerry"))
	if err != nil {
		return nil, err
	}
	name, _ := os.Hostname()
	name = strings.TrimSuffix(name, ".local")
	return newStation(s, windows, cleanName(name), screen), nil
}

func (a *station) start() func() {
	ctx, cancel := context.WithCancel(context.Background())
	go a.network(ctx)
	return func() { a.close(); cancel() }
}
