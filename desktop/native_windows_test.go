package main

import (
	"os"
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestWindowsLayout(t *testing.T) {
	if unsafe.Sizeof(inputEvent{}) != 40 || unsafe.Sizeof(guiInfo{}) != 72 {
		t.Fatal("win64 ABI")
	}
	if len(events(change{remove: 2, insert: "中🙂"})) != 10 {
		t.Fatal("UTF-16")
	}
}

// Only send to our own temporary EDIT, and only while it holds the foreground.
func TestWindowsEdit(t *testing.T) {
	if os.Getenv("TEST_NATIVE") != "1" {
		t.Skip("opt-in GUI test")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	cl := wide("EDIT")
	testtitle := wide("TypeMobile Focus Test")
	h := u("CreateWindowExW", 0, uintptr(unsafe.Pointer(cl)), uintptr(unsafe.Pointer(testtitle)), 0x10c00004, 100, 100, 330, 95, 0, 0, k("GetModuleHandleW", 0), 0)
	if h == 0 {
		t.Fatal("window")
	}
	defer u("DestroyWindow", h)
	u("ShowWindow", h, 5)
	fg := u("SetForegroundWindow", h)
	u("SetFocus", h)
	pump := func() {
		var msg [64]byte
		end := time.Now().Add(160 * time.Millisecond)
		for time.Now().Before(end) {
			for u("PeekMessageW", uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1) != 0 {
				u("TranslateMessage", uintptr(unsafe.Pointer(&msg)))
				u("DispatchMessageW", uintptr(unsafe.Pointer(&msg)))
			}
			time.Sleep(4 * time.Millisecond)
		}
	}
	pump()
	for end := time.Now().Add(70 * time.Second); time.Now().Before(end) && foreground().focus != h; {
		pump()
	}
	if foreground().focus != h {
		t.Fatalf("test window %x did not receive focus, set=%v, local=%x, fg=%x global=%+v", h, fg, u("GetFocus"), u("GetForegroundWindow"), foreground())
	}
	u("SetWindowTextW", h, 0)
	before := ""
	for _, value := range []string{"语音转发", "语音转发，测试", "语音转发，成功", "语音转发，成功🙂"} {
		c := diff(before, value)
		c.target = h
		if _, r := windowsInput(c); r != "OK" {
			t.Fatal(r)
		}
		pump()
		var buf [512]uint16
		u("GetWindowTextW", h, uintptr(unsafe.Pointer(&buf[0])), 512)
		if got := syscall.UTF16ToString(buf[:]); got != value {
			t.Fatalf("got %q, want %q", got, value)
		}
		before = value
	}
	runtime.KeepAlive(cl)
}
