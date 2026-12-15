package main

import (
	"bytes"
	"encoding/binary"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// Music choice. The game's menu songs are EA streams (SCHl header, SCCl count, SCDl blocks, SCEl end). A replacement
// song must take exactly the same bytes in the game file as the original, so disc layout and read timing never change
// (same rule that keeps online players in sync): shorter songs are padded after their end marker, longer ones are cut
// at a block boundary. Song packs live in appRoot()/musicpacks/<choice>/<song>.asf and are never part of gameplay data.

// fitStream returns data fitted to exactly size bytes, or nil if data is not a stream this code understands.
func fitStream(data []byte, size int) []byte {
	if len(data) < 60 || string(data[:4]) != "SCHl" {
		return nil
	}
	hl := int(binary.LittleEndian.Uint32(data[4:8]))
	if hl+12 > len(data) || string(data[hl:hl+4]) != "SCCl" {
		return nil
	}
	hdr := append([]byte{}, data[:hl+12]...)
	p := hl + 12
	type blk struct{ off, sz, ns int }
	var bl []blk
	for p+8 <= len(data) {
		tag := string(data[p : p+4])
		sz := int(binary.LittleEndian.Uint32(data[p+4 : p+8]))
		if sz < 8 || p+sz > len(data) {
			return nil
		}
		if tag == "SCDl" {
			bl = append(bl, blk{p, sz, int(binary.BigEndian.Uint32(data[p+8 : p+12]))})
		}
		p += sz
	}
	end := []byte{'S', 'C', 'E', 'l', 8, 0, 0, 0}
	total := len(hdr) + len(end)
	keep, ns := 0, 0
	for _, b := range bl {
		if total+b.sz > size {
			break
		}
		total += b.sz
		keep++
		ns += b.ns
	}
	if keep == 0 {
		return nil
	}
	if keep < len(bl) { // fix the sample total and block count in the header
		if i := bytes.Index(hdr[:hl], []byte{0x85, 0x03}); i >= 0 {
			hdr[i+2], hdr[i+3], hdr[i+4] = byte(ns>>16), byte(ns>>8), byte(ns)
		}
		binary.BigEndian.PutUint32(hdr[hl+8:], uint32(keep))
	}
	out := make([]byte, 0, size)
	out = append(out, hdr...)
	for _, b := range bl[:keep] {
		out = append(out, data[b.off:b.off+b.sz]...)
	}
	out = append(out, end...)
	for len(out) < size {
		out = append(out, 0)
	}
	return out
}

// termsVersion changes whenever the agreement text changes, so everyone sees the new text once.
const termsVersion = "2"

// A pack other than the copyright-free one holds songs owned by other people, so it needs its own agreement first.
func packNeedsConsent(name string) bool {
	return name != "" && name != "original" && name != "copyright-free"
}

func mixConsent() bool {
	b, err := os.ReadFile(filepath.Join(dataDir(), "music_mix_ok"))
	return err == nil && string(b) == "1"
}

// musicChoice is "" or "original" for the game's own songs, otherwise the name of a song pack folder.
func applyMusic(f *os.File, fst map[string]isoFile, choice string) {
	if strings.ContainsAny(choice, "/\\.") || (packNeedsConsent(choice) && !mixConsent()) {
		return
	}
	stockDir := filepath.Join(appRoot(), "local", "music_stock")
	restoreDiscFiles(f, fst, stockDir) // court music and titles from a pack: back to the game's own first
	renameSongs(f, fst, false)
	disc := map[string]string{}
	if choice != "" && choice != "original" {
		disc = packDiscFiles(packDir(choice), fst)
		stockDiscFiles(f, fst, stockDir, disc)
		defer writeDiscFiles(f, fst, stockDir, disc) // last, so a pack's own title file wins
	}
	renameSongs(f, fst, choice == "2026-mix")
	if choice == "" || choice == "original" { // put the game's own songs back
		ents, _ := os.ReadDir(stockDir)
		for _, e := range ents {
			fl, ok := fst["music/fe_music/"+e.Name()]
			b, err := os.ReadFile(filepath.Join(stockDir, e.Name()))
			if ok && err == nil && int64(len(b)) == fl.size {
				f.WriteAt(b, fl.off)
			}
		}
		return
	}
	dir := packDir(choice)
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range ents {
		name := strings.ToLower(e.Name())
		if !strings.HasSuffix(name, ".asf") {
			continue
		}
		fl, ok := fst["music/fe_music/"+name]
		if !ok {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		sp := filepath.Join(stockDir, name)
		if _, err := os.Stat(sp); err != nil { // keep the game's own song the first time it is replaced
			cur := make([]byte, fl.size)
			if _, err := f.ReadAt(cur, fl.off); err == nil {
				os.MkdirAll(stockDir, 0o755)
				os.WriteFile(sp, cur, 0o644)
			}
		}
		if out := fitStream(b, int(fl.size)); out != nil {
			f.WriteAt(out, fl.off)
		}
	}
}

// A pack may also carry whole game files under disc/<path in the game>: court (Interactive and Gamebreaker) music,
// its titles. Each must be exactly the size of the file it replaces, and the game's own copy is kept to put back.
func packDiscFiles(dir string, fst map[string]isoFile) map[string]string {
	out := map[string]string{}
	root := filepath.Join(dir, "disc")
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		rel = strings.ToLower(filepath.ToSlash(rel))
		if !strings.HasPrefix(rel, "music/") && rel != "cscripts/pathsong.cfg" && rel != "locale/xloc_fe.eus" {
			return nil // music and song titles only: a pack can never change gameplay files
		}
		st, err := d.Info()
		if fl, ok := fst[rel]; ok && err == nil && st.Size() == fl.size {
			out[rel] = p
		}
		return nil
	})
	return out
}

func stockDiscFiles(f *os.File, fst map[string]isoFile, stockDir string, disc map[string]string) {
	for rel := range disc {
		sp := filepath.Join(stockDir, "disc", filepath.FromSlash(rel))
		if st, err := os.Stat(sp); err == nil && st.Size() == fst[rel].size {
			continue
		}
		cur := make([]byte, fst[rel].size)
		if _, err := f.ReadAt(cur, fst[rel].off); err != nil {
			continue
		}
		os.MkdirAll(filepath.Dir(sp), 0o755)
		if err := os.WriteFile(sp+".tmp", cur, 0o644); err == nil {
			os.Rename(sp+".tmp", sp)
		}
	}
}

// writeDiscFiles only replaces a file whose original was saved first.
func writeDiscFiles(f *os.File, fst map[string]isoFile, stockDir string, disc map[string]string) {
	for rel, p := range disc {
		fl := fst[rel]
		if st, err := os.Stat(filepath.Join(stockDir, "disc", filepath.FromSlash(rel))); err != nil || st.Size() != fl.size {
			continue
		}
		if b, err := os.ReadFile(p); err == nil && int64(len(b)) == fl.size {
			f.WriteAt(b, fl.off)
		}
	}
}

func restoreDiscFiles(f *os.File, fst map[string]isoFile, stockDir string) {
	root := filepath.Join(stockDir, "disc")
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		fl, ok := fst[filepath.ToSlash(rel)]
		if b, err := os.ReadFile(p); ok && err == nil && int64(len(b)) == fl.size {
			f.WriteAt(b, fl.off)
		}
		return nil
	})
}

// musicHandler: GET lists the song packs found on this computer and the current choice; POST ?pick=<name|original> saves it and re-applies.
func musicHandler(w http.ResponseWriter, r *http.Request) {
	p := loadPicks()
	if r.Method == "POST" && r.URL.Query().Get("consent") == "1" {
		os.WriteFile(filepath.Join(dataDir(), "music_mix_ok"), []byte("1"), 0o644)
	} else if r.Method == "POST" {
		pick := r.URL.Query().Get("pick")
		if strings.ContainsAny(pick, "/\\.") {
			http.Error(w, "bad", 400)
			return
		}
		if packNeedsConsent(pick) && !mixConsent() {
			http.Error(w, "agreement needed", 403)
			return
		}
		p.Music = pick
		savePicks(p)
		if g := gameCopy(); g != "" {
			applyPicks(g)
		}
	}
	packs := []string{}
	for _, root := range packRoots() {
		if ents, err := os.ReadDir(root); err == nil {
			for _, e := range ents {
				if e.IsDir() {
					packs = append(packs, e.Name())
				}
			}
		}
	}
	jsonOut(w, map[string]any{"pick": p.Music, "packs": packs, "consent": mixConsent()})
}

// packRoots: where song packs are looked for (the app folder, and Downloads/KC_MusicPacks for packs handed over by hand).
func packRoots() []string {
	r := []string{filepath.Join(appRoot(), "musicpacks")}
	if h, err := os.UserHomeDir(); err == nil {
		r = append(r, filepath.Join(h, "Downloads", "KC_MusicPacks"))
	}
	return r
}

func packDir(name string) string {
	for _, r := range packRoots() {
		if st, err := os.Stat(filepath.Join(r, name)); err == nil && st.IsDir() {
			return filepath.Join(r, name)
		}
	}
	return filepath.Join(appRoot(), "musicpacks", name)
}
