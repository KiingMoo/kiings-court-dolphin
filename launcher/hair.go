package main

import (
	"bytes"
	"compress/zlib"
	"crypto/sha1"
	"encoding/binary"
	"io"
	"os"
)

// applyHair puts the ombre hair (Create a Baller / Be a Legend) into the game copy. assets/hair.bin lists
// (offset in xf/xf000001, length, sha1 of the original art, new art). A spot is only written when it still
// holds the original art, so running it again changes nothing.
func applyHair(f *os.File, fst map[string]isoFile) error {
	return applyPatchFile(f, fst, "xf/xf000001", "assets/hair.bin")
}

// applyPatchFile writes replacement art into one archive; a spot is only written when it still holds the original.
func applyPatchFile(f *os.File, fst map[string]isoFile, archive, asset string) error {
	fl, ok := fst[archive]
	if !ok {
		return nil
	}
	z, err := assetFS.ReadFile(asset)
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
	for i := 0; i+28 <= len(recs); {
		off := int64(binary.BigEndian.Uint32(recs[i:]))
		n := int(binary.BigEndian.Uint32(recs[i+4:]))
		sum, data := recs[i+8:i+28], recs[i+28:i+28+n]
		i += 28 + n
		if off+int64(n) > fl.size {
			continue
		}
		cur := make([]byte, n)
		if _, err := f.ReadAt(cur, fl.off+off); err != nil {
			return err
		}
		if old := sha1.Sum(cur); !bytes.Equal(old[:], sum) {
			continue
		}
		if _, err := f.WriteAt(data, fl.off+off); err != nil {
			return err
		}
	}
	return nil
}
