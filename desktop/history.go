package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// One record per mobile draft. Only replace the exact tail we wrote previously,
// so an external edit to the file never gets silently overwritten.
type history struct {
	sync.Mutex
	path   string
	last   *mirror
	offset int64
	tail   []byte
}

func (h *history) open() (*os.File, error) {
	if h.path != "" {
		return os.OpenFile(h.path, os.O_RDWR|os.O_CREATE, 0600)
	}
	exe, _ := os.Executable()
	config, _ := os.UserConfigDir()
	for _, dir := range []string{filepath.Dir(exe), filepath.Join(config, "TypeMobileWiFi")} {
		if !filepath.IsAbs(dir) {
			continue
		}
		if os.MkdirAll(dir, 0700) != nil {
			continue
		}
		path := filepath.Join(dir, "声桥-发送历史.txt")
		f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
		if err == nil {
			h.path = path
			return f, nil
		}
	}
	return nil, os.ErrPermission
}
func (h *history) save(id *mirror, s, result string) error {
	h.Lock()
	defer h.Unlock()
	f, err := h.open()
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	at := info.Size()
	if h.last == id && at == h.offset+int64(len(h.tail)) {
		prev := make([]byte, len(h.tail))
		if _, e := f.ReadAt(prev, h.offset); e == nil && bytes.Equal(prev, h.tail) {
			at = h.offset
		}
	}
	var data []byte
	if s != "" {
		how := "光标"
		if result == "CLIP" {
			how = "剪贴板"
		}
		data = []byte(fmt.Sprintf("[%s · %s]\r\n%s\r\n\r\n", time.Now().Format("2006-01-02 15:04:05"), how, s))
	}
	if _, err = f.WriteAt(data, at); err != nil {
		return err
	}
	if err = f.Truncate(at + int64(len(data))); err != nil {
		return err
	}
	h.last, h.offset, h.tail = id, at, data
	return nil
}
func (h *history) show() bool {
	h.Lock()
	defer h.Unlock()
	f, e := h.open()
	if e != nil {
		return false
	}
	f.Close()
	return openHistory(h.path)
}
