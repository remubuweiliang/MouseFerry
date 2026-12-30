package main

import (
	"context"
	"crypto/rand"
	"errors"
	"math"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

type link struct {
	ctx                       context.Context
	cancel                    context.CancelFunc
	protocol, ip, expected    string
	ticket, stage, code, name string
	deadline                  time.Time
	failures                  int
	advance                   chan struct{}
	finished                  chan struct{}
}
type found struct {
	device
	seen time.Time
}
type station struct {
	*store
	mu                    sync.Mutex
	receiver              bool
	name, systemLocale    string
	local, other          size
	ready, online, closed bool
	suspended             int
	armed                 time.Time
	active                *link
	message, networkError string
	manualIP              string
	devices               map[string]found
	addresses             []string
	wake                  chan struct{}
	capture               capture
	receiving             atomic.Bool
	hotkey                atomic.Bool
	inject                func([]mouseInput) error
}

type status struct {
	settings
	Locale      string   `json:"locale"`
	Receiver    bool     `json:"receiver"`
	Name        string   `json:"name"`
	Screen      size     `json:"screen"`
	Other       size     `json:"other"`
	Ready       bool     `json:"ready"`
	Online      bool     `json:"online"`
	Remote      bool     `json:"remote"`
	Hotkey      bool     `json:"hotkey"`
	Pairing     bool     `json:"pairing"`
	Stage       string   `json:"stage,omitempty"`
	Ticket      string   `json:"ticket,omitempty"`
	Code        string   `json:"code,omitempty"`
	Candidate   string   `json:"candidate,omitempty"`
	CandidateIP string   `json:"candidate_ip,omitempty"`
	Seconds     int      `json:"seconds,omitempty"`
	Message     string   `json:"message,omitempty"`
	Devices     []device `json:"devices"`
	Addresses   []string `json:"addresses"`
}

func newStation(s *store, receiver bool, name string, screen size) *station {
	return &station{store: s, systemLocale: "en", receiver: receiver, name: name, local: screen, ready: receiver, devices: make(map[string]found), wake: make(chan struct{}, 1)}
}

func (a *station) view() status {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	v := status{settings: a.settings, Locale: a.localeLocked(), Receiver: a.receiver, Name: a.name, Screen: a.local, Other: a.other, Ready: a.ready, Online: a.online, Remote: a.capture.remote() || a.receiving.Load(), Hotkey: a.hotkey.Load(), Message: a.message, Addresses: a.addresses, Devices: []device{}}
	if a.networkError != "" {
		v.Message = a.networkError
	}
	if v.Message != "" {
		v.Message = tr(v.Locale, v.Message)
	}
	if a.Peer == nil {
		for id, d := range a.devices {
			if now.Sub(d.seen) > 8*time.Second {
				delete(a.devices, id)
				continue
			}
			v.Devices = append(v.Devices, d.device)
		}
		sort.Slice(v.Devices, func(i, j int) bool {
			x, y := v.Devices[i], v.Devices[j]
			if x.Name == y.Name {
				return x.IP < y.IP
			}
			return x.Name < y.Name
		})
	}
	deadline := a.armed
	if l := a.active; l != nil && l.protocol == pairProtocol && l.ctx.Err() == nil {
		v.Stage, v.Ticket, v.Candidate, v.CandidateIP = l.stage, l.ticket, l.name, l.ip
		if a.receiver || l.stage == "compare" {
			v.Code = l.code
		}
		if !l.deadline.IsZero() {
			deadline = l.deadline
		}
		v.Pairing = true
	}
	if deadline.After(now) {
		v.Seconds = int(math.Ceil(deadline.Sub(now).Seconds()))
		v.Pairing = true
	}
	return v
}
func (a *station) signal() {
	select {
	case a.wake <- struct{}{}:
	default:
	}
}
func (a *station) environment(d size, ready bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.local == d && a.ready == ready {
		return
	}
	a.local, a.ready = d, ready
	if a.active != nil && a.active.protocol == controlProtocol {
		a.stopLocked()
	}
	a.signal()
}
func (a *station) stopLocked() {
	a.armed = time.Time{}
	a.capture.disarm()
	if a.active != nil {
		a.active.cancel()
	}
	a.online = false
	a.signal()
}
func (a *station) close() {
	a.mu.Lock()
	a.closed = true
	l := a.active
	a.stopLocked()
	a.mu.Unlock()
	// 退出时先让接收循环松开远端按键，再结束 Windows 进程。
	if a.receiver && l != nil && l.protocol == controlProtocol {
		select {
		case <-l.finished:
		case <-time.After(time.Second):
		}
	}
}
func (a *station) pause(v bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	cfg := a.settings
	cfg.Paused = v
	if v {
		a.stopLocked()
		a.Paused = true
	}
	if err := a.save(cfg); err != nil {
		return errors.New("pauseSaveError")
	}
	a.message = ""
	a.signal()
	return nil
}
func (a *station) forget() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.stopLocked()
	cfg := a.settings
	cfg.Peer = nil
	cfg.Paused = false
	if err := a.save(cfg); err != nil {
		a.Paused = true
		return errors.New("settingsSaveError")
	}
	a.message = ""
	a.other = size{}
	a.manualIP = ""
	clear(a.devices)
	return nil
}
func (a *station) changeLayout(l layout) error {
	if !l.valid() || a.receiver {
		return errors.New("layoutInvalid")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.capture.remote() {
		return errors.New("returnToMac")
	}
	cfg := a.settings
	cfg.Layout = l
	if err := a.save(cfg); err != nil {
		return errors.New("layoutSaveError")
	}
	if !a.capture.update(l, a.local, a.other) {
		a.stopLocked()
	}
	return nil
}
func (a *station) openPairing() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.receiver || a.Paused || a.suspended != 0 || a.closed || a.Peer != nil || a.active != nil {
		return errors.New("cannotOpen")
	}
	a.armed = time.Now().Add(2 * time.Minute)
	a.message = ""
	a.signal()
	return nil
}
func (a *station) cancelPairing() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.Peer == nil {
		a.stopLocked()
		a.message = ""
	}
}

func (a *station) verify(ticket, code string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	l := a.active
	if a.receiver || !l.waiting("enter", ticket) {
		return errors.New("expiredCode")
	}
	if code != l.code {
		l.failures++
		if l.failures >= 3 {
			a.stopLocked()
			a.message = "tooManyAttempts"
			return errors.New(a.message)
		}
		return errors.New("wrongCode")
	}
	l.stage = "compare"
	l.advance <- struct{}{}
	return nil
}
func (l *link) waiting(stage, ticket string) bool {
	return l != nil && l.stage == stage && l.ticket == ticket && time.Now().Before(l.deadline) && l.ctx.Err() == nil
}
func (a *station) approve(ticket string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	l := a.active
	if !a.receiver || !l.waiting("approve", ticket) {
		return errors.New("expiredApproval")
	}
	l.stage = "saving"
	l.advance <- struct{}{}
	return nil
}
func (a *station) modeLocked() (string, string) {
	if a.closed || a.suspended != 0 || a.Paused || !a.local.valid() {
		return "", ""
	}
	if a.Peer != nil {
		return controlProtocol, a.Peer.ID
	}
	if !a.receiver || time.Now().Before(a.armed) {
		return pairProtocol, ""
	}
	return "", ""
}
func (a *station) reserve(ip, id string) (*link, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	mode, pin := a.modeLocked()
	if !a.receiver && pin != "" && id == "" {
		id = pin
	}
	if mode == "" || a.active != nil || pin != "" && id != pin || id != "" && !validID(id) {
		return nil, errors.New("cannotJoin")
	}
	ctx, cancel := context.WithCancel(context.Background())
	l := &link{ctx: ctx, cancel: cancel, ip: ip, protocol: mode, expected: id, ticket: rand.Text(), stage: "connecting", advance: make(chan struct{}, 1), finished: make(chan struct{})}
	a.active = l
	if mode == pairProtocol {
		a.message = ""
	}
	return l, nil
}
