package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupHome(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("AppData", t.TempDir())
}

// Everyone's online game copy must be byte-identical in the game data, whatever personal picks they had offline.
func TestOnlinePicksMakeIdentical(t *testing.T) {
	setupHome(t)
	kcp, _ := os.ReadFile("assets/courts.kcp")
	dir := t.TempDir()
	clean := filepath.Join(dir, "clean.iso")
	if err := buildPatchedGame("synth.iso", clean, kcp, nil); err != nil {
		t.Fatal(err)
	}
	applyOnlinePicks(clean)
	want, err := gameFingerprint(clean)
	if err != nil {
		t.Fatal(err)
	}
	pack, _ := loadOutfits()
	leg := map[string]int{}
	for k := range pack {
		if strings.HasSuffix(k, ":0") {
			leg[strings.TrimSuffix(k, ":0")] = 0
		}
	}
	for _, k := range []string{"team-lakers", "theme-lava"} {
		mine := filepath.Join(dir, "mine_"+k+".iso")
		if err := buildPatchedGame("synth.iso", mine, kcp, nil); err != nil {
			t.Fatal(err)
		}
		// personal picks: a different ball, every legend on its non-standard look, sfx off, cpu max, faces on
		pk := offlinePicks{Ball: k, Legends: map[string]int{}, SfxOff: true, CpuMax: true, FacesOn: true}
		for key := range leg {
			pk.Legends[key] = 1
		}
		if err := applyPicksWith(mine, pk); err != nil {
			t.Logf("personal picks: %v", err)
		}
		if h, _ := gameFingerprint(mine); h == want {
			t.Logf("%s: personal picks did not change the file (nothing to revert)", k)
		}
		applyOnlinePicks(mine)
		got, err := gameFingerprint(mine)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("%s: after online picks the game still differs (%s vs %s)", k, got[:8], want[:8])
		}
	}
}

// A .ciso unpacked with our unpacker and the plain .iso it came from must hash the same.
func TestCisoMatchesIso(t *testing.T) {
	setupHome(t)
	dir := t.TempDir()
	src, err := os.ReadFile("synth.iso")
	if err != nil {
		t.Fatal(err)
	}
	const bs = 2 << 20
	hdr := make([]byte, 0x8000)
	copy(hdr, "CISO")
	binary.LittleEndian.PutUint32(hdr[4:], bs)
	var body []byte
	for i := 0; i*bs < len(src); i++ {
		end := (i + 1) * bs
		if end > len(src) {
			end = len(src)
		}
		hdr[8+i] = 1
		blk := make([]byte, bs)
		copy(blk, src[i*bs:end])
		body = append(body, blk...)
	}
	ciso := filepath.Join(dir, "g.ciso")
	os.WriteFile(ciso, append(hdr, body...), 0o644)
	out := filepath.Join(dir, "unpacked.iso")
	if err := cisoToISO(ciso, out); err != nil {
		t.Fatal(err)
	}
	a, _ := gameFingerprint("synth.iso")
	b, err := gameFingerprint(out)
	if err != nil || a != b {
		t.Fatalf("ciso fingerprint differs: %v %v %v", a, b, err)
	}
}
