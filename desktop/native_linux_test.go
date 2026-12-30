package main

import (
	"context"
	"github.com/ebitengine/purego"
	"os"
	"runtime"
	"testing"
	"time"
)

func TestLinuxEdit(t *testing.T) {
	if os.Getenv("TEST_NATIVE") != "1" {
		t.Skip("opt-in GTK test")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	lib, e := purego.Dlopen("libgtk-3.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if e != nil {
		t.Fatal(e)
	}
	var init func(uintptr, uintptr) int32
	var windowNew func(int32) uintptr
	var entryNew func() uintptr
	var getText func(uintptr) string
	var add func(uintptr, uintptr)
	var show, focus, present, destroy func(uintptr)
	var iteration func(int32) int32
	purego.RegisterLibFunc(&init, lib, "gtk_init_check")
	purego.RegisterLibFunc(&windowNew, lib, "gtk_window_new")
	purego.RegisterLibFunc(&entryNew, lib, "gtk_entry_new")
	purego.RegisterLibFunc(&getText, lib, "gtk_entry_get_text")
	purego.RegisterLibFunc(&add, lib, "gtk_container_add")
	purego.RegisterLibFunc(&show, lib, "gtk_widget_show_all")
	purego.RegisterLibFunc(&present, lib, "gtk_window_present")
	purego.RegisterLibFunc(&focus, lib, "gtk_widget_grab_focus")
	purego.RegisterLibFunc(&iteration, lib, "gtk_main_iteration_do")
	purego.RegisterLibFunc(&destroy, lib, "gtk_widget_destroy")
	if init(0, 0) == 0 {
		t.Fatal("no GTK")
	}
	top, entry := windowNew(0), entryNew()
	defer destroy(top)
	add(top, entry)
	show(top)
	present(top)
	focus(entry)
	pump := func() { iteration(0); time.Sleep(time.Millisecond) }
	for i := 0; i < 300; i++ {
		pump()
	}
	a := new(accessibility)
	result := make(chan string, 1)
	before := ""
	for _, s := range []string{"语音转发", "语音转发，测试", "语音转发，成功", "语音转发，成功🙂"} {
		c := diff(before, s)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if !a.connect(ctx) {
				result <- "no accessibility bus"
				return
			}
			f := a.focused(ctx)
			if f.Bus == "" {
				result <- "no focused widget"
				return
			}
			var pid uint32
			if a.conn.BusObject().Call("org.freedesktop.DBus.GetConnectionUnixProcessID", 0, f.Bus).Store(&pid) != nil || pid != uint32(os.Getpid()) {
				result <- "Refusing to type outside test widget"
				return
			}
			a.last = f
			a.generation = 1
			c.target = 1
			_, r := a.write(c)
			result <- r
		}()
		for len(result) == 0 {
			pump()
		}
		if r := <-result; r != "OK" {
			t.Fatal(r)
		}
		if got := getText(entry); got != s {
			t.Fatalf("got %q want %q", got, s)
		}
		before = s
	}
}
