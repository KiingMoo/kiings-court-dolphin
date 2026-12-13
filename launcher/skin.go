package main

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"os"
)

// applySkin matches the heads and skin textures of the players in xf/xf000002 to Kiing's skin-tone list.
// The patch is only colours and copies of the game's own textures, so it is the same bytes for everyone and safe
// to run again. assets/skintone.bin holds (offset, new, stock); assets/skintone_extra.bin holds later changes as
// (offset, newest, what the first list leaves there, stock), so a game copy made by an older build still updates.
func applySkin(f *os.File, fst map[string]isoFile) error {
	fl, ok := fst["xf/xf000002"]
	if !ok {
		return nil
	}
	want := map[int][]byte{}    // offset -> the four bytes that should be there
	known := map[int][][]byte{} // offset -> everything that may be there now
	load := func(name string, size int) error {
		z, err := assetFS.ReadFile(name)
		if err != nil {
			return err
		}
		zr, err := zlib.NewReader(bytes.NewReader(z))
		if err != nil {
			return err
		}
		recs, err := io.ReadAll(zr)
		if err != nil {
			return err
		}
		for i := 0; i+size <= len(recs); i += size {
			a := int(binary.BigEndian.Uint32(recs[i:]))
			want[a] = recs[i+4 : i+8]
			for p := i + 4; p < i+size; p += 4 {
				known[a] = append(known[a], recs[p:p+4])
			}
		}
		return nil
	}
	if err := load("assets/skintone.bin", 12); err != nil {
		return err
	}
	if err := load("assets/skintone_extra.bin", 16); err != nil {
		return err
	}
	buf := make([]byte, fl.size)
	if _, err := f.ReadAt(buf, fl.off); err != nil {
		return err
	}
	changed := false
	for a, w := range want {
		if a+4 > len(buf) {
			return nil // not the expected game file, leave it alone
		}
		if bytes.Equal(buf[a:a+4], w) {
			continue
		}
		ok := false
		for _, k := range known[a] {
			if bytes.Equal(buf[a:a+4], k) {
				ok = true
				break
			}
		}
		if !ok {
			return nil // different data than expected, write nothing
		}
		copy(buf[a:], w)
		changed = true
	}
	if !changed {
		return nil
	}
	_, err := f.WriteAt(buf, fl.off)
	return err
}
