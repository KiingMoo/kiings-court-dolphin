package main

import (
	"strings"
	"testing"
)

func TestAnyPadLayout(t *testing.T) {
	b, _ := assetFS.ReadFile("assets/GCPadNew_DualSense.ini")
	o := string(buildAnyPadLayout(b))
	for _, w := range []string{"[GCPad1]", "Device = SDL/0/DualSense Wireless Controller", "Buttons/A = `SDL/0/DualSense Wireless Controller:Button S`", "`XInput/0/Gamepad:Button A`", "`SDL/0/Xbox Series X Controller:Shoulder R`", "[GCPad2]"} {
		if !strings.Contains(o, w) {
			t.Fatalf("missing %q", w)
		}
	}
	if strings.Contains(o, "XInput/0/Gamepad:Button S") {
		t.Fatal("xinput name not translated")
	}
	if strings.Count(o, "\n") < 25 {
		t.Fatal("lines lost")
	}
}

func TestPadMappedAndProfile(t *testing.T) {
	if padMapped([]byte("[GCPad1]\nDevice = x\nButtons/A = \n")) {
		t.Fatal("empty A counted as mapped")
	}
	b, _ := assetFS.ReadFile("assets/GCPadNew_DualSense.ini")
	if !padMapped(buildAnyPadLayout(b)) {
		t.Fatal("layout not mapped")
	}
}
