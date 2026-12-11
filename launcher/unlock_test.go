package main

import (
	"strings"
	"testing"
)

func TestGameIni(t *testing.T) {
	on, off := string(gameIni(true)), string(gameIni(false))
	if !strings.Contains(on, "02377AA0 000DFFFF") || !strings.Contains(on, "[ActionReplay_Enabled]") {
		t.Fatal("unlock code missing")
	}
	if strings.Contains(off, "ActionReplay") || strings.Contains(off, "02377AA0") {
		t.Fatal("grind mode must not carry the unlock code")
	}
	for _, s := range []string{on, off} {
		if !strings.Contains(s, "[Gecko_Enabled]") || !strings.Contains(s, "4th turbo") {
			t.Fatal("turbo patch lost")
		}
	}
}
