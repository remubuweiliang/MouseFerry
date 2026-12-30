package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"time"
)

const (
	pairProtocol    = "mouseferry-pair/2"
	controlProtocol = "mouseferry-control/2"
)

type device struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	IP       string `json:"ip"`
	Platform string `json:"platform,omitempty"`
}
type member struct {
	Device device `json:"device"`
	Slot   int    `json:"slot"`
	Speed  int    `json:"speed"`
}
type profile struct {
	Key    string      `json:"key"`
	Places []placement `json:"places"`
}
type settings struct {
	Version  int       `json:"version"`
	Language string    `json:"language,omitempty"`
	Paused   bool      `json:"paused"`
	Guest    bool      `json:"guest"`
	Upgrade  bool      `json:"upgrade,omitempty"`
	Trusted  []member  `json:"trusted,omitempty"`
	Rules    rules     `json:"rules"`
	Speed    int       `json:"speed"`
	Profiles []profile `json:"profiles,omitempty"`
}

func defaults() settings { return settings{Version: 3, Rules: defaultRules(), Speed: 100} }
func (cfg settings) valid() bool {
	if cfg.Version != 3 || len(cfg.Trusted) >= maxMachines || cfg.Guest && len(cfg.Trusted) != 1 || !cfg.Rules.valid() || cfg.Speed < 50 || cfg.Speed > 300 || len(cfg.Profiles) > 64 {
		return false
	}
	ids := map[string]bool{}
	slots := map[int]bool{}
	for _, m := range cfg.Trusted {
		if !validID(m.Device.ID) || ids[m.Device.ID] || m.Slot < 1 || m.Slot > maxMachines || slots[m.Slot] || m.Speed < 50 || m.Speed > 300 || cfg.Guest != (m.Slot == 1) {
			return false
		}
		ids[m.Device.ID], slots[m.Slot] = true, true
	}
	for _, p := range cfg.Profiles {
		if !validID(p.Key) || len(p.Places) > maxMachines*maxDisplays {
			return false
		}
		for _, place := range p.Places {
			if !place.valid() {
				return false
			}
		}
	}
	return true
}
func (cfg settings) find(id string) int {
	for i, m := range cfg.Trusted {
		if m.Device.ID == id {
			return i
		}
	}
	return -1
}
func (cfg settings) nextSlot() int {
	var used [maxMachines + 1]bool
	for _, m := range cfg.Trusted {
		used[m.Slot] = true
	}
	for i := 2; i <= maxMachines; i++ {
		if !used[i] {
			return i
		}
	}
	return 0
}
func readSettings(b []byte) (settings, error) {
	var cfg settings
	bad := errors.New("设置文件损坏，请检查 settings.json")
	if json.Unmarshal(b, &cfg) != nil {
		return cfg, bad
	}
	if cfg.Version == 0 {
		// 旧授权只允许 Mac 单向控制 Windows，不能升级成互控或授权其他组员。
		var old struct {
			Peer   *device `json:"peer"`
			Layout struct {
				Side         string
				Scale, Speed int
				Reverse      bool
			} `json:"layout"`
		}
		if json.Unmarshal(b, &old) != nil || old.Layout.Scale < 50 || old.Layout.Scale > 160 || old.Layout.Speed < 50 || old.Layout.Speed > 300 || old.Peer != nil && !validID(old.Peer.ID) {
			return cfg, bad
		}
		switch old.Layout.Side {
		case "left", "right", "top", "bottom":
		default:
			return cfg, bad
		}
		d := defaults()
		d.Language, d.Paused, d.Upgrade, d.Rules.Reverse = cfg.Language, cfg.Paused, old.Peer != nil, old.Layout.Reverse
		cfg = d
	}
	if !cfg.valid() {
		return cfg, bad
	}
	if catalogs[cfg.Language] == nil {
		cfg.Language = ""
	}
	return cfg, nil
}

type store struct {
	dir, id string
	cert    tls.Certificate
	settings
}

func openStore(dir string) (*store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	s := &store{dir: dir, settings: defaults()}
	b, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err == nil {
		if s.settings, err = readSettings(b); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	path := filepath.Join(dir, "identity")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if len(s.Trusted) > 0 || s.Upgrade {
			return nil, errors.New("已配对设备的身份文件丢失")
		}
		seed := make([]byte, ed25519.SeedSize)
		if _, err = rand.Read(seed); err != nil {
			return nil, err
		}
		if data, err = protectKey(seed); err != nil {
			return nil, err
		}
		if err = saveFile(path, data); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	seed, err := unprotectKey(data)
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("无法读取本机身份文件")
	}
	key := ed25519.NewKeyFromSeed(seed)
	pub := key.Public().(ed25519.PublicKey)
	now := time.Now()
	leaf := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: now.Add(-24 * time.Hour), NotAfter: now.AddDate(1, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, leaf, leaf, pub, key)
	if err != nil {
		return nil, err
	}
	s.id = keyID(pub)
	s.cert = tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
	return s, nil
}
func (s *store) save(cfg settings) error {
	if !cfg.valid() {
		return errors.New("无效的设备或布局设置")
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := saveFile(filepath.Join(s.dir, "settings.json"), b); err != nil {
		return err
	}
	s.settings = cfg
	return nil
}
func saveFile(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".mf-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func validID(id string) bool             { _, err := hex.DecodeString(id); return len(id) == 64 && err == nil }
func keyID(pub ed25519.PublicKey) string { return fmt.Sprintf("%x", sha256.Sum256(pub)) }
func peerID(cs tls.ConnectionState) string {
	if len(cs.PeerCertificates) != 1 {
		return ""
	}
	pub, ok := cs.PeerCertificates[0].PublicKey.(ed25519.PublicKey)
	if !ok {
		return ""
	}
	return keyID(pub)
}
func (s *store) tlsConfig(server bool, protocol, pin string) *tls.Config {
	cfg := &tls.Config{
		MinVersion:             tls.VersionTLS13,
		Certificates:           []tls.Certificate{s.cert},
		NextProtos:             []string{protocol},
		SessionTicketsDisabled: true,
		// 点对点连接没有公共域名或 CA。双端校验持有的公钥，配对通道只允许人工确认。
		VerifyConnection: func(cs tls.ConnectionState) error {
			id := peerID(cs)
			if id == "" || id == s.id || cs.NegotiatedProtocol != protocol {
				return errors.New("设备或协议不匹配")
			}
			if protocol == pairProtocol && pin == "" {
				return nil
			}
			if protocol != controlProtocol || pin != id {
				return errors.New("对方并非已配对设备")
			}
			return nil
		},
	}
	if server {
		cfg.ClientAuth = tls.RequireAnyClientCert
	} else {
		cfg.InsecureSkipVerify = true
	} // 由上面的 VerifyConnection 双向验证
	return cfg
}

// 两台电脑独立显示或校验同一条 TLS 会话的短认证串，不把配对码放入网络消息。
func pairCode(c *tls.Conn) (string, error) {
	cs := c.ConnectionState()
	if !cs.HandshakeComplete || cs.NegotiatedProtocol != pairProtocol {
		return "", errors.New("非配对会话")
	}
	data, err := cs.ExportKeyingMaterial("EXPORTER-MouseFerry-pair-v1", nil, 8)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%08d", binary.BigEndian.Uint64(data)%100000000), nil
}
