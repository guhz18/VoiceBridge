package main

import (
	"image"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var (
	user          = syscall.NewLazyDLL("user32.dll")
	kernel        = syscall.NewLazyDLL("kernel32.dll")
	gdi           = syscall.NewLazyDLL("gdi32.dll")
	getThreadInfo = user.NewProc("GetGUIThreadInfo")
	getAsyncKey   = user.NewProc("GetAsyncKeyState")
	sendInput     = user.NewProc("SendInput")
	mainWindow    uintptr
)

//go:uintptrescapes
func u(name string, args ...uintptr) uintptr {
	r, _, _ := user.NewProc(name).Call(args...)
	return r
}
func k(name string, args ...uintptr) uintptr {
	r, _, _ := kernel.NewProc(name).Call(args...)
	return r
}
func wide(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func openHistory(path string) bool {
	cmd := exec.Command("notepad.exe", path)
	if cmd.Start() != nil {
		return false
	}
	go cmd.Wait()
	return true
}

type rect struct{ left, top, right, bottom int32 }
type guiInfo struct {
	size, flags                               uint32
	active, focus, capture, menu, move, caret uintptr
	box                                       rect
}

func foreground() guiInfo {
	var info guiInfo
	info.size = uint32(unsafe.Sizeof(info))
	ok, _, _ := getThreadInfo.Call(0, uintptr(unsafe.Pointer(&info)))
	if ok == 0 || info.flags&0x1e != 0 || info.focus == 0 || info.active == mainWindow {
		return guiInfo{}
	}
	return info
}

type inputEvent struct {
	kind, pad              uint32
	key, scan              uint16
	flags, stamp, reserved uint32
	extra, padding         uintptr
}

func events(c change) []inputEvent {
	// KEYEVENTF_UNICODE allows Chinese and supplementary characters without
	// changing the user's keyboard layout or temporarily replacing the clipboard.
	out := make([]inputEvent, 0, 2*(c.remove+len(c.insert)))
	pair := func(vk, scan uint16, flags uint32) {
		e := inputEvent{kind: 1, key: vk, scan: scan, flags: flags}
		out = append(out, e)
		e.flags |= 2
		out = append(out, e)
	}
	for i := 0; i < c.remove; i++ {
		pair(8, 0, 0)
	}
	for _, s := range utf16.Encode([]rune(c.insert)) {
		if s == 10 {
			s = 13
		}
		pair(0, s, 4)
	}
	return out
}

var winPosition struct {
	sync.Mutex
	focus uintptr
	box   rect
}

func windowsInput(c change) (uintptr, string) {
	winPosition.Lock()
	defer winPosition.Unlock()
	info := foreground()
	if info.focus == 0 {
		return 0, "WAIT"
	}
	if c.target != 0 && info.focus != c.target {
		return 0, "MOVED"
	}
	var name [128]uint16
	user.NewProc("GetClassNameW").Call(info.focus, uintptr(unsafe.Pointer(&name[0])), 128)
	class := strings.ToLower(syscall.UTF16ToString(name[:]))
	if class == "edit" || strings.HasPrefix(class, "richedit") {
		style := u("GetWindowLongW", info.focus, ^uintptr(15))
		if style&0x820 != 0 {
			return 0, "WAIT"
		} // ES_READONLY or ES_PASSWORD
	}
	if c.target != 0 && winPosition.focus == c.target && info.caret != 0 &&
		winPosition.box.bottom > winPosition.box.top && winPosition.box != info.box {
		return 0, "MOVED"
	}
	if info.caret == 0 || info.box.bottom <= info.box.top {
		if !hasEditableFocus() {
			return 0, "WAIT"
		}
	}
	for _, key := range []uintptr{16, 17, 18, 91, 92} {
		if v, _, _ := getAsyncKey.Call(key); v&0x8000 != 0 {
			return 0, "WAIT"
		}
	}
	data := events(c)
	if foreground().focus != info.focus {
		return 0, "WAIT"
	}
	if len(data) == 0 {
		return info.focus, "OK"
	}
	n, _, _ := sendInput.Call(uintptr(len(data)), uintptr(unsafe.Pointer(&data[0])), unsafe.Sizeof(inputEvent{}))
	if n == 0 {
		return 0, "WAIT"
	}
	if int(n) != len(data) {
		return 0, "RESET"
	}
	winPosition.focus = 0
	if info.caret != 0 {
		time.Sleep(38 * time.Millisecond)
		after := foreground()
		if after.focus == info.focus && after.caret != 0 && after.box != info.box {
			winPosition.focus = after.focus
			winPosition.box = after.box
		}
	}
	return info.focus, "OK"
}
func windowsCopy(s string) bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	text, err := syscall.UTF16FromString(s)
	if err != nil {
		return false
	}
	for i := 0; i < 6; i++ {
		if u("OpenClipboard", mainWindow) == 0 {
			time.Sleep(25 * time.Millisecond)
			continue
		}
		defer u("CloseClipboard")
		mem := k("GlobalAlloc", 2, uintptr(len(text)*2))
		if mem == 0 {
			return false
		}
		dst := k("GlobalLock", mem)
		if dst == 0 {
			k("GlobalFree", mem)
			return false
		}
		kernel.NewProc("RtlMoveMemory").Call(dst, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)*2))
		k("GlobalUnlock", mem)
		if u("EmptyClipboard") == 0 || u("SetClipboardData", 13, mem) == 0 {
			k("GlobalFree", mem)
			return false
		}
		return true
	}
	return false
}

// A number of browsers paint their own caret. Check the focused UI Automation
// element for an editable value in that case. Never read the field's content.
type guid struct {
	a    uint32
	b, c uint16
	d    [8]byte
}
type com struct{ vt *[96]uintptr }

//go:uintptrescapes
func (p *com) call(i int, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(p.vt[i], append([]uintptr{uintptr(unsafe.Pointer(p))}, args...)...)
	return r
}
func hasEditableFocus() bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ole := syscall.NewLazyDLL("ole32.dll")
	hr, _, _ := ole.NewProc("CoInitializeEx").Call(0, 0)
	if int32(hr) < 0 {
		return false
	}
	defer ole.NewProc("CoUninitialize").Call()
	class := guid{0xff48dba4, 0x60ef, 0x4201, [8]byte{0xaa, 0x87, 0x54, 0x10, 0x3e, 0xef, 0x59, 0x4e}}
	iid := guid{0x30cbe57d, 0xd9d0, 0x452a, [8]byte{0xab, 0x13, 0x7a, 0xc5, 0xac, 0x48, 0x25, 0xee}}
	var auto, el, pattern *com
	hr, _, _ = ole.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(&class)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&auto)))
	if int32(hr) < 0 || auto == nil {
		return false
	}
	defer auto.call(2)
	if auto.call(8, uintptr(unsafe.Pointer(&el))) != 0 || el == nil {
		return false
	}
	defer el.call(2)
	var typ, focused, password int32
	// IUIAutomationElement: CurrentControlType, CurrentHasKeyboardFocus, CurrentIsPassword.
	if el.call(21, uintptr(unsafe.Pointer(&typ))) != 0 || (typ != 50004 && typ != 50030) ||
		el.call(26, uintptr(unsafe.Pointer(&focused))) != 0 || focused == 0 || el.call(35, uintptr(unsafe.Pointer(&password))) != 0 || password != 0 {
		return false
	}
	valIID := guid{0xa94cd8b1, 0x0844, 0x4cd6, [8]byte{0x9d, 0x2d, 0x64, 0x05, 0x37, 0xab, 0x39, 0xe9}}
	if el.call(14, 10002, uintptr(unsafe.Pointer(&valIID)), uintptr(unsafe.Pointer(&pattern))) != 0 || pattern == nil {
		return false
	}
	defer pattern.call(2)
	var readonly int32
	return pattern.call(5, uintptr(unsafe.Pointer(&readonly))) == 0 && readonly == 0
}

type windowClass struct {
	style                               uint32
	proc                                uintptr
	classExtra, winExtra                int32
	instance, icon, cursor, brush, menu uintptr
	name                                *uint16
}
type bitmap struct {
	size         uint32
	w, h         int32
	planes, bits uint16
	rest         [6]uint32
}

func pixels(img *image.RGBA) []byte {
	p := append([]byte(nil), img.Pix...)
	for i := 0; i < len(p); i += 4 {
		p[i], p[i+2] = p[i+2], p[i]
	}
	return p
}
func runWindow(d *display) {
	u("SetProcessDPIAware")
	dc := u("GetDC", 0)
	dpi, _, _ := gdi.NewProc("GetDeviceCaps").Call(dc, 88)
	u("ReleaseDC", 0, dc)
	scale := float64(dpi) / 96
	if scale < 1 {
		scale = 1
	}
	d.scale = scale
	arrow, hand := u("LoadCursorW", 0, 32512), u("LoadCursorW", 0, 32649)
	instance := k("GetModuleHandleW", 0)
	name := wide("TypeMobileWiFi")
	icon := u("LoadIconW", instance, 1)
	if icon == 0 {
		icon = u("LoadIconW", 0, 32512)
	}
	var paint [96]byte
	var last *image.RGBA
	var pix []byte
	proc := syscall.NewCallback(func(hwnd, msg, w, l uintptr) uintptr {
		switch msg {
		case 2:
			u("PostQuitMessage", 0)
			return 0
		case 20:
			return 1
		case 15:
			dc := u("BeginPaint", hwnd, uintptr(unsafe.Pointer(&paint)))
			img := d.render(scale)
			if last != img {
				pix = pixels(img)
				last = img
			}
			w, h := img.Rect.Dx(), img.Rect.Dy()
			bi := bitmap{size: 40, w: int32(w), h: -int32(h), planes: 1, bits: 32}
			gdi.NewProc("SetDIBitsToDevice").Call(dc, 0, 0, uintptr(w), uintptr(h), 0, 0, 0, uintptr(h), uintptr(unsafe.Pointer(&pix[0])), uintptr(unsafe.Pointer(&bi)), 0)
			u("EndPaint", hwnd, uintptr(unsafe.Pointer(&paint)))
			return 0
		case 275:
			if d.tick() {
				u("InvalidateRect", hwnd, 0, 0)
			}
			return 0
		case 512, 514:
			x, y := int(float64(int16(l))/scale), int(float64(int16(l>>16))/scale)
			prev := d.hover
			d.hover = d.hit(x, y)
			if d.hover != "" {
				u("SetCursor", hand)
			} else {
				u("SetCursor", arrow)
			}
			if msg == 514 {
				d.click(x, y)
			}
			if prev != d.hover || msg == 514 {
				u("InvalidateRect", hwnd, 0, 0)
			}
			return 0
		}
		return u("DefWindowProcW", hwnd, msg, w, l)
	})
	wc := windowClass{proc: proc, instance: instance, icon: icon, cursor: arrow, name: name}
	if u("RegisterClassW", uintptr(unsafe.Pointer(&wc))) == 0 {
		return
	}
	style := uintptr(0x00ca0000)
	r := rect{right: int32(d.p(width)), bottom: int32(d.p(height))}
	u("AdjustWindowRect", uintptr(unsafe.Pointer(&r)), style, 0)
	w, h := uintptr(r.right-r.left), uintptr(r.bottom-r.top)
	x, y := (u("GetSystemMetrics", 0)-w)/2, (u("GetSystemMetrics", 1)-h)/2
	title := wide("声桥 · 手机输入助手")
	mainWindow = u("CreateWindowExW", 0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(title)), style, x, y, w, h, 0, 0, instance, 0)
	if mainWindow == 0 {
		return
	}
	d.writeText = windowsInput
	d.copyText = windowsCopy
	u("SetTimer", mainWindow, 1, 230, 0)
	u("ShowWindow", mainWindow, 1)
	u("UpdateWindow", mainWindow)
	var msg [64]byte
	for int32(u("GetMessageW", uintptr(unsafe.Pointer(&msg)), 0, 0, 0)) > 0 {
		u("TranslateMessage", uintptr(unsafe.Pointer(&msg)))
		u("DispatchMessageW", uintptr(unsafe.Pointer(&msg)))
	}
	runtime.KeepAlive(name)
	runtime.KeepAlive(title)
}
