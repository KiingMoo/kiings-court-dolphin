package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestPackDiscFiles(t *testing.T) {
	d := t.TempDir()
	orig := bytes.Repeat([]byte{1}, 64)
	iso := filepath.Join(d, "g.iso")
	os.WriteFile(iso, append(append([]byte{}, orig...), orig...), 0o644)
	fst := map[string]isoFile{"music/raw/main.mus": {off: 0, size: 64}, "xf/xf000002": {off: 64, size: 64}}
	pack := filepath.Join(d, "pack")
	os.MkdirAll(filepath.Join(pack, "disc", "music", "raw"), 0o755)
	os.MkdirAll(filepath.Join(pack, "disc", "xf"), 0o755)
	os.WriteFile(filepath.Join(pack, "disc", "music", "raw", "main.mus"), bytes.Repeat([]byte{9}, 64), 0o644)
	os.WriteFile(filepath.Join(pack, "disc", "xf", "xf000002"), bytes.Repeat([]byte{9}, 64), 0o644)
	f, err := os.OpenFile(iso, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	stock := filepath.Join(d, "stock")
	m := packDiscFiles(pack, fst)
	if len(m) != 1 {
		t.Fatalf("only the music file may be taken, got %v", m)
	}
	stockDiscFiles(f, fst, stock, m)
	writeDiscFiles(f, fst, stock, m)
	got, _ := os.ReadFile(iso)
	if got[0] != 9 || got[64] != 1 {
		t.Fatal("music not written, or game file touched")
	}
	restoreDiscFiles(f, fst, stock)
	got, _ = os.ReadFile(iso)
	if !bytes.Equal(got[:64], orig) {
		t.Fatal("original not restored")
	}
}
