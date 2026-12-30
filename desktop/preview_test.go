package main

import (
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"image/png"
	"os"
	"testing"
)

// Generate public screenshots without starting a listener or exposing a real
// pairing token, certificate fingerprint, network address or user history.
func TestPreview(t *testing.T) {
	if os.Getenv("VOICEBRIDGE_PREVIEW") != "1" {
		t.Skip("set VOICEBRIDGE_PREVIEW=1 to save screenshots")
	}
	d := &display{bridge: dummy(), faces: map[int]font.Face{}, networks: []network{{"192.0.2.7", 0}}}
	d.fonts[0], _ = opentype.Parse(regular)
	d.fonts[1], _ = opentype.Parse(bold)
	for i, name := range []string{"pair", "connected", "copied"} {
		d.state = state{addr: "192.0.2.7:53001", qr: "Voice Bridge | UI preview only | Open the desktop program to get a real pairing QR code."}
		if i > 0 {
			d.qr = ""
			d.peer = "192.0.2.9"
			d.count = 10
		}
		if i == 2 {
			d.message = "CLIP"
		}
		out, err := os.Create("../docs/" + name + ".png")
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(out, d.render(2))
		if err != nil {
			t.Fatal(err)
		}
		out.Close()
	}
}
