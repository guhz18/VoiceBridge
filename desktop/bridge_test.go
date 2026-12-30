package main

import (
	"bufio"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
)

func TestChanges(t *testing.T) {
	cases := []struct {
		before, after, insert string
		remove                int
	}{
		{"你好", "你好，手机", "，手机", 0}, {"他喜欢成都", "她喜欢重庆", "她喜欢重庆", 5},
		{"声桥👍🏽", "声桥", "", 1}, {"a👩‍💻", "a字", "字", 1}, {"你好", "", "", 2},
		{"abc", "abZc", "Zc", 1}, {"今天我去上学", "今天我去上班", "班", 1},
	}
	for _, c := range cases {
		got := diff(c.before, c.after)
		if got.remove != c.remove || got.insert != c.insert {
			t.Fatal(c, got)
		}
	}
	if validText("\x00") || validText("a\b") || validText(strings.Repeat("字", 2001)) || !validText("看\n到🙂") {
		t.Fatal("input limits")
	}
}

func TestRoutesAndHistory(t *testing.T) {
	h := history{path: filepath.Join(t.TempDir(), "history.txt")}
	writes, copies := 0, 0
	ok := false
	b := bridge{archive: h.save, writeText: func(c change) (uintptr, string) {
		if !ok {
			return 0, "WAIT"
		}
		writes++
		return 123, "OK"
	}, copyText: func(s string) bool { copies++; return s == "复制文字" }}
	m := new(mirror)
	check := func(s string, manual bool, expected string) {
		if r := b.deliver(m, s, manual); r != expected {
			t.Fatalf("%s: %s != %s", s, r, expected)
		}
	}
	check("测试", false, "WAIT")
	if copies != 0 || writes != 0 {
		t.Fatal("automatic attempt touched clipboard or input")
	}
	ok = true
	check("测试", false, "OK")
	check("测试完成", false, "OK")
	check("测试完成", true, "OK")
	if copies != 0 || writes != 2 {
		t.Fatal("duplicate insertion")
	}
	ok = false
	m = new(mirror)
	check("失败", true, "COPY_FAILED")
	check("复制文字", true, "CLIP")
	data, _ := os.ReadFile(h.path)
	if copies != 2 || strings.Count(string(data), "测试") != 1 || strings.Count(string(data), "复制文字") != 1 || strings.Contains(string(data), "失败") {
		t.Fatal(string(data))
	}
	ok = true
	m = new(mirror)
	check("删除我", false, "OK")
	check("", false, "OK")
	after, _ := os.ReadFile(h.path)
	if string(after) != string(data) {
		t.Fatal("draft deletion affected other history")
	}
}
func dummy() *bridge {
	return &bridge{
		archive: func(*mirror, string, string) error { return nil },
		writeText: func(c change) (uintptr, string) {
			if c.full == "无光标" {
				return 0, "WAIT"
			}
			return 42, "OK"
		},
		copyText: func(s string) bool { return true },
	}
}
func TestPairing(t *testing.T) {
	b := dummy()
	if err := b.start("127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	defer b.reset(true)
	token, addr, pin := b.token, b.addr, b.pin
	dial := func(tok, response string) func(string, string) {
		c, err := tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: true})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		hash := sha256.Sum256(c.ConnectionState().PeerCertificates[0].Raw)
		if base64.RawURLEncoding.EncodeToString(hash[:]) != pin {
			t.Fatal("certificate")
		}
		r := bufio.NewReader(c)
		call := func(cmd, expect string) {
			c.SetDeadline(time.Now().Add(2 * time.Second))
			c.Write([]byte(cmd + "\n"))
			line, err := r.ReadString('\n')
			if err != nil || line != expect+"\n" {
				t.Fatalf("reply %q, error %v", line, err)
			}
		}
		call("TYPEWIFI/1 "+tok, response)
		return call
	}
	dial("wrong", "EXPIRED")
	c := dial(token, "OK")
	dial(token, "EXPIRED")
	c("TEXT YQ", "OK")
	c("TEXT CA", "INVALID")
	c("SEND ", "INVALID")
	c("KEY Return", "INVALID")
	b.toggle()
	c("SEND YQ", "PAUSED")
	c("PING", "PAUSED")
	b.toggle()
	c("NEW", "OK")
	c("PING", "OK")
	b.reset(false)
	dial(token, "EXPIRED")
	b.Lock()
	b.expiry = time.Now().Add(-time.Minute)
	b.Unlock()
	if b.snapshot().qr == "" {
		t.Fatal("renew")
	}
}

func TestRenderAndAndroid(t *testing.T) {
	b := dummy()
	ip := "127.0.0.1"
	jdk := os.Getenv("TEST_JDK")
	if jdk != "" {
		ip = addresses()[0].ip
	}
	if err := b.start(ip); err != nil {
		t.Fatal(err)
	}
	defer b.reset(true)
	d := &display{bridge: b, faces: map[int]font.Face{}, networks: []network{{ip, 0}, {"10.0.0.2", 0}}}
	d.fonts[0], _ = opentype.Parse(regular)
	d.fonts[1], _ = opentype.Parse(bold)
	for _, scale := range []float64{1, 1.25, 1.5, 2} {
		img := d.render(scale)
		if img.Rect.Dx() != d.p(width) {
			t.Fatal(scale)
		}
	}
	if jdk == "" {
		return
	}
	save := func(name string) {
		f, e := os.Create("../.tools/" + name + ".png")
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		if err := png.Encode(f, d.render(1)); err != nil {
			t.Fatal(err)
		}
	}
	save("pair")
	cp := "../.tools/apk/classes;../.tools/core-3.5.3.jar;../.tools/test-java"
	compile := exec.Command(filepath.Join(jdk, "bin", "javac.exe"), "-encoding", "UTF-8", "-cp", cp, "-d", "../.tools/test-java", "../tests/ClientCheck.java")
	if out, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
	cmd := exec.Command(filepath.Join(jdk, "bin", "java.exe"), "-cp", cp, "cn.shengqiao.typewifi.ClientCheck", "../.tools/pair.png")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v", out, err)
	}
	t.Log(string(out))
	b.reset(true)
	b.state = state{addr: "192.168.1.5:53001", peer: "192.168.1.87", message: "CLIP", count: 123}
	save("connected")
}
