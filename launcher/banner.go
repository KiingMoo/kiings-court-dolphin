package main

import (
	"bytes"
	"compress/zlib"
	"io"
	"os"
)

// applyBanner puts the Kiing Moo Edition screen on the game's first loading screen and the PS2 version's HUD art
// (color-changing Gamebreaker bars) on the in-game HUD. Both are art only.
func applyBanner(f *os.File, fst map[string]isoFile) {
	applyArt(f, fst, "xldscrn.bin", "assets/loadscreen.bin")
	applyArt(f, fst, "fe/hud.gsh", "assets/hud.bin")
}

// applyArt writes a compressed bundled file over a game file of the same size and header.
func applyArt(f *os.File, fst map[string]isoFile, game, asset string) {
	e, ok := fst[game]
	if !ok {
		return
	}
	z, err := assetFS.ReadFile(asset)
	if err != nil {
		return
	}
	zr, err := zlib.NewReader(bytes.NewReader(z))
	if err != nil {
		return
	}
	b, err := io.ReadAll(zr)
	if err != nil || int64(len(b)) != e.size {
		return
	}
	cur := make([]byte, e.size)
	if _, err := f.ReadAt(cur, e.off); err != nil || !bytes.Equal(cur[:64], b[:64]) {
		return // not the expected game file, leave it alone
	}
	if !bytes.Equal(cur, b) {
		f.WriteAt(b, e.off)
	}
}
