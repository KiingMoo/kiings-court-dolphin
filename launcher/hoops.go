package main

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"strings"
)

// assets/hoops.bin holds new backboard, rim and pole art for each court, recolored to the court's own colors:
// u16 count, then per texture: court key (8), gsh file (16), tag (4), format (1), width (2), height (2), length (4), data.
// The art is written over the court's own pictures in place, at the same size and format, so it is the same bytes for everyone.
func applyHoops(f *os.File, fst map[string]isoFile) error {
	z, err := assetFS.ReadFile("assets/hoops.bin")
	if err != nil {
		return err
	}
	r, err := zlib.NewReader(bytes.NewReader(z))
	if err != nil {
		return err
	}
	all, err := io.ReadAll(r)
	if err != nil || len(all) < 2 {
		return errors.New("hoop art unreadable")
	}
	n := int(binary.BigEndian.Uint16(all))
	p := 2
	trim := func(b []byte) string { return strings.TrimRight(string(b), "\x00") }
	for i := 0; i < n; i++ {
		if p+8+16+4+9 > len(all) {
			return errors.New("hoop art cut short")
		}
		key, gsh, tag := trim(all[p:p+8]), trim(all[p+8:p+24]), trim(all[p+24:p+28])
		format := all[p+28]
		w, h := int(binary.BigEndian.Uint16(all[p+29:])), int(binary.BigEndian.Uint16(all[p+31:]))
		ln := int(binary.BigEndian.Uint32(all[p+33:]))
		p += 37
		if p+ln > len(all) {
			return errors.New("hoop art cut short")
		}
		data := all[p : p+ln]
		p += ln
		for _, c := range courtDefs {
			if c.Key != key {
				continue
			}
			c.Gsh, c.Tag = gsh, tag
			loc, err := locateTex(f, fst, c, format)
			if err != nil {
				return err
			}
			if loc.w != w || loc.h != h {
				return errors.New("unexpected hoop art size in " + c.Viv)
			}
			if _, err := f.WriteAt(data, loc.off); err != nil {
				return err
			}
		}
	}
	return nil
}
