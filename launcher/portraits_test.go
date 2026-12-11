package main

import (
	"bytes"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestApplyPortraits(t *testing.T) {
	b, err := assetFS.ReadFile("assets/xaports_faces.bin")
	if err != nil || string(b[:4]) != "\xc0\xfb\x06\xb5" {
		t.Fatal("bundled portraits missing")
	}
	size := len(b)
	home := t.TempDir()
	stock := bytes.Repeat([]byte{1}, size)
	copy(stock, "\xc0\xfb\x06\xb5")
	iso := filepath.Join(home, "g.iso")
	os.WriteFile(iso, append(bytes.Repeat([]byte{9}, 100), stock...), 0o644)
	f, _ := os.OpenFile(iso, os.O_RDWR, 0)
	defer f.Close()
	fst := map[string]isoFile{"fe/xaports.bin": {off: 100, size: int64(size)}}
	read := func() []byte { x := make([]byte, size); f.ReadAt(x, 100); return x }
	atomic.StoreInt32(&facesOn, 0)
	applyPortraits(f, fst)
	orig, _ := assetFS.ReadFile("assets/xaports_stock.bin")
	if !bytes.Equal(read(), orig) {
		t.Fatal("faces off should put the game's own portraits back")
	}
	atomic.StoreInt32(&facesOn, 1)
	applyPortraits(f, fst)
	if !bytes.Equal(read(), b) {
		t.Fatal("portraits should be written in every mode")
	}
}

func TestBundledLogos(t *testing.T) {
	b, err := assetFS.ReadFile("assets/xateams_logos.bin")
	if err != nil || len(b) != 2372928 || string(b[:4]) != "\xc0\xfb\x01\x60" {
		t.Fatal("bundled logos missing or wrong")
	}
}
