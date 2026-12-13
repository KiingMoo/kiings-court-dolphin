package main

import (
	"bytes"
	"compress/zlib"
	"crypto/sha1"
	"encoding/binary"
	"io"
	"os"
)

// applyJerseyFix updates jerseys in a game copy made before the front numbers were turned the right way up.
// assets/jersfix.bin lists (offset, length, sha1 of the old art) in xf/xf000002; the new art is in courts.kcp.
// A spot is only written when it still holds the old art, so outfits and other changes are left alone.
func applyJerseyFix(f *os.File, fst map[string]isoFile) error {
	fl, ok := fst["xf/xf000002"]
	if !ok {
		return nil
	}
	z, err := assetFS.ReadFile("assets/jersfix.bin")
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
	kcp, err := assetFS.ReadFile("assets/courts.kcp")
	if err != nil {
		return err
	}
	ents, err := parseKCP(kcp)
	if err != nil {
		return err
	}
	art := map[uint64][]byte{}
	for _, e := range ents {
		if e.path == "xf/xf000002" {
			art[e.off] = e.data
		}
	}
	for i := 0; i+28 <= len(recs); i += 28 {
		off := uint64(binary.BigEndian.Uint32(recs[i:]))
		n := int(binary.BigEndian.Uint32(recs[i+4:]))
		data := art[off]
		if len(data) != n || int64(off)+int64(n) > fl.size {
			continue
		}
		cur := make([]byte, n)
		if _, err := f.ReadAt(cur, fl.off+int64(off)); err != nil {
			return err
		}
		if old := sha1.Sum(cur); !bytes.Equal(old[:], recs[i+8:i+28]) {
			continue
		}
		if _, err := f.WriteAt(data, fl.off+int64(off)); err != nil {
			return err
		}
	}
	return nil
}
