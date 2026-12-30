package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"time"
	"unicode/utf8"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/godbus/dbus/v5"
)

func openHistory(path string) bool {
	for _, args := range [][]string{{"xdg-open", path}, {"gio", "open", path}} {
		if cmd := exec.Command(args[0], args[1:]...); cmd.Start() == nil {
			go cmd.Wait()
			return true
		}
	}
	return false
}

type widget struct {
	Bus  string
	Path dbus.ObjectPath
}
type accessibility struct {
	sync.Mutex
	conn       *dbus.Conn
	last       widget
	generation uintptr
	caret      int32
}

const atspi = "org.a11y.atspi."
const focusMask = 1<<12 | 1<<7

func (a *accessibility) connect(ctx context.Context) bool {
	if a.conn != nil && a.conn.Connected() {
		return true
	}
	bus, e := dbus.SessionBus()
	if e != nil {
		return false
	}
	var addr string
	if bus.Object("org.a11y.Bus", "/org/a11y/bus").CallWithContext(ctx, "org.a11y.Bus.GetAddress", 0).Store(&addr) != nil {
		return false
	}
	a.conn, e = dbus.Connect(addr)
	return e == nil
}
func (a *accessibility) focused(ctx context.Context) widget {
	state := func(w widget) uint32 {
		var bits []uint32
		if a.conn.Object(w.Bus, w.Path).CallWithContext(ctx, atspi+"Accessible.GetState", 0).Store(&bits) == nil && len(bits) > 0 {
			return bits[0]
		}
		return 0
	}
	if a.last.Bus != "" && state(a.last)&focusMask == focusMask {
		return a.last
	}
	type entry struct {
		widget
		depth int
	}
	queue := []entry{{widget{atspi + "Registry", "/org/a11y/atspi/accessible/root"}, 0}}
	for n := 0; len(queue) > 0 && n < 700 && ctx.Err() == nil; n++ {
		node := queue[0]
		queue = queue[1:]
		if node.depth >= 2 {
			bits := state(node.widget)
			if bits&focusMask == focusMask {
				return node.widget
			}
			if node.depth == 2 && bits&2 == 0 {
				continue
			}
		}
		var children []widget
		a.conn.Object(node.Bus, node.Path).CallWithContext(ctx, atspi+"Accessible.GetChildren", 0).Store(&children)
		for _, w := range children {
			if w.Bus == "" {
				w.Bus = node.Bus
			}
			if w.Path.IsValid() {
				queue = append(queue, entry{w, node.depth + 1})
			}
		}
	}
	return widget{}
}

// Use AT-SPI's text operations on the focused widget on both X11 and Wayland.
// Check the preceding segment before replacing a suffix; never synthesize
// shortcuts or use the clipboard during automatic synchronization.
func (a *accessibility) write(c change) (uintptr, string) {
	a.Lock()
	defer a.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 1100*time.Millisecond)
	defer cancel()
	if !a.connect(ctx) {
		return 0, "WAIT"
	}
	w := a.focused(ctx)
	if w.Bus == "" {
		return 0, "WAIT"
	}
	if w != a.last {
		a.last = w
		a.generation++
	}
	if c.target != 0 && c.target != a.generation {
		return 0, "MOVED"
	}
	obj := a.conn.Object(w.Bus, w.Path)
	call := func(name string, args ...any) *dbus.Call { return obj.CallWithContext(ctx, atspi+name, 0, args...) }
	var role uint32
	if call("Accessible.GetRole").Store(&role) != nil || role == 40 {
		return 0, "WAIT"
	}
	var val dbus.Variant
	if obj.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, atspi+"Text", "CaretOffset").Store(&val) != nil {
		return 0, "WAIT"
	}
	pos, ok := val.Value().(int32)
	if !ok || pos < 0 {
		return 0, "WAIT"
	}
	var selections int32
	if call("Text.GetNSelections").Store(&selections) == nil && selections > 0 {
		return 0, "MOVED"
	}
	count := func(s string) int32 { return int32(utf8.RuneCountInString(s)) }
	if c.target != 0 {
		var before string
		start := pos - count(c.before)
		if start < 0 || pos != a.caret || call("Text.GetText", start, pos).Store(&before) != nil || before != c.before {
			return 0, "MOVED"
		}
	}
	at := pos - count(c.before) + count(c.full) - count(c.insert)
	if c.remove > 0 {
		if call("EditableText.DeleteText", at, pos).Store(&ok) != nil || !ok {
			return 0, "RESET"
		}
	}
	if c.insert != "" {
		if call("EditableText.InsertText", at, c.insert, int32(len(c.insert))).Store(&ok) != nil || !ok {
			if c.remove > 0 {
				return 0, "RESET"
			}
			return 0, "WAIT"
		}
	}
	a.caret = at + count(c.insert)
	call("Text.SetCaretOffset", a.caret)
	return a.generation, "OK"
}

type clipRequest struct {
	text   string
	answer chan bool
}

func runWindow(d *display) {
	lib, err := purego.Dlopen("libgtk-3.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "需要 GTK 3 桌面运行库", err)
		return
	}
	bind := func(fn any, name string) { purego.RegisterLibFunc(fn, lib, name) }
	var init func(uintptr, uintptr) int32
	var windowNew func(int32) uintptr
	var title func(uintptr, string)
	var resize func(uintptr, int32)
	var imageNew, eventBox func() uintptr
	var containerAdd, imageSet, windowIcon func(uintptr, uintptr)
	var pixbufNew func(int32, int32, int32, int32, int32) uintptr
	var pixelData func(uintptr) *byte
	var unref, show, clipStore func(uintptr)
	var signal func(uintptr, string, uintptr, uintptr, uintptr, int32) uint64
	var coords func(uintptr, *float64, *float64) int32
	var main, quit func()
	var timeout func(uint32, uintptr, uintptr) uint32
	var atom func(string, int32) uintptr
	var clipGet func(uintptr) uintptr
	var clipSet func(uintptr, string, int32)
	var clipRead func(uintptr) *byte
	var free func(*byte)
	bind(&init, "gtk_init_check")
	bind(&windowNew, "gtk_window_new")
	bind(&title, "gtk_window_set_title")
	bind(&resize, "gtk_window_set_resizable")
	bind(&imageNew, "gtk_image_new")
	bind(&eventBox, "gtk_event_box_new")
	bind(&containerAdd, "gtk_container_add")
	bind(&imageSet, "gtk_image_set_from_pixbuf")
	bind(&pixbufNew, "gdk_pixbuf_new")
	bind(&pixelData, "gdk_pixbuf_get_pixels")
	bind(&unref, "g_object_unref")
	bind(&show, "gtk_widget_show_all")
	bind(&signal, "g_signal_connect_data")
	bind(&coords, "gdk_event_get_coords")
	bind(&main, "gtk_main")
	bind(&quit, "gtk_main_quit")
	bind(&timeout, "g_timeout_add")
	bind(&atom, "gdk_atom_intern")
	bind(&clipGet, "gtk_clipboard_get")
	bind(&clipSet, "gtk_clipboard_set_text")
	bind(&clipStore, "gtk_clipboard_store")
	bind(&clipRead, "gtk_clipboard_wait_for_text")
	bind(&free, "g_free")
	bind(&windowIcon, "gtk_window_set_icon")
	if init(0, 0) == 0 {
		fmt.Fprintln(os.Stderr, "需要图形桌面")
		return
	}
	win := windowNew(0)
	title(win, "声桥 · 手机输入助手")
	resize(win, 0)
	box, pic := eventBox(), imageNew()
	containerAdd(box, pic)
	containerAdd(win, box)
	access := new(accessibility)
	d.writeText = access.write
	copies := make(chan clipRequest)
	clipboard := clipGet(atom("CLIPBOARD", 0))
	d.copyText = func(s string) bool {
		r := clipRequest{s, make(chan bool, 1)}
		select {
		case copies <- r:
		case <-time.After(time.Second):
			return false
		}
		select {
		case ok := <-r.answer:
			return ok
		case <-time.After(2 * time.Second):
			return false
		}
	}
	refresh := func() {
		img := d.render(1)
		p := pixbufNew(0, 1, 8, width, height)
		copy(unsafe.Slice(pixelData(p), len(img.Pix)), img.Pix)
		imageSet(pic, p)
		unref(p)
	}
	refresh()
	icon := pixbufNew(0, 1, 8, 42, 42)
	data := unsafe.Slice(pixelData(icon), 42*42*4)
	for y := 0; y < 42; y++ {
		i := d.img.PixOffset(28, y+22)
		copy(data[y*42*4:], d.img.Pix[i:i+42*4])
	}
	windowIcon(win, icon)
	unref(icon)
	signal(win, "destroy", purego.NewCallback(func(_, _ uintptr) { quit() }), 0, 0, 0)
	signal(box, "button-release-event", purego.NewCallback(func(_ uintptr, ev uintptr, _ uintptr) int32 {
		var x, y float64
		if coords(ev, &x, &y) != 0 {
			d.click(int(x), int(y))
			refresh()
		}
		return 1
	}), 0, 0, 0)
	timeout(140, purego.NewCallback(func(_ uintptr) int32 {
		select {
		case c := <-copies:
			clipSet(clipboard, c.text, -1)
			p := clipRead(clipboard)
			ok := false
			if p != nil {
				n := 0
				for n <= len(c.text) && *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
					n++
				}
				ok = string(unsafe.Slice(p, n)) == c.text
				free(p)
			}
			c.answer <- ok
			if ok {
				clipStore(clipboard)
			}
		default:
		}
		if d.tick() {
			refresh()
		}
		return 1
	}), 0)
	show(win)
	main()
}
