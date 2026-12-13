package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestBannerOnlyTouchesTheExpectedFile(t *testing.T) {
	const size = 524416
	p := filepath.Join(t.TempDir(), "x.bin")
	os.WriteFile(p, make([]byte, size), 0o644)
	f, _ := os.OpenFile(p, os.O_RDWR, 0)
	defer f.Close()
	fst := map[string]isoFile{"xldscrn.bin": {off: 0, size: size}}
	applyBanner(f, fst)
	if got, _ := os.ReadFile(p); !bytes.Equal(got, make([]byte, size)) {
		t.Fatal("wrote over an unknown file")
	}
	// The stock header is accepted, and the screen is written once.
	g, err := os.ReadFile("/mnt/user-data/uploads/GameCube Games/NBA Street Vol. 2 (USA)/root-20260907T181913Z-1-001/root/xldscrn.bin")
	if err != nil {
		t.Skip("game file not available")
	}
	f.WriteAt(g, 0)
	applyBanner(f, fst)
	if got, _ := os.ReadFile(p); bytes.Equal(got, g) || len(got) != size {
		t.Fatal("banner was not written")
	}
}

func TestHudArtMatchesTheGameFile(t *testing.T) {
	g, err := os.ReadFile("/mnt/user-data/uploads/GameCube Games/NBA Street Vol. 2 (USA)/root-20260907T181913Z-1-001/root/fe/HUD.gsh")
	if err != nil {
		t.Skip("game file not available")
	}
	p := filepath.Join(t.TempDir(), "h.gsh")
	os.WriteFile(p, g, 0o644)
	f, _ := os.OpenFile(p, os.O_RDWR, 0)
	defer f.Close()
	applyBanner(f, map[string]isoFile{"fe/hud.gsh": {off: 0, size: int64(len(g))}})
	if got, _ := os.ReadFile(p); bytes.Equal(got, g) || len(got) != len(g) {
		t.Fatal("HUD art was not written")
	}
}
