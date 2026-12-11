package main

import (
	"bytes"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestApplyPortraits(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	os.MkdirAll(filepath.Join(home, "Downloads"), 0o755)
	size := 4096
	stock := bytes.Repeat([]byte{1}, size)
	copy(stock, "\xc0\xfb\x06\xb5")
	faces := bytes.Repeat([]byte{2}, size)
	copy(faces, "\xc0\xfb\x06\xb5")
	iso := filepath.Join(home, "g.iso")
	disk := append(bytes.Repeat([]byte{9}, 100), stock...)
	os.WriteFile(iso, disk, 0o644)
	f, _ := os.OpenFile(iso, os.O_RDWR, 0)
	defer f.Close()
	fst := map[string]isoFile{"fe/xaports.bin": {off: 100, size: int64(size)}}
	read := func() []byte { b := make([]byte, size); f.ReadAt(b, 100); return b }
	atomic.StoreInt32(&facesOn, 1)
	applyPortraits(f, fst) // no local file: untouched
	if !bytes.Equal(read(), stock) {
		t.Fatal("changed without a local portrait file")
	}
	os.WriteFile(filepath.Join(home, "Downloads", "KC_xaports_faces.bin"), faces, 0o644)
	applyPortraits(f, fst)
	if !bytes.Equal(read(), faces) {
		t.Fatal("offline should carry the portraits")
	}
	atomic.StoreInt32(&facesOn, 0)
	applyPortraits(f, fst)
	if !bytes.Equal(read(), stock) {
		t.Fatal("online should restore the stock portraits")
	}
}
