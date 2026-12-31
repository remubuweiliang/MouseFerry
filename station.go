package main

import (
	"context"
	"crypto/rand"
	"errors"
	"math"
	"slices"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

type link struct {
	rtt                       roundTrips
	version                   string
	keys                      bool
	fullEdge                  bool
	keyPeers                  []string
	ctx                       context.Context
	cancel                    context.CancelFunc
	protocol, ip, expected    string
	ticket, stage, code, name string
	deadline                  time.Time
	failures                  int
	advance                   chan struct{}
	finished                  chan struct{}
	incoming, online, ready   bool
	monitors                  []monitor
	out                       *packetQueue
	slot                      int
}
type found struct {
	device
	seen time.Time
}

type station struct {
	*store
	mu                           sync.Mutex
	name, platform, systemLocale string
	local                        size
	monitors                     []monitor
	ready, closed                bool
	suspended                    int
	armed                        time.Time
	active                       *link // 每次只显示一组配对码。已有的控制连接独立保持。
	links                        map[string]*link
	message, networkError        string
	devices                      map[string]found
	manual                       map[string]string
	addresses                    []string
	scan                         bool
	lastScan                     time.Time
	interruptions                [maxMachines + 1]uint64
	wake                         chan struct{}
	capture                      capture
	hotkey                       atomic.Bool
	inject                       func([]mouseInput) error
	dst                          target
	desk                         board
	history                      layoutHistory
	self                         int
	revision                     uint64
	turn                         packet
	turnAccepted                 bool
	generation                   uint64
	keyDst                       keyboardTarget
	keyPeers                     []string
	keyReady                     bool
	keyMasks                     [maxMachines + 1]uint8
	keyFocus                     int
	keyEpoch                     uint64
	localPackets                 *packetQueue
	done                         chan struct{}
}
type status struct {
	Health      map[int]linkHealth `json:"health,omitempty"`
	Latency     map[int]int        `json:"latency,omitempty"`
	Language    string             `json:"language,omitempty"`
	Paused      bool               `json:"paused"`
	Guest       bool               `json:"guest"`
	Upgrade     bool               `json:"upgrade"`
	Peers       []member           `json:"peers"`
	Desk        board              `json:"desk"`
	CanUndo     bool               `json:"can_undo,omitempty"`
	CanRedo     bool               `json:"can_redo,omitempty"`
	Self        int                `json:"self"`
	Locale      string             `json:"locale"`
	Platform    string             `json:"platform"`
	Name        string             `json:"name"`
	Ready       bool               `json:"ready"`
	Online      bool               `json:"online"`
	Remote      bool               `json:"remote"`
	Receiving   bool               `json:"receiving"`
	Hotkey      bool               `json:"hotkey"`
	Pairing     bool               `json:"pairing"`
	Stage       string             `json:"stage,omitempty"`
	Ticket      string             `json:"ticket,omitempty"`
	Code        string             `json:"code,omitempty"`
	Candidate   string             `json:"candidate,omitempty"`
	CandidateIP string             `json:"candidate_ip,omitempty"`
	Seconds     int                `json:"seconds,omitempty"`
	Message     string             `json:"message,omitempty"`
	Devices     []device           `json:"devices"`
	Addresses   []string           `json:"addresses"`

	Keyboard  keyboardStatus `json:"keyboard"`
	Crossings crossingCounts `json:"crossings"`
	LastEdge  string         `json:"last_edge,omitempty"`
}

func newStation(s *store, windows bool, name string, screen size) *station {
	platform := "macOS"
	if windows {
		platform = "Windows"
	}
	a := &station{store: s, systemLocale: "en", platform: platform, name: name, local: screen, monitors: single(screen), ready: windows, links: map[string]*link{}, devices: map[string]found{}, manual: map[string]string{}, wake: make(chan struct{}, 1), self: 1, revision: 1, localPackets: newPacketQueue(256), done: make(chan struct{})}
	a.capture.emergency = func() { go a.pause(true) }
	a.desk = a.makeDeskLocked()
	go a.dispatchMouse()
	return a
}
func (a *station) view() status {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	v := status{Language: a.Language, Paused: a.Paused, Guest: a.Guest, Upgrade: a.Upgrade, Platform: a.platform, Locale: a.localeLocked(), Self: a.self, Name: a.name, Ready: a.ready, Desk: a.desk, Hotkey: a.hotkey.Load(), Message: a.message, Addresses: a.addresses, Peers: append([]member{}, a.Trusted...), Devices: []device{}}
	v.Remote, v.Receiving, v.Crossings, v.LastEdge = a.capture.snapshot()
	v.CanUndo, v.CanRedo = len(a.history.undo) > 0, len(a.history.redo) > 0
	v.Keyboard = a.keyboardStatusLocked()
	if len(a.Trusted) > 0 {
		v.Health = make(map[int]linkHealth, len(a.Trusted))
	}
	for _, m := range a.Trusted {
		h := linkHealth{Interruptions: a.interruptions[m.Slot]}
		if l := a.links[m.Device.ID]; l != nil && l.online && l.ctx.Err() == nil {
			v.Online = true
			h.Version, h.Samples = l.version, l.rtt.values()
			if n := len(h.Samples); n > 0 && h.Samples[n-1] > 0 {
				if v.Latency == nil {
					v.Latency = make(map[int]int)
				}
				v.Latency[m.Slot] = h.Samples[n-1]
			}
		}
		v.Health[m.Slot] = h
	}
	if a.networkError != "" {
		v.Message = a.networkError
	}
	if v.Message != "" {
		v.Message = tr(v.Locale, v.Message)
	}
	if !a.Guest && len(a.Trusted) < maxMachines-1 {
		for id, d := range a.devices {
			if now.Sub(d.seen) > 8*time.Second {
				delete(a.devices, id)
				continue
			}
			if a.find(id) < 0 {
				v.Devices = append(v.Devices, d.device)
			}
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
	if l := a.active; l != nil && l.ctx.Err() == nil {
		v.Stage, v.Ticket, v.Candidate, v.CandidateIP = l.stage, l.ticket, l.name, l.ip
		if l.incoming || l.stage == "compare" {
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
func (a *station) environment(s size, ready bool) { a.displaysChanged(single(s), ready) }
func (a *station) displaysChanged(ms []monitor, ready bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sortMonitors(ms)
	if !validMonitors(ms) {
		ms = a.monitors
		ready = false
	}
	if ready && !a.closed && a.suspended == 0 {
		// 桌面恢复后重试系统拒绝的释放操作，成功后不会重复注入。
		if !a.dst.active && a.dst.buttons != 0 {
			a.dst.release()
		}
		if a.keyDst.owner == 0 && a.keyDst.sent != [256]bool{} {
			a.releaseKeysLocked()
		}
	}
	if slices.Equal(ms, a.monitors) && a.ready == ready {
		return
	}
	a.ready = ready
	a.monitors = ms
	a.local = size{ms[0].Width, ms[0].Height}
	for _, l := range a.links {
		l.cancel()
	}
	a.rebuildLocked()
	a.signal()
}
func (a *station) stopLocked() {
	a.armed = time.Time{}
	a.scan = false
	if a.active != nil {
		a.active.cancel()
	}
	for _, l := range a.links {
		l.cancel()
	}
	a.rebuildLocked()
	a.signal()
}
func (a *station) close() {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return
	}
	a.closed = true
	close(a.done)
	a.stopLocked()
	a.mu.Unlock()
}
func (a *station) pause(v bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	cfg := a.settings
	cfg.Paused = v
	if v {
		a.Paused = true
		a.stopLocked()
	}
	if err := a.save(cfg); err != nil {
		return errors.New("pauseSaveError")
	}
	a.message = ""
	a.signal()
	return nil
}
func (a *station) forget(slot int) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	cfg := a.settings
	i := slices.IndexFunc(cfg.Trusted, func(m member) bool { return m.Slot == slot })
	if i < 0 {
		return errors.New("cannotJoin")
	}
	id := cfg.Trusted[i].Device.ID
	if l := a.links[id]; l != nil {
		l.cancel()
	}
	cfg.Trusted = slices.Delete(slices.Clone(cfg.Trusted), i, i+1)
	cfg.Guest = false
	if err := a.save(cfg); err != nil {
		a.Paused = true
		a.stopLocked()
		return errors.New("settingsSaveError")
	}
	a.message = ""
	if a.Guest || slot == 1 {
		a.keyPeers = nil
	} else {
		a.keyPeers = slices.DeleteFunc(a.keyPeers, func(other string) bool { return other == id })
	}
	delete(a.manual, id)
	a.interruptions[slot] = 0
	delete(a.devices, id)
	a.rebuildLocked()
	a.signal()
	return nil
}
func (a *station) openPairing() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.available() || len(a.Trusted) > 0 || a.active != nil {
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
	a.armed = time.Time{}
	if a.active != nil {
		a.active.cancel()
	}
	a.message = ""
	a.signal()
}
func (a *station) verify(ticket, code string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	l := a.active
	if !l.waiting("enter", ticket) || l.incoming {
		return errors.New("expiredCode")
	}
	if code != l.code {
		l.failures++
		if l.failures >= 3 {
			l.cancel()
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
	if !l.waiting("approve", ticket) || !l.incoming {
		return errors.New("expiredApproval")
	}
	l.stage = "saving"
	l.advance <- struct{}{}
	return nil
}
func (a *station) available() bool {
	return !a.closed && a.suspended == 0 && !a.Paused && validMonitors(a.monitors)
}
func (a *station) modeLocked() (string, string) {
	if !a.available() {
		return "", ""
	}
	if a.Guest {
		return controlProtocol, a.Trusted[0].Device.ID
	}
	if time.Now().Before(a.armed) && len(a.Trusted) == 0 {
		return pairProtocol, ""
	}
	return "", ""
}
func (a *station) reserve(ip, id string) (*link, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if id == "" && len(a.Trusted) == 1 {
		id = a.Trusted[0].Device.ID
	}
	if len(a.Trusted) > 0 && a.find(id) < 0 {
		return nil, errors.New("cannotJoin")
	}
	return a.reserveLocked(ip, id, a.find(id) < 0, false)
}
func (a *station) reservePair(ip, id string) (*link, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.reserveLocked(ip, id, true, false)
}
func (a *station) reserveLocked(ip, id string, pair, incoming bool) (*link, error) {
	if !a.available() || id != "" && (!validID(id) || id == a.id) {
		return nil, errors.New("cannotJoin")
	}
	mode := controlProtocol
	if pair {
		if a.active != nil || a.Guest || len(a.Trusted) >= maxMachines-1 || a.find(id) >= 0 || incoming != time.Now().Before(a.armed) {
			return nil, errors.New("cannotJoin")
		}
		mode = pairProtocol
	} else if a.find(id) < 0 || a.links[id] != nil || a.Guest != incoming {
		return nil, errors.New("cannotJoin")
	}
	ctx, cancel := context.WithCancel(context.Background())
	l := &link{ctx: ctx, cancel: cancel, ip: ip, expected: id, incoming: incoming, protocol: mode, ticket: rand.Text(), stage: "connecting", advance: make(chan struct{}, 1), finished: make(chan struct{}), out: newPacketQueue(256)}
	if pair {
		a.active = l
		a.message = ""
	} else {
		l.slot = a.Trusted[a.find(id)].Slot
		a.links[id] = l
	}
	return l, nil
}
