package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
)

// Sound effects remix. The two bank files below are the game's own HUD and Court sound banks with a few sounds
// swapped for the PS2 remix versions, re-encoded in the GameCube sound format. Same file size, same slots, so
// nothing else in the game moves. The stock banks are saved the first time and put back when the switch is off.
var sfxFiles = []struct{ game, asset, stock string }{
	{"sfx/sfx_hud_.abk", "assets/sfx_hud.bin", "sfx_hud_stock.bin"},
	{"sfx/sfx_cour.abk", "assets/sfx_cour.bin", "sfx_cour_stock.bin"},
}

func applySfx(f *os.File, fst map[string]isoFile, on bool) {
	for _, s := range sfxFiles {
		e, ok := fst[s.game]
		if !ok || e.size <= 0 {
			continue
		}
		sp := filepath.Join(appRoot(), "local", s.stock)
		cur := make([]byte, e.size)
		if _, err := f.ReadAt(cur, e.off); err != nil {
			continue
		}
		if on {
			b, err := assetFS.ReadFile(s.asset)
			if err != nil || int64(len(b)) != e.size || bytes.Equal(cur, b) {
				continue
			}
			if _, err := os.Stat(sp); err != nil { // save the game's own bank once, before the first change
				os.MkdirAll(filepath.Dir(sp), 0o755)
				os.WriteFile(sp, cur, 0o644)
			}
			f.WriteAt(b, e.off)
		} else if sb, err := os.ReadFile(sp); err == nil && int64(len(sb)) == e.size && !bytes.Equal(cur, sb) {
			f.WriteAt(sb, e.off)
		}
	}
}

func sfxHandler(w http.ResponseWriter, r *http.Request) {
	p := loadPicks()
	if v := r.URL.Query().Get("on"); r.Method == "POST" && (v == "1" || v == "0") {
		p.SfxOff = v == "0"
		savePicks(p)
		if g := gameCopy(); g != "" {
			applyPicks(g)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{"on": !p.SfxOff})
}
