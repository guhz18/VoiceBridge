package main

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"errors"
	"math/big"
	"net"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

const pairLifetime = 5 * time.Minute
const maxChars = 2000

type network struct {
	ip     string
	weight int
}

func addresses() []network {
	var out []network
	ifs, _ := net.Interfaces()
	for _, nic := range ifs {
		if nic.Flags&net.FlagUp == 0 || nic.Flags&net.FlagLoopback != 0 {
			continue
		}
		name := strings.ToLower(nic.Name)
		score := 0
		for _, v := range []string{"wi-fi", "wireless", "wlan", "无线", "wlp"} {
			if strings.Contains(name, v) {
				score += 10
			}
		}
		for _, v := range []string{"virtual", "vmware", "vethernet", "docker", "virbr", "vbox", "tailscale", "tun", "vpn", "wsl", "br-"} {
			if strings.Contains(name, v) {
				score -= 40
			}
		}
		addrs, _ := nic.Addrs()
		for _, a := range addrs {
			ip, _, err := net.ParseCIDR(a.String())
			if err == nil && ip.To4() != nil && ip.IsPrivate() {
				out = append(out, network{ip.String(), score})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].weight > out[j].weight })
	return out
}

type state struct {
	addr, qr, peer, message string
	paused                  bool
	count                   int
	expiry                  time.Time
}
type bridge struct {
	sync.Mutex
	state
	pin, token string
	ln         net.Listener
	active     net.Conn
	writeText  func(change) (uintptr, string)
	archive    func(*mirror, string, string) error
	copyText   func(string) bool
}

func identity() (*tls.Config, string, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, "", err
	}
	cert := x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(1, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	cert.Subject = pkix.Name{CommonName: "TypeMobile WiFi"}
	der, err := x509.CreateCertificate(rand.Reader, &cert, &cert, key.Public(), key)
	if err != nil {
		return nil, "", err
	}
	fingerprint := sha256.Sum256(der)
	cfg := &tls.Config{
		MinVersion:   tls.VersionTLS12,
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
	}
	return cfg, base64.RawURLEncoding.EncodeToString(fingerprint[:]), nil
}

func (b *bridge) start(ip string) error {
	if ip == "" {
		return errors.New("未找到局域网地址，请先连接 Wi-Fi")
	}
	cfg, pin, err := identity()
	if err != nil {
		return errors.New("无法创建配对证书")
	}
	ln, err := tls.Listen("tcp4", net.JoinHostPort(ip, "0"), cfg)
	if err != nil {
		return errors.New("无法监听这个地址，请重试或切换网卡")
	}
	b.Lock()
	b.ln = ln
	b.addr = ln.Addr().String()
	b.pin = pin
	b.renew()
	b.Unlock()
	go b.accept(ln)
	return nil
}

// Call under lock. Each QR authorizes exactly one TLS connection.
func (b *bridge) renew() {
	var buf [18]byte
	rand.Read(buf[:])
	b.token = base64.RawURLEncoding.EncodeToString(buf[:])
	b.state = state{addr: b.addr, expiry: time.Now().Add(pairLifetime),
		qr: "typewifi://" + b.addr + "/" + b.token + "#" + b.pin}
}
func (b *bridge) reset(stop bool) {
	b.Lock()
	defer b.Unlock()
	if b.active != nil {
		b.active.Close()
		b.active = nil
	}
	if stop {
		if b.ln != nil {
			b.ln.Close()
			b.ln = nil
		}
		b.state = state{}
		b.token = ""
	} else if b.ln != nil {
		b.renew()
	}
}
func (b *bridge) toggle() {
	b.Lock()
	defer b.Unlock()
	if b.active != nil {
		b.paused = !b.paused
		b.message = ""
	}
}
func (b *bridge) snapshot() state {
	b.Lock()
	defer b.Unlock()
	if b.ln != nil && b.active == nil && time.Now().After(b.expiry) {
		b.renew()
	}
	return b.state
}
func (b *bridge) accept(ln net.Listener) {
	slots := make(chan struct{}, 8)
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		ip := c.RemoteAddr().(*net.TCPAddr).IP
		if !ip.IsPrivate() && !ip.IsLoopback() {
			c.Close()
			continue
		}
		select {
		case slots <- struct{}{}:
			go func() { defer func() { <-slots }(); b.serve(c) }()
		default:
			c.Close()
		}
	}
}
func (b *bridge) serve(c net.Conn) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(6 * time.Second))
	scan := bufio.NewScanner(c)
	scan.Buffer(make([]byte, 1024), maxChars*6+32)
	if !scan.Scan() {
		return
	}
	hello := scan.Text()
	b.Lock()
	ok := b.token != "" && b.active == nil && time.Now().Before(b.expiry) &&
		subtle.ConstantTimeCompare([]byte(hello), []byte("TYPEWIFI/1 "+b.token)) == 1
	if !ok {
		b.Unlock()
		c.Write([]byte("EXPIRED\n"))
		return
	}
	b.peer, _, _ = net.SplitHostPort(c.RemoteAddr().String())
	b.active = c
	b.token = ""
	b.qr = ""
	b.Unlock()
	defer func() {
		b.Lock()
		defer b.Unlock()
		if b.active == c {
			b.active = nil
			b.renew()
		}
	}()
	reply := "OK"
	segment := new(mirror)
	for {
		c.SetDeadline(time.Now().Add(14 * time.Second))
		if _, err := c.Write([]byte(reply + "\n")); err != nil {
			return
		}
		if !scan.Scan() {
			return
		}
		line := scan.Text()
		b.Lock()
		if b.active != c {
			b.Unlock()
			return
		}
		paused := b.paused
		b.Unlock()
		switch {
		case line == "PING":
			if paused {
				reply = "PAUSED"
			} else {
				reply = "OK"
			}
		case line == "NEW":
			segment = new(mirror)
			reply = "OK"
			b.Lock()
			if b.active == c {
				b.message = ""
				b.count = 0
			}
			b.Unlock()
		case !strings.HasPrefix(line, "TEXT ") && !strings.HasPrefix(line, "SEND "):
			reply = "INVALID"
		case paused:
			reply = "PAUSED"
		default:
			decoded, err := base64.RawURLEncoding.DecodeString(line[5:])
			next := string(decoded)
			commit := line[:4] == "SEND"
			if err != nil || !validText(next) || (commit && next == "") {
				reply = "INVALID"
				continue
			}
			reply = b.deliver(segment, next, commit)
			if commit && (reply == "OK" || reply == "CLIP") {
				segment = new(mirror)
			}
			b.Lock()
			if b.active == c {
				if reply == "OK" || reply == "CLIP" {
					b.count = utf8.RuneCountInString(next)
				}
				b.message = reply
			}
			b.Unlock()
		}
	}
}

func (b *bridge) deliver(m *mirror, next string, commit bool) string {
	result := m.update(next, b.writeText)
	// Only an explicit send is allowed to touch the clipboard.
	if commit && result != "OK" {
		if !b.copyText(next) {
			return "COPY_FAILED"
		}
		result = "CLIP"
	}
	if result == "OK" || result == "CLIP" {
		if b.archive(m, next, result) != nil {
			return "HISTORY"
		}
	}
	return result
}

func validText(s string) bool {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > maxChars {
		return false
	}
	for _, r := range s {
		if (unicode.IsControl(r) && r != '\n') || r == '\u2028' || r == '\u2029' {
			return false
		}
	}
	return true
}

// The phone sends complete snapshots. Only change the suffix of the current
// segment. No network command can request arbitrary keys or a deletion count.
type mirror struct {
	text      string
	target    uintptr
	uncertain bool
}
type change struct {
	target       uintptr
	remove       int
	insert       string
	before, full string
}

func diff(old, next string) change {
	a, b := uniseg.NewGraphemes(old), uniseg.NewGraphemes(next)
	end := 0
	for a.Next() && b.Next() && a.Str() == b.Str() {
		_, end = a.Positions()
	}
	return change{remove: uniseg.GraphemeClusterCount(old[end:]), insert: next[end:], before: old, full: next}
}
func (m *mirror) update(next string, write func(change) (uintptr, string)) string {
	if m.uncertain {
		return "RESET"
	}
	if m.text == next {
		return "OK"
	}
	step := diff(m.text, next)
	step.target = m.target
	target, result := write(step)
	if result == "OK" {
		m.text = next
		m.target = target
		if next == "" {
			m.target = 0
		}
	} else if result == "RESET" {
		m.uncertain = true
	}
	return result
}
