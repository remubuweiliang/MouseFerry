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
	pairProtocol    = "mouseferry-pair/1"
	controlProtocol = "mouseferry-control/1"
)

type device struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	IP   string `json:"ip"`
}
type settings struct {
	Language string  `json:"language,omitempty"`
	Layout   layout  `json:"layout"`
	Peer     *device `json:"peer,omitempty"`
	Paused   bool    `json:"paused"`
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
	s := &store{dir: dir, settings: settings{Layout: defaultLayout()}}
	b, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err == nil {
		var cfg settings
		if json.Unmarshal(b, &cfg) != nil || !cfg.Layout.valid() || (cfg.Peer != nil && !validID(cfg.Peer.ID)) {
			return nil, errors.New("设置文件损坏，请检查 settings.json")
		}
		// 不支持的旧语言回退到系统设置，保留布局和信任关系。
		if catalogs[cfg.Language] == nil {
			cfg.Language = ""
		}
		s.settings = cfg
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	path := filepath.Join(dir, "identity")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if s.Peer != nil {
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
