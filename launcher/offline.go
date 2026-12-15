package main

import (
	"bytes"
	"compress/zlib"
	"embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// Play Offline: the player's picks (ball now; shoes, clothing, courts and more are added the same way).
// Picks are saved on disk, survive launcher updates, and are written into the player's own Kiing's Court
// copy of the game in place, so applying takes a moment instead of rebuilding a 1.4 GB file.

type offlinePicks struct {
	Ball    string               `json:"ball"`
	Legends map[string]int       `json:"legends"`
	ShoeP   string               `json:"shoeP"`
	ShoeS   string               `json:"shoeS"`
	Courts  map[string]courtPick `json:"courts"`
	Quality string               `json:"quality"`
	FacesOn bool                 `json:"facesOn"`
	SfxOff  bool                 `json:"sfxOff"`
	Music   string               `json:"music"`
	Dunks   []int                `json:"dunks"`
	Tricks  []int                `json:"tricks"`
	// PopBall records that this save has already been moved to the Old School (ABA) ball.
	PopBall bool `json:"popBall3"`
	// WhiteBall records that this save has already been moved to the white ball.
	WhiteBall bool `json:"whiteBall2"`
	// MidnightMoss records that this save has already been moved to the Midnight Mosswood.
	MidnightMoss bool `json:"midnightMoss"`
	// JamCityDunk records that saved moves have already been given Jam City on RB+RT.
	JamCityDunk bool `json:"jamCityDunk"`
	// HoneyDipDunk records the same for Honey Dip on LB+LT+RB.
	HoneyDipDunk bool `json:"honeyDipDunk"`
	// BonafideDunk: the plain Honey Dip on LB+LT+RB was replaced by Bonafide's signature dunk.
	BonafideDunk bool `json:"bonafideDunk"`
	// SigDunks: LB+RB Jordan, LT+RB The Doctor, LT+RT Nique became the defaults for everyone.
	SigDunks bool `json:"sigDunks"`
	// SigTricks: LB+LT+RB Biggie Little and LB+RB+RT Head Banger became the default tricks.
	SigTricks bool `json:"sigTricks"`
	// HigherDunks: LB+LT and LB+RT hold higher-level dunks instead of the plain ones.
	HigherDunks bool `json:"higherDunks"`
	// Sky is "" or "variety" (a different time of day on each court), "morning" (starry), "mixed" or "original".
	Sky string `json:"sky"`
}

//go:embed assets/ballprev
var ballPrevFS embed.FS

var offMu sync.Mutex

// lockDefaults keeps real player faces and unlock everything switched on for every install, whatever
// an older save or a share code says. Set it to false to give players their switches back.
const lockDefaults = true

// defaultBall is the ball a fresh install starts with, and the one everyone plays online.
const defaultBall = "aba"

// midnightCourt is Mosswood's standard look: the "Midnight Blue" swatch of the court painter.
var midnightCourt = courtPick{F: "#0d1b3d", L: "#e8eefc"}

func picksFile() string { return filepath.Join(dataDir(), "offline.json") }

func loadPicks() offlinePicks {
	p := offlinePicks{Ball: defaultBall}
	if b, err := os.ReadFile(picksFile()); err == nil {
		json.Unmarshal(b, &p)
	}
	// Mosswood is Midnight from this version on, with the same move-once rule as the ball below.
	if !p.MidnightMoss {
		if p.Courts == nil {
			p.Courts = map[string]courtPick{}
		}
		p.Courts["mosswd"] = midnightCourt
		p.MidnightMoss = true
	}
	// Jam City sits on RB+RT from this version on, again moved once.
	if !p.JamCityDunk {
		if len(p.Dunks) == len(defDunks) {
			p.Dunks[len(p.Dunks)-1] = jamCity
		}
		p.JamCityDunk = true
	}
	if !p.HoneyDipDunk {
		if len(p.Dunks) == len(defDunks) {
			p.Dunks[1] = defDunks[1]
		}
		p.HoneyDipDunk = true
	}
	if !p.BonafideDunk {
		if len(p.Dunks) == len(defDunks) && p.Dunks[1] == 29 {
			p.Dunks[1] = bonafideDunk
		}
		p.BonafideDunk = true
	}
	if !p.SigDunks {
		if len(p.Dunks) == len(defDunks) {
			p.Dunks[6], p.Dunks[8], p.Dunks[9] = jordanDunk, doctorDunk, niqueDunk
		}
		p.SigDunks = true
	}
	if !p.SigTricks {
		if len(p.Tricks) == len(defTricks) {
			p.Tricks[1], p.Tricks[3] = biggieTrick, headBangerTrick
		}
		p.SigTricks = true
	}
	if !p.HigherDunks {
		if len(p.Dunks) == len(defDunks) {
			p.Dunks[5], p.Dunks[7] = mammaJamma, dunkalicious
		}
		p.HigherDunks = true
	}
	// Everyone gets the Old School (ABA) ball. Saves move to it once; a later pick is kept.
	if p.Ball == "" || !p.PopBall {
		p.Ball = defaultBall
		p.PopBall = true
		p.WhiteBall = true
	}
	if lockDefaults {
		p.FacesOn = true
	}
	return p
}

func savePicks(p offlinePicks) error {
	b, _ := json.MarshalIndent(p, "", " ")
	return os.WriteFile(picksFile(), b, 0o644)
}

type ballPatch struct {
	off  uint32
	data []byte
}

// ballPatches reads one ball's art out of the built-in ball pack.
func ballPatches(key string) ([]ballPatch, error) {
	raw, err := assetFS.ReadFile("assets/balls100.kcb")
	if err != nil || len(raw) < 8 || string(raw[:4]) != "KCB1" {
		return nil, errors.New("the ball pack is missing")
	}
	zr, err := zlib.NewReader(bytes.NewReader(raw[4:]))
	if err != nil {
		return nil, err
	}
	b, err := io.ReadAll(zr)
	if err != nil {
		return nil, err
	}
	n := int(binary.BigEndian.Uint32(b[0:4]))
	p := 4
	for i := 0; i < n; i++ {
		if p+34 > len(b) {
			break
		}
		k := strings.TrimRight(string(b[p:p+32]), "\x00")
		cnt := int(binary.BigEndian.Uint16(b[p+32:]))
		p += 34
		var out []ballPatch
		for j := 0; j < cnt; j++ {
			off := binary.BigEndian.Uint32(b[p:])
			ln := int(binary.BigEndian.Uint32(b[p+4:]))
			p += 8 + 20
			out = append(out, ballPatch{off, b[p : p+ln]})
			p += ln
		}
		if k == key {
			return out, nil
		}
	}
	return nil, errors.New("unknown ball: " + key)
}

// applyPicks writes the saved picks into the player's Kiing's Court copy of the game.
func applyPicks(game string) error { return applyPicksWith(game, loadPicks()) }

// canonicalPicks is the one standard look every player uses in online games (stock ball, courts, shoes, music, sounds
// and the first outfit colorway of each Street Legend). Every player's game copy must hold exactly the same data
// or the match desyncs at frame 0; a player's own picks come back the next time they play offline.
func canonicalPicks() offlinePicks {
	pk := offlinePicks{Ball: defaultBall, Courts: map[string]courtPick{"mosswd": midnightCourt}, Legends: map[string]int{}, FacesOn: lockDefaults} // bundled faces: the same file for everyone
	if pack, err := loadOutfits(); err == nil {
		for k := range pack {
			if strings.HasSuffix(k, ":0") {
				pk.Legends[strings.TrimSuffix(k, ":0")] = 0
			}
		}
	}
	return pk
}

// applyOnlinePicks puts the standard look into the player's game copy before an online game.
func applyOnlinePicks(game string) {
	if game == "" {
		return
	}
	if err := applyPicksWith(game, canonicalPicks()); err != nil {
		logf("online picks: %v", err)
	}
}

func applyPicksWith(game string, pk offlinePicks) (rerr error) {
	offMu.Lock()
	defer offMu.Unlock()
	defer func() {
		if r := recover(); r != nil {
			logf("picks: crashed and was skipped: %v\n%s", r, debug.Stack())
			rerr = fmt.Errorf("picks crashed: %v", r)
		}
	}()
	if game == "" {
		return errors.New("no game copy yet")
	}
	ps, err := ballPatches(pk.Ball)
	if err != nil {
		logf("picks: %v", err)
		return err
	}
	f, err := os.OpenFile(game, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	fst, err := readFST(f)
	if err != nil {
		return err
	}
	write := func(file string, list []ballPatch) error {
		fl, ok := fst[file]
		if !ok {
			return errors.New("this game copy is missing " + file)
		}
		for _, x := range list {
			if int64(x.off)+int64(len(x.data)) > fl.size {
				return errors.New("the art does not fit this game copy")
			}
			if _, err := f.WriteAt(x.data, fl.off+int64(x.off)); err != nil {
				return err
			}
		}
		return nil
	}
	if err := write("xf/xf000003", ps); err != nil {
		return err
	}
	if err := applyCourts(f, fst, pk); err != nil {
		logf("courts: %v", err)
	}
	if err := applyHoops(f, fst); err != nil {
		logf("hoops: %v", err)
	}
	if err := applySky(f, fst, pk.Sky); err != nil {
		logf("sky: %v", err)
	}
	if err := applyShoes(f, fst, pk); err != nil {
		logf("shoes: %v", err)
	}
	if err := applyRatings(f, fst); err != nil {
		logf("ratings: %v", err)
	}
	// Street 1 teams are shelved: the Choose Team grid only lists the NBA teams and Team Lunatics. See street1.go.
	// if err := applyStreet1Teams(f, fst); err != nil { logf("street 1 teams: %v", err) }
	if pk.FacesOn {
		atomic.StoreInt32(&facesOn, 1)
	} else {
		atomic.StoreInt32(&facesOn, 0)
	}
	if err := applyJerseyFix(f, fst); err != nil {
		logf("jerseys: %v", err)
	}
	if err := applyHair(f, fst); err != nil {
		logf("hair: %v", err)
	}
	if err := applyClothes(f, fst); err != nil {
		logf("clothes: %v", err)
	}
	applyPortraits(f, fst)
	applySkin(f, fst)
	applyBanner(f, fst)
	applyMusic(f, fst, pk.Music)
	applySfx(f, fst, !pk.SfxOff)
	if len(pk.Legends) > 0 {
		pack, err := loadOutfits()
		if err == nil {
			for slot, n := range pk.Legends {
				if list := pack[slot+":"+strconv.Itoa(n)]; list != nil {
					if err := write("xf/xf000002", list); err != nil {
						return err
					}
				}
			}
		} else {
			logf("outfits: %v", err)
		}
	}
	return nil
}

// loadOutfits reads the Street Legends outfit pack: "slot:colorway" -> art patches.
func loadOutfits() (map[string][]ballPatch, error) {
	raw, err := assetFS.ReadFile("assets/outfits.kcc")
	if err != nil || len(raw) < 8 || string(raw[:4]) != "KCC1" {
		return nil, errors.New("the outfit pack is missing")
	}
	zr, err := zlib.NewReader(bytes.NewReader(raw[4:]))
	if err != nil {
		return nil, err
	}
	b, err := io.ReadAll(zr)
	if err != nil {
		return nil, err
	}
	out := map[string][]ballPatch{}
	nl := int(binary.BigEndian.Uint16(b[0:2]))
	p := 2
	for i := 0; i < nl; i++ {
		slot := int(binary.BigEndian.Uint16(b[p:]))
		ncw := int(binary.BigEndian.Uint16(b[p+2:]))
		p += 4
		for c := 0; c < ncw; c++ {
			cnt := int(binary.BigEndian.Uint16(b[p:]))
			p += 2
			var list []ballPatch
			for j := 0; j < cnt; j++ {
				off := binary.BigEndian.Uint32(b[p:])
				ln := int(binary.BigEndian.Uint32(b[p+4:]))
				p += 8
				list = append(list, ballPatch{off, b[p : p+ln]})
				p += ln
			}
			out[strconv.Itoa(slot)+":"+strconv.Itoa(c)] = list
		}
	}
	return out, nil
}

func gameCopy() string {
	if l := loadLast(); l != nil && l.Patched != "" {
		if _, err := os.Stat(l.Patched); err == nil {
			return l.Patched
		}
	}
	return ""
}

func registerOffline(mux *http.ServeMux) {
	// Share code: all your looks in one short text, so a friend can paste it and get the same set.
	mux.HandleFunc("/api/offline/share", func(w http.ResponseWriter, r *http.Request) {
		p := loadPicks()
		p.Quality = ""
		b, _ := json.Marshal(p)
		var z bytes.Buffer
		zw := zlib.NewWriter(&z)
		zw.Write(b)
		zw.Close()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"code": "KC1-" + base64.RawURLEncoding.EncodeToString(z.Bytes())})
	})
	mux.HandleFunc("/api/offline/import", func(w http.ResponseWriter, r *http.Request) {
		code := strings.TrimSpace(r.URL.Query().Get("code"))
		fail := func(m string) { http.Error(w, m, 400) }
		if !strings.HasPrefix(code, "KC1-") {
			fail("That is not a Kiing's Court share code.")
			return
		}
		raw, err := base64.RawURLEncoding.DecodeString(code[4:])
		if err != nil {
			fail("The code looks cut off. Copy all of it.")
			return
		}
		zr, err := zlib.NewReader(bytes.NewReader(raw))
		if err != nil {
			fail("The code looks cut off. Copy all of it.")
			return
		}
		var in offlinePicks
		if err := json.NewDecoder(io.LimitReader(zr, 1<<20)).Decode(&in); err != nil {
			fail("The code looks cut off. Copy all of it.")
			return
		}
		if _, err := ballPatches(in.Ball); in.Ball != "" && err != nil {
			fail("That code uses a ball this version does not have. Update the launcher.")
			return
		}
		cur := loadPicks()
		in.Quality = cur.Quality
		if err := savePicks(in); err != nil {
			fail(err.Error())
			return
		}
		if g := gameCopy(); g != "" {
			if err := applyPicks(g); err != nil {
				logf("import: %v", err)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]bool{"ok": true})
	})
	mux.HandleFunc("/api/offline/moves", movesHandler)
	mux.HandleFunc("/api/offline/sfx", sfxHandler)
	mux.HandleFunc("/api/offline/music", musicHandler)
	mux.HandleFunc("/api/offline/music/get", musicGetHandler)
	mux.HandleFunc("/api/offline/faces", func(w http.ResponseWriter, r *http.Request) {
		p := loadPicks()
		if v := r.URL.Query().Get("on"); r.Method == "POST" && (v == "1" || v == "0") {
			p.FacesOn = v == "1"
			savePicks(p)
			if g := gameCopy(); g != "" {
				applyPicks(g)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]bool{"on": p.FacesOn || lockDefaults})
	})
	mux.HandleFunc("/api/offline/quality", func(w http.ResponseWriter, r *http.Request) {
		p := loadPicks()
		if q := r.URL.Query().Get("q"); r.Method == "POST" && (q == "std" || q == "hd" || q == "4k") {
			p.Quality = q
			savePicks(p)
		}
		if p.Quality == "" {
			p.Quality = "std"
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"quality": p.Quality})
	})
	mux.HandleFunc("/api/offline/ballprev/", func(w http.ResponseWriter, r *http.Request) {
		name := filepath.Base(r.URL.Path)
		b, err := ballPrevFS.ReadFile("assets/ballprev/" + name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "max-age=86400")
		w.Write(b)
	})
	mux.HandleFunc("/api/offline/balls", func(w http.ResponseWriter, r *http.Request) {
		b, _ := assetFS.ReadFile("assets/balls100.json")
		var list any
		json.Unmarshal(b, &list)
		jsonOut(w, map[string]any{"balls": list, "pick": loadPicks().Ball, "ready": gameCopy() != ""})
	})
	mux.HandleFunc("/api/offline/legends", func(w http.ResponseWriter, r *http.Request) {
		b, _ := assetFS.ReadFile("assets/legends.json")
		var list any
		json.Unmarshal(b, &list)
		jsonOut(w, map[string]any{"legends": list, "picks": loadPicks().Legends, "ready": gameCopy() != ""})
	})
	mux.HandleFunc("/api/offline/legend", func(w http.ResponseWriter, r *http.Request) {
		slot := r.URL.Query().Get("slot")
		n, err := strconv.Atoi(r.URL.Query().Get("cw"))
		if err != nil || n < 0 || n > 200 {
			http.Error(w, "bad colorway", 400)
			return
		}
		pack, perr := loadOutfits()
		if perr != nil || pack[slot+":"+strconv.Itoa(n)] == nil {
			http.Error(w, "that outfit is not in the pack", 400)
			return
		}
		p := loadPicks()
		if p.Legends == nil {
			p.Legends = map[string]int{}
		}
		p.Legends[slot] = n
		if err := savePicks(p); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		applied := false
		if g := gameCopy(); g != "" {
			if err := applyPicks(g); err != nil {
				http.Error(w, "Saved your pick, but could not put it in the game yet: "+err.Error(), 500)
				return
			}
			applied = true
		}
		jsonOut(w, map[string]any{"ok": true, "applied": applied})
	})
	mux.HandleFunc("/api/offline/shoes", func(w http.ResponseWriter, r *http.Request) {
		p := loadPicks()
		jsonOut(w, map[string]any{"p": p.ShoeP, "s": p.ShoeS, "ready": gameCopy() != ""})
	})
	mux.HandleFunc("/api/offline/shoe", func(w http.ResponseWriter, r *http.Request) {
		pp, ss := r.URL.Query().Get("p"), r.URL.Query().Get("s")
		if pp != "" {
			if _, _, _, ok := hexRGB(pp); !ok {
				http.Error(w, "bad color", 400)
				return
			}
			if _, _, _, ok := hexRGB(ss); !ok {
				http.Error(w, "bad color", 400)
				return
			}
		}
		p := loadPicks()
		p.ShoeP, p.ShoeS = pp, ss
		if err := savePicks(p); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		applied := false
		if g := gameCopy(); g != "" {
			if err := applyPicks(g); err != nil {
				http.Error(w, "Saved your pick, but could not put it in the game yet: "+err.Error(), 500)
				return
			}
			applied = true
		}
		jsonOut(w, map[string]any{"ok": true, "applied": applied})
	})
	mux.HandleFunc("/api/offline/courts", func(w http.ResponseWriter, r *http.Request) {
		jsonOut(w, map[string]any{"courts": courtDefs, "picks": loadPicks().Courts, "ready": gameCopy() != ""})
	})
	mux.HandleFunc("/api/offline/sky", func(w http.ResponseWriter, r *http.Request) {
		p := loadPicks()
		if m := r.URL.Query().Get("m"); m == "mixed" || m == "original" || m == "variety" || slices.Contains(skySets, m) {
			p.Sky = m
			if err := savePicks(p); err != nil {
				jsonOut(w, map[string]any{"error": err.Error()})
				return
			}
			if g := gameCopy(); g != "" {
				if err := applyPicks(g); err != nil {
					jsonOut(w, map[string]any{"error": err.Error()})
					return
				}
			}
		}
		if p.Sky == "" {
			p.Sky = "variety"
		}
		jsonOut(w, map[string]any{"sky": p.Sky})
	})
	mux.HandleFunc("/api/offline/court", func(w http.ResponseWriter, r *http.Request) {
		key, fc, lc := r.URL.Query().Get("key"), r.URL.Query().Get("f"), r.URL.Query().Get("l")
		known := false
		for _, c := range courtDefs {
			known = known || c.Key == key
		}
		if !known {
			http.Error(w, "unknown court", 400)
			return
		}
		p := loadPicks()
		if p.Courts == nil {
			p.Courts = map[string]courtPick{}
		}
		if fc == "" {
			delete(p.Courts, key)
		} else {
			if _, _, _, ok := hexRGB(fc); !ok {
				http.Error(w, "bad color", 400)
				return
			}
			if _, _, _, ok := hexRGB(lc); !ok {
				http.Error(w, "bad color", 400)
				return
			}
			p.Courts[key] = courtPick{fc, lc}
		}
		if err := savePicks(p); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		applied := false
		if g := gameCopy(); g != "" {
			if err := applyPicks(g); err != nil {
				http.Error(w, "Saved your pick, but could not put it in the game yet: "+err.Error(), 500)
				return
			}
			applied = true
		}
		jsonOut(w, map[string]any{"ok": true, "applied": applied})
	})
	mux.HandleFunc("/api/offline/ball", func(w http.ResponseWriter, r *http.Request) {
		key := r.URL.Query().Get("key")
		if _, err := ballPatches(key); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		p := loadPicks()
		p.Ball = key
		if err := savePicks(p); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		applied := false
		if g := gameCopy(); g != "" {
			if err := applyPicks(g); err != nil {
				http.Error(w, "Saved your pick, but could not put it in the game yet: "+err.Error(), 500)
				return
			}
			applied = true
		}
		jsonOut(w, map[string]any{"ok": true, "applied": applied})
	})
}

// applyRatings makes sure the player database in the game copy is the newest one built into this launcher, so a
// game copy made by an older build gets new ratings without being rebuilt. Same bytes for every player online.
func applyRatings(f *os.File, fst map[string]isoFile) error {
	kcp, _ := assetFS.ReadFile("assets/courts.kcp")
	ents, err := parseKCP(kcp)
	if err != nil {
		return err
	}
	fl, ok := fst["database/xdbplyr.adf"]
	if !ok {
		return errors.New("this game copy has no player database")
	}
	for _, e := range ents {
		if e.path != "database/xdbplyr.adf" {
			continue
		}
		if int64(e.off)+int64(len(e.data)) > fl.size {
			return errors.New("player database does not fit")
		}
		cur := make([]byte, len(e.data))
		if _, err := f.ReadAt(cur, fl.off+int64(e.off)); err == nil && bytes.Equal(cur, e.data) {
			return nil
		}
		_, err := f.WriteAt(e.data, fl.off+int64(e.off))
		return err
	}
	return nil
}
