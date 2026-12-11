package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestApplySfx(t *testing.T) {
	asset, err := assetFS.ReadFile("assets/sfx_hud.bin")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("LOCALAPPDATA", t.TempDir())
	stock := bytes.Repeat([]byte{7}, len(asset))
	p := filepath.Join(t.TempDir(), "g")
	buf := append(append([]byte{}, make([]byte, 100)...), stock...)
	os.WriteFile(p, buf, 0o644)
	f, _ := os.OpenFile(p, os.O_RDWR, 0)
	defer f.Close()
	fst := map[string]isoFile{"sfx/sfx_hud_.abk": {off: 100, size: int64(len(asset))}}
	applySfx(f, fst, true)
	got, _ := os.ReadFile(p)
	if !bytes.Equal(got[100:], asset) {
		t.Fatal("remix not written")
	}
	applySfx(f, fst, false)
	got, _ = os.ReadFile(p)
	if !bytes.Equal(got[100:], stock) {
		t.Fatal("stock not restored")
	}
}
