package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApplyBallPicks(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("AppData", t.TempDir())
	kcp, _ := os.ReadFile("assets/courts.kcp")
	dst := filepath.Join(t.TempDir(), "g.iso")
	if err := buildPatchedGame("synth.iso", dst, kcp, nil); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"team-lakers", "orange", "theme-lava"} {
		if err := savePicks(offlinePicks{Ball: k}); err != nil {
			t.Fatal(err)
		}
		if err := applyPicks(dst); err != nil {
			t.Fatalf("%s: %v", k, err)
		}
		f, _ := os.Open(dst)
		fst, _ := readFST(f)
		fl := fst["xf/xf000003"]
		ps, _ := ballPatches(k)
		for _, p := range ps {
			got := make([]byte, len(p.data))
			f.ReadAt(got, fl.off+int64(p.off))
			if string(got) != string(p.data) {
				t.Fatalf("%s: bytes not applied at %x", k, p.off)
			}
		}
		f.Close()
	}
	if _, err := ballPatches("nope"); err == nil {
		t.Fatal("expected unknown ball error")
	}
}

func TestApplyOutfits(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("AppData", t.TempDir())
	kcp, _ := os.ReadFile("assets/courts.kcp")
	dst := filepath.Join(t.TempDir(), "g.iso")
	if err := buildPatchedGame("synth.iso", dst, kcp, nil); err != nil {
		t.Fatal(err)
	}
	if err := savePicks(offlinePicks{Ball: "orange", Legends: map[string]int{"145": 7, "157": 39}}); err != nil {
		t.Fatal(err)
	}
	if err := applyPicks(dst); err != nil {
		t.Fatal(err)
	}
	pack, err := loadOutfits()
	if err != nil {
		t.Fatal(err)
	}
	f, _ := os.Open(dst)
	defer f.Close()
	fst, _ := readFST(f)
	fl := fst["xf/xf000002"]
	for _, k := range []string{"145:7", "157:39"} {
		if len(pack[k]) == 0 {
			t.Fatalf("%s missing from pack", k)
		}
		for _, p := range pack[k] {
			got := make([]byte, len(p.data))
			f.ReadAt(got, fl.off+int64(p.off))
			if string(got) != string(p.data) {
				t.Fatalf("%s: not applied at %x", k, p.off)
			}
		}
	}
	if len(pack) != 13*40 {
		t.Fatalf("pack has %d outfits", len(pack))
	}
}

func TestShoeStore(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("AppData", t.TempDir())
	kcp, _ := os.ReadFile("assets/courts.kcp")
	dst := filepath.Join(t.TempDir(), "g.iso")
	if err := buildPatchedGame("synth.iso", dst, kcp, nil); err != nil {
		t.Fatal(err)
	}
	read := func() ([]shoeTex, [][]byte) {
		f, _ := os.Open(dst)
		defer f.Close()
		fst, _ := readFST(f)
		fl := fst["xf/xf000002"]
		l, err := listShoes(f, fl.off)
		if err != nil {
			t.Fatal(err)
		}
		var ds [][]byte
		for _, x := range l {
			d := make([]byte, x.w*x.h/2)
			f.ReadAt(d, fl.off+int64(x.off))
			ds = append(ds, d)
		}
		return l, ds
	}
	l0, orig := read()
	if len(l0) < 250 {
		t.Fatalf("only %d shoe textures found", len(l0))
	}
	if err := savePicks(offlinePicks{Ball: "orange", ShoeP: "#d4161c", ShoeS: "#101114"}); err != nil {
		t.Fatal(err)
	}
	if err := applyPicks(dst); err != nil {
		t.Fatal(err)
	}
	_, colored := read()
	diff := 0
	for i := range orig {
		if string(orig[i]) != string(colored[i]) {
			diff++
		}
	}
	if diff < len(orig)/2 {
		t.Fatalf("only %d of %d shoes changed", diff, len(orig))
	}
	if err := savePicks(offlinePicks{Ball: "orange"}); err != nil {
		t.Fatal(err)
	}
	if err := applyPicks(dst); err != nil {
		t.Fatal(err)
	}
	_, back := read()
	for i := range orig {
		if string(orig[i]) != string(back[i]) {
			t.Fatalf("shoe %d was not restored", i)
		}
	}
	t.Logf("%d shoe textures, %d recolored, restore exact", len(l0), diff)
}

func TestCourtStudio(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("AppData", t.TempDir())
	kcp, _ := os.ReadFile("assets/courts.kcp")
	dst := filepath.Join(t.TempDir(), "g.iso")
	if err := buildPatchedGame("synth.iso", dst, kcp, nil); err != nil {
		t.Fatal(err)
	}
	f, _ := os.Open(dst)
	fst, _ := readFST(f)
	var locs []courtLoc
	var orig [][]byte
	for _, c := range courtDefs {
		l, err := locateCourt(f, fst, c)
		if err != nil {
			t.Fatalf("%s: %v", c.Key, err)
		}
		d := make([]byte, l.w*l.h/2)
		f.ReadAt(d, l.off)
		locs, orig = append(locs, l), append(orig, d)
	}
	f.Close()
	picks := map[string]courtPick{}
	for _, c := range courtDefs {
		picks[c.Key] = courtPick{"#101114", "#f2b82e"}
	}
	if err := savePicks(offlinePicks{Ball: "orange", Courts: picks}); err != nil {
		t.Fatal(err)
	}
	if err := applyPicks(dst); err != nil {
		t.Fatal(err)
	}
	f, _ = os.Open(dst)
	for i, l := range locs {
		d := make([]byte, l.w*l.h/2)
		f.ReadAt(d, l.off)
		if string(d) == string(orig[i]) {
			t.Fatalf("court %s unchanged", courtDefs[i].Key)
		}
	}
	f.Close()
	if err := savePicks(offlinePicks{Ball: "orange"}); err != nil {
		t.Fatal(err)
	}
	if err := applyPicks(dst); err != nil {
		t.Fatal(err)
	}
	f, _ = os.Open(dst)
	defer f.Close()
	for i, l := range locs {
		d := make([]byte, l.w*l.h/2)
		f.ReadAt(d, l.off)
		if string(d) != string(orig[i]) {
			t.Fatalf("court %s not restored", courtDefs[i].Key)
		}
	}
}

func TestShareCodeRoundTrip(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("AppData", t.TempDir())
	mux := http.NewServeMux()
	registerOffline(mux)
	p := loadPicks()
	p.Ball, p.ShoeP = "grape", "#112233"
	savePicks(p)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/offline/share", nil))
	var j map[string]string
	json.Unmarshal(rec.Body.Bytes(), &j)
	p.Ball, p.ShoeP = "", ""
	savePicks(p)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/offline/import?code="+url.QueryEscape(j["code"]), nil))
	if rec.Code != 200 || loadPicks().Ball != "grape" || loadPicks().ShoeP != "#112233" {
		t.Fatalf("share round trip failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/offline/import?code=junk", nil))
	if rec.Code != 400 {
		t.Fatal("junk code should be refused")
	}
}

func TestParseScore(t *testing.T) {
	if s := parseScore("a=6 b=21 addr=123"); !s.OK || !s.Final || s.A != 6 || s.B != 21 {
		t.Fatalf("bad: %+v", s)
	}
	if s := parseScore("a=3 b=20 addr=1"); !s.OK || s.Final {
		t.Fatalf("not final: %+v", s)
	}
	if s := parseScore("none"); s.OK {
		t.Fatal("none must not be ok")
	}
	if s := parseScore("a=999 b=3"); s.OK {
		t.Fatal("out of range must not be ok")
	}
}

func TestIndexWithPrefs(t *testing.T) {
	out := string(indexWithPrefs([]byte("<html><head></head><body></body></html>")))
	if !strings.Contains(out, "/api/prefs") || !strings.Contains(out, "<head><script>") {
		t.Fatal("prefs shim not injected")
	}
}
