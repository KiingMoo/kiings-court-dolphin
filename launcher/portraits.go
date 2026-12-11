package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"sync/atomic"
)

// facesOn is 1 while the game copy should carry the local portrait file (offline play only). Online play always
// uses the stock portraits, so everyone in a match runs the same game data.
var facesOn int32

// applyPortraits swaps the game's portrait archive (fe/xaports.bin) for a local file when the player has put one in
// place, and swaps the stock one back for online play. The portrait file is never part of the downloaded launcher:
// it is read from ~/Downloads/KC_xaports_faces.bin and kept in the app folder. The team logo archive
// (fe/xateams.bin) follows the same rule with ~/Downloads/KC_xateams_logos.bin.
func applyPortraits(f *os.File, fst map[string]isoFile) {
	// Portraits ship inside the launcher so every player, online or offline, has the same art.
	if atomic.LoadInt32(&facesOn) == 1 {
		applyBundled(f, fst, "fe/xaports.bin", "assets/xaports_faces.bin", "\xc0\xfb\x06\xb5")
	} else {
		restoreStock(f, fst, "fe/xaports.bin", "xaports_stock.bin")
	}
	applyBundled(f, fst, "fe/xateams.bin", "assets/xateams_logos.bin", "\xc0\xfb\x01\x60")
}

// restoreStock puts back the portraits the game shipped with, saved the first time the real faces were written.
func restoreStock(f *os.File, fst map[string]isoFile, game, name string) {
	e, ok := fst[game]
	if !ok || e.size <= 0 {
		return
	}
	// The game's own portraits ship inside the launcher, so switching the faces off never depends on a saved backup.
	if game == "fe/xaports.bin" {
		if b, err := assetFS.ReadFile("assets/xaports_stock.bin"); err == nil && int64(len(b)) == e.size {
			f.WriteAt(b, e.off)
			return
		}
	}
	sb, err := os.ReadFile(filepath.Join(appRoot(), "local", name))
	if err != nil || int64(len(sb)) != e.size {
		return
	}
	f.WriteAt(sb, e.off)
}

// applyBundled writes an archive that ships inside the launcher into the game copy. It is art only.
func applyBundled(f *os.File, fst map[string]isoFile, game, asset, magic string) {
	e, ok := fst[game]
	if !ok || e.size <= 0 {
		return
	}
	b, err := assetFS.ReadFile(asset)
	if err != nil || int64(len(b)) != e.size || string(b[:4]) != magic {
		return
	}
	cur := make([]byte, e.size)
	if _, err := io.ReadFull(io.NewSectionReader(f, e.off, e.size), cur); err != nil {
		return
	}
	if !bytes.Equal(cur, b) {
		if game == "fe/xaports.bin" {
			sp := filepath.Join(appRoot(), "local", "xaports_stock.bin")
			if _, err := os.Stat(sp); err != nil {
				os.MkdirAll(filepath.Dir(sp), 0o755)
				os.WriteFile(sp, cur, 0o644) // the game's own portraits, kept so the faces can be switched off
			}
		}
		f.WriteAt(b, e.off)
	}
}

func applyLocalArchive(f *os.File, fst map[string]isoFile, game, magic, srcName, localName, stockName string) {
	e, ok := fst[game]
	if !ok || e.size <= 0 || e.size > 64<<20 {
		return
	}
	dir := filepath.Join(appRoot(), "local")
	faces := filepath.Join(dir, localName)
	stock := filepath.Join(dir, stockName)
	if h, err := os.UserHomeDir(); err == nil {
		src := filepath.Join(h, "Downloads", srcName)
		if b, err := os.ReadFile(src); err == nil && int64(len(b)) == e.size && string(b[:4]) == magic {
			if old, err := os.ReadFile(faces); err != nil || !bytes.Equal(old, b) {
				os.MkdirAll(dir, 0o755)
				os.WriteFile(faces, b, 0o644)
			}
		}
	}
	fb, ferr := os.ReadFile(faces)
	if ferr != nil || int64(len(fb)) != e.size {
		return // no local file: leave the game exactly as it is
	}
	cur := make([]byte, e.size)
	if _, err := io.ReadFull(io.NewSectionReader(f, e.off, e.size), cur); err != nil {
		return
	}
	if _, err := os.Stat(stock); err != nil && !bytes.Equal(cur, fb) {
		os.MkdirAll(dir, 0o755)
		os.WriteFile(stock, cur, 0o644) // remember the stock data before the first swap
	}
	want := fb
	if atomic.LoadInt32(&facesOn) == 0 {
		sb, err := os.ReadFile(stock)
		if err != nil || int64(len(sb)) != e.size {
			return
		}
		want = sb
	}
	if !bytes.Equal(cur, want) {
		f.WriteAt(want, e.off)
	}
}
