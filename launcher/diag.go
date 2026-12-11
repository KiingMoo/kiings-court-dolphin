package main

import (
	"crypto/sha1"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// writeSetupCheck writes a plain-text report of what is really in place (build, Dolphin settings, controller layout,
// texture pack, and the ratings inside the game copy) to the player's Downloads folder, so a problem can be read
// from facts instead of guessed. It holds no passwords or ids.
func writeSetupCheck() {
	defer exportPortraitArchive()
	var b strings.Builder
	p := func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }
	p("Kiing's Court setup check  %s", time.Now().Format("2006-01-02 15:04:05"))
	p("launcher build %d (%s), %s/%s, running as %s", appBuild, version, runtime.GOOS, runtime.GOARCH, os.Args[0])
	p("installed build file: %d", installedBuild())
	p("app folder: %s", appRoot())
	_, derr := os.Stat(privateDolphin())
	p("private Dolphin present: %v (%s)", derr == nil, privateDolphin())
	cfg := filepath.Join(dolphinHome(), "User", "Config")
	ini, _ := os.ReadFile(dolphinIni())
	for _, k := range []string{"ISOPath0", "ISOPaths", "SIDevice0", "Fullscreen", "ConfirmStop"} {
		v := "(not set)"
		for _, ln := range strings.Split(string(ini), "\n") {
			if strings.HasPrefix(strings.TrimSpace(ln), k+" ") || strings.HasPrefix(strings.TrimSpace(ln), k+"=") {
				v = strings.TrimSpace(ln)
			}
		}
		p("Dolphin.ini %s", v)
	}
	gfx, _ := os.ReadFile(filepath.Join(cfg, "GFX.ini"))
	for _, ln := range strings.Split(string(gfx), "\n") {
		if strings.Contains(ln, "HiresTextures") || strings.Contains(ln, "EFBScale") || strings.Contains(ln, "DumpTextures") {
			p("GFX.ini %s", strings.TrimSpace(ln))
		}
	}
	pad, perr := os.ReadFile(filepath.Join(cfg, "GCPadNew.ini"))
	m, _ := os.ReadFile(filepath.Join(cfg, "kc_pad_layout.txt"))
	p("controller file present: %v, port 1 buttons mapped: %v, layout marker: %q (want %q)", perr == nil, padMapped(pad), strings.TrimSpace(string(m)), padLayoutVersion)
	if _, err := os.Stat(filepath.Join(cfg, "Profiles", "GCPad", "Kiings Court.ini")); err == nil {
		p("Dolphin profile 'Kiings Court': present")
	} else {
		p("Dolphin profile 'Kiings Court': MISSING")
	}
	tex := filepath.Join(dolphinHome(), "User", "Load", "Textures", "GNZE69")
	ents, _ := assetFS.ReadDir("assets/texpack")
	okc := 0
	for _, e := range ents {
		want, _ := assetFS.ReadFile("assets/texpack/" + e.Name())
		if got, err := os.ReadFile(filepath.Join(tex, e.Name())); err == nil && string(got) == string(want) {
			okc++
		}
	}
	p("rating texture pack: %d of %d files in place (%s)", okc, len(ents), tex)
	g := gameCopy()
	p("Kiing's Court game copy: %q", g)
	if g != "" {
		if f, err := os.Open(g); err == nil {
			defer f.Close()
			if fst, err := readFST(f); err == nil {
				writeFileList(fst)
				if fl, ok := fst["database/xdbplyr.adf"]; ok {
					cur := make([]byte, 52640)
					f.ReadAt(cur, fl.off)
					kcp, _ := assetFS.ReadFile("assets/courts.kcp")
					same := false
					if ents, err := parseKCP(kcp); err == nil {
						for _, e := range ents {
							if e.path == "database/xdbplyr.adf" {
								same = sha1.Sum(cur[e.off:int(e.off)+len(e.data)]) == sha1.Sum(e.data)
							}
						}
					}
					p("player ratings in game copy match this build: %v", same)
					for _, s := range []struct {
						n string
						i int
					}{{"Nelly", 153}, {"Stretch", 145}, {"Dime", 148}} {
						o := 0x38 + 202*s.i + 28
						var v []int
						for k := 0; k < 8; k++ {
							v = append(v, int(binary.BigEndian.Uint16(cur[o+2*k:])))
						}
						p("  %s shots/3pt/dunks/reb/power/blocks/steals/handles = %v", s.n, v)
					}
				}
			}
		}
	}
	for _, d := range []string{filepath.Join(mustHome(), "Downloads"), appRoot()} {
		if os.MkdirAll(d, 0o755) == nil {
			_ = os.WriteFile(filepath.Join(d, "KC_Setup_Check.txt"), []byte(b.String()), 0o644)
		}
	}
}

func mustHome() string { h, _ := os.UserHomeDir(); return h }

// exportPortraitArchive copies the game's own portrait archive (fe/xaports.bin) out of the player's game copy into
// Downloads as KC_xaports.bin, once, so the face work can be matched against the real file instead of guessed.
func exportPortraitArchive() {
	exportGameFiles()
	h, err := os.UserHomeDir()
	if err != nil {
		return
	}
	out := filepath.Join(h, "Downloads", "KC_xaports.bin")
	if st, err := os.Stat(out); err == nil && st.Size() > 1<<20 {
		return
	}
	f, err := os.Open(gameCopy())
	if err != nil {
		return
	}
	defer f.Close()
	fst, err := readFST(f)
	if err != nil {
		return
	}
	e, ok := fst["fe/xaports.bin"]
	if !ok || e.size <= 0 || e.size > 64<<20 {
		return
	}
	b := make([]byte, e.size)
	if _, err := f.ReadAt(b, e.off); err != nil {
		return
	}
	os.WriteFile(out, b, 0o644)
}

// exportGameFiles copies a few small music and video files out of the player's game copy into one Downloads folder,
// once, so the music work can be matched against the real GameCube files instead of the PS2 ones.
func exportGameFiles() {
	h, err := os.UserHomeDir()
	if err != nil {
		return
	}
	dir := filepath.Join(h, "Downloads", "KC_GameFiles")
	if _, err := os.Stat(filepath.Join(dir, "done.txt")); err == nil {
		return
	}
	f, err := os.Open(gameCopy())
	if err != nil {
		return
	}
	defer f.Close()
	fst, err := readFST(f)
	if err != nil {
		return
	}
	os.MkdirAll(dir, 0o755)
	for _, p := range []string{"music/fe_music/intro.asf", "music/zbeat/zbeat.mpf", "music/zbeat/whoosh.mus", "music/zbeat/tricks.mus",
		"music/loadloop/zbeatll.bnk", "cscripts/pathsong.cfg", "movies/xlp0001.nfx", "movies/xlp0004.nfx", "fe/xafeload.bin", "xf/xf000002"} {
		e, ok := fst[p]
		if !ok || e.size <= 0 || e.size > 70<<20 {
			continue
		}
		b := make([]byte, e.size)
		if _, err := f.ReadAt(b, e.off); err != nil {
			continue
		}
		os.WriteFile(filepath.Join(dir, strings.ReplaceAll(p, "/", "__")), b, 0o644)
	}
	os.WriteFile(filepath.Join(dir, "done.txt"), []byte("ok"), 0o644)
}

// writeFileList writes every file path in the game copy with its size to Downloads/KC_FileList.txt, so song, sound and
// clothes-editor files can be matched by name and size instead of guessed.
func writeFileList(fst map[string]isoFile) {
	names := make([]string, 0, len(fst))
	for k := range fst {
		names = append(names, k)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, k := range names {
		fmt.Fprintf(&b, "%s\t%d\n", k, fst[k].size)
	}
	_ = os.WriteFile(filepath.Join(mustHome(), "Downloads", "KC_FileList.txt"), []byte(b.String()), 0o644)
}
