package main

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// A stock game and a game already patched by an older build must both end up with the same, newest bytes.
func TestSkinUpdatesStockAndOlderCopies(t *testing.T) {
	read := func(name string) []byte {
		z, _ := assetFS.ReadFile(name)
		zr, err := zlib.NewReader(bytes.NewReader(z))
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(zr)
		return b
	}
	base, extra := read("assets/skintone.bin"), read("assets/skintone_extra.bin")
	const size = 64909696
	stock := make([]byte, size)
	older := make([]byte, size)
	put := func(b []byte, rec []byte, from int) { copy(b[binary.BigEndian.Uint32(rec):], rec[from:from+4]) }
	for i := 0; i < len(extra); i += 16 {
		put(stock, extra[i:], 12)
	}
	for i := 0; i < len(base); i += 12 {
		put(stock, base[i:], 8)
	}
	copy(older, stock)
	for i := 0; i < len(base); i += 12 {
		put(older, base[i:], 4)
	}
	var got [][]byte
	for _, start := range [][]byte{stock, older} {
		p := filepath.Join(t.TempDir(), "xf")
		os.WriteFile(p, start, 0o644)
		f, _ := os.OpenFile(p, os.O_RDWR, 0)
		fst := map[string]isoFile{"xf/xf000002": {0, size}}
		for n := 0; n < 2; n++ {
			if err := applySkin(f, fst); err != nil {
				t.Fatal(err)
			}
		}
		b, _ := os.ReadFile(p)
		f.Close()
		for i := 0; i < len(extra); i += 16 {
			a := binary.BigEndian.Uint32(extra[i:])
			if !bytes.Equal(b[a:a+4], extra[i+4:i+8]) {
				t.Fatalf("offset %x not updated", a)
			}
		}
		got = append(got, b)
	}
	if !bytes.Equal(got[0], got[1]) {
		t.Fatal("stock and older copies differ after patching")
	}
}
