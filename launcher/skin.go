package main

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"os"
)

// applySkin matches the heads and skin textures of the players in xf/xf000002 to Kiing's skin-tone list.
// The patch is only colour endpoints of the game's own textures (assets/skintone.bin: offset, new, old), so it is
// the same bytes for everyone and safe to run again.
func applySkin(f *os.File, fst map[string]isoFile) error {
	fl, ok := fst["xf/xf000002"]
	if !ok {
		return nil
	}
	z, err := assetFS.ReadFile("assets/skintone.bin")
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
	buf := make([]byte, fl.size)
	if _, err := f.ReadAt(buf, fl.off); err != nil {
		return err
	}
	changed := false
	for i := 0; i+12 <= len(recs); i += 12 {
		a := int(binary.BigEndian.Uint32(recs[i:]))
		if a+4 > len(buf) {
			return nil // not the expected game file, leave it alone
		}
		if bytes.Equal(buf[a:a+4], recs[i+4:i+8]) {
			continue
		}
		if !bytes.Equal(buf[a:a+4], recs[i+8:i+12]) {
			return nil // different data than expected, write nothing
		}
		copy(buf[a:], recs[i+4:i+8])
		changed = true
	}
	if !changed {
		return nil
	}
	_, err = f.WriteAt(buf, fl.off)
	return err
}
