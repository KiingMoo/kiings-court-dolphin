package main

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"testing"
)

func TestHoopArtSizes(t *testing.T) {
	z, err := assetFS.ReadFile("assets/hoops.bin")
	if err != nil {
		t.Fatal(err)
	}
	r, _ := zlib.NewReader(bytes.NewReader(z))
	all, _ := io.ReadAll(r)
	n, p := int(binary.BigEndian.Uint16(all)), 2
	for i := 0; i < n; i++ {
		format := all[p+28]
		w, h := int(binary.BigEndian.Uint16(all[p+29:])), int(binary.BigEndian.Uint16(all[p+31:]))
		ln := int(binary.BigEndian.Uint32(all[p+33:]))
		want := w * h / 2
		if format == 0x16 {
			want = w * h * 4
		}
		if ln != want {
			t.Fatalf("entry %d: %d bytes, want %d", i, ln, want)
		}
		p += 37 + ln
	}
	if p != len(all) || n != 20 {
		t.Fatalf("n=%d end=%d/%d", n, p, len(all))
	}
}
