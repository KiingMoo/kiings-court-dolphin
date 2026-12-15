package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMovesIni(t *testing.T) {
	b, _ := assetFS.ReadFile("assets/GNZE69.ini")
	base := strings.TrimRight(string(b), "\r\n") + "\n"
	if got := applyMovesToIni(base, offlinePicks{}); got != base {
		t.Fatal("default picks must leave the game ini exactly as shipped")
	}
	p := offlinePicks{Dunks: []int{49, bonafideDunk, 36, 38, 33, mammaJamma, jordanDunk, dunkalicious, doctorDunk, niqueDunk, jamCity}}
	got := applyMovesToIni(base, p)
	if !strings.Contains(got, "042A5A7C 00310027") || got == base {
		t.Fatal("a dunk pick should change the first word")
	}
	bad := offlinePicks{Dunks: []int{89, bonafideDunk, 36, 38, 33, mammaJamma, jordanDunk, dunkalicious, doctorDunk, niqueDunk, jamCity}} // a trick id in a dunk slot
	if applyMovesToIni(base, bad) != base {
		t.Fatal("a wrong-kind pick should fall back to the default")
	}
}

func TestPS2CpuIni(t *testing.T) {
	got := string(gameIni(false))
	i := strings.Index(got, "0403C2CC 418200A0")
	if i < 0 || i > strings.Index(got, "[Gecko_Enabled]") || strings.Count(got, "$Kiing's Court GC - PS2 CPU") != 2 {
		t.Fatal("PS2 CPU code missing or not enabled")
	}
}

func TestSkinAsset(t *testing.T) {
	z, err := assetFS.ReadFile("assets/skintone.bin")
	if err != nil || len(z) < 1000 {
		t.Fatal("skin tone patch missing")
	}
}

func TestSkinApplyReal(t *testing.T) {
	src := "/mnt/user-data/uploads/Downloads/KC_GameFiles/xf__xf000002"
	b, err := os.ReadFile(src)
	if err != nil {
		t.Skip("no sample file")
	}
	p := filepath.Join(t.TempDir(), "g")
	os.WriteFile(p, append([]byte("pad!"), b...), 0o644)
	f, _ := os.OpenFile(p, os.O_RDWR, 0)
	defer f.Close()
	fst := map[string]isoFile{"xf/xf000002": {off: 4, size: int64(len(b))}}
	if err := applySkin(f, fst); err != nil {
		t.Fatal(err)
	}
	a, _ := os.ReadFile(p)
	if bytes.Equal(a[4:], b) || len(a) != len(b)+4 {
		t.Fatal("patch did not change the file, or changed its size")
	}
	before := append([]byte{}, a...)
	applySkin(f, fst)
	a2, _ := os.ReadFile(p)
	if !bytes.Equal(a2, before) {
		t.Fatal("second run must change nothing")
	}
}
