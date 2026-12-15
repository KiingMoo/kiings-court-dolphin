package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestStreet1Teams(t *testing.T) {
	m, _ := filepath.Glob("/mnt/user-data/uploads/03 Mods & Replacements/April 2026 Mod/root/database/xdbteam.adf")
	if len(m) == 0 {
		t.Skip("no team file")
	}
	b, _ := os.ReadFile(m[0])
	out, ch := addStreet1Teams(b)
	if !ch || len(out) != len(b) {
		t.Fatalf("changed=%v len %d vs %d", ch, len(out), len(b))
	}
	base := int(binary.BigEndian.Uint32(out[8:]))
	for _, s := range s1teams {
		o := teamHead + teamRec*s.idx
		if cstr(out, base+int(binary.BigEndian.Uint16(out[o:]))) != s.name {
			t.Fatal("name")
		}
		if binary.BigEndian.Uint16(out[o+18:]) != 43 {
			t.Fatal("group")
		}
		for k, p := range s.players {
			if binary.BigEndian.Uint16(out[o+6+2*k:]) != p {
				t.Fatal("player")
			}
		}
	}
	// other teams untouched in names/players
	for tm := 0; tm < 49; tm++ {
		if tm == 44 || tm == 45 {
			continue
		}
		o := teamHead + teamRec*tm
		if cstr(out, base+int(binary.BigEndian.Uint16(out[o:]))) != cstr(b, base+int(binary.BigEndian.Uint16(b[o:]))) {
			t.Fatalf("team %d name changed", tm)
		}
		for k := 3; k < 11; k++ {
			if k >= 9 {
				continue
			}
			if binary.BigEndian.Uint16(out[o+2*k:]) != binary.BigEndian.Uint16(b[o+2*k:]) {
				t.Fatalf("team %d changed", tm)
			}
		}
	}
	if _, ch2 := addStreet1Teams(out); ch2 {
		t.Fatal("not idempotent")
	}
}
