package main

import (
	"bytes"
	"compress/zlib"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// The sky around a court is a box of five textures the game calls "cag" + back, front, left, right and up,
// in <court>k.gsh. assets/sky.bin holds the PS2 mod's starry pre-dawn sky in the same five faces.
const skySide, skyUp = 256 * 128 / 2, 256 * 256 / 2

var skyFaces = []struct {
	tag  string
	w, h int // size of the face in assets/sky.bin
}{{"cagb", 256, 128}, {"cagf", 256, 128}, {"cagl", 256, 128}, {"cagr", 256, 128}, {"cagu", 256, 256}}

// scaleFace fits one packed face to a court whose sky panel is another size (Foster's are twice as big).
func scaleFace(src []byte, sw, sh, w, h int) []byte {
	if sw == w && sh == h {
		return src
	}
	in := decodeCMPR(src, sw, sh)
	out := make([]byte, w*h*3)
	for y := 0; y < h; y++ {
		fy := math.Max(0, math.Min(float64(sh-1), (float64(y)+0.5)*float64(sh)/float64(h)-0.5))
		y0 := int(fy)
		y1, ty := min(y0+1, sh-1), fy-float64(y0)
		for x := 0; x < w; x++ {
			fx := math.Max(0, math.Min(float64(sw-1), (float64(x)+0.5)*float64(sw)/float64(w)-0.5))
			x0 := int(fx)
			x1, tx := min(x0+1, sw-1), fx-float64(x0)
			for k := 0; k < 3; k++ {
				at := func(px, py int) float64 { return float64(in[(py*sw+px)*3+k]) }
				top := at(x0, y0)*(1-tx) + at(x1, y0)*tx
				bot := at(x0, y1)*(1-tx) + at(x1, y1)*tx
				out[(y*w+x)*3+k] = byte(math.Round(top*(1-ty) + bot*ty))
			}
		}
	}
	return encodeCMPR(out, w, h)
}

// skySets are the nine skies packed in assets/sky.bin, in order. "morning" is the starry pre-dawn sky.
var skySets = []string{"morning", "sunny", "cloudy", "rainy", "sunset", "aurora", "desert", "jungle", "space"}

// skyChoice gives the sky set one court gets for a mode, or -1 to keep the game's own. "variety" hands the
// courts a different sky each, in order.
func skyChoice(mode, key string, n int) int {
	switch mode {
	case "original":
		return -1
	case "mixed":
		if cityCourts[key] {
			return 0
		}
		return -1
	case "variety", "":
		return varietySkies[n%len(varietySkies)]
	}
	for i, k := range skySets {
		if k == mode {
			return i
		}
	}
	return 0
}

// varietySkies: mostly daytime; only Mosswood (northern lights) and Soul in the Hole (stars) are night. Seattle (sunny) and Philly (cloudy) are always day.
// Indexes are into skySets; one entry per court in courtDefs order, same on every computer so online players match.
var varietySkies = []int{1, 6, 2, 5, 7, 1, 4, 0, 3, 2, 6}

// cityCourts get the stars in the "mixed" sky; the others keep the game's own daytime.
var cityCourts = map[string]bool{"center": true, "foster": true, "nycage": true, "philly": true, "rucker": true, "seattl": true}

func skyArt() ([]byte, error) {
	z, err := assetFS.ReadFile("assets/sky.bin")
	if err != nil {
		return nil, err
	}
	r, err := zlib.NewReader(bytes.NewReader(z))
	if err != nil {
		return nil, err
	}
	all, err := io.ReadAll(r)
	if err != nil || len(all) != len(skySets)*(4*skySide+skyUp) {
		return nil, errors.New("sky art unreadable")
	}
	return all, nil
}

// applySky writes each court's sky: "" or "morning" (starry everywhere), "mixed", or "original".
// The game's own sky is saved the first time, so it can be put back.
func applySky(f *os.File, fst map[string]isoFile, mode string) error {
	art, err := skyArt()
	if err != nil {
		return err
	}
	setSize := 4*skySide + skyUp
	for ci, c := range courtDefs {
		set := skyChoice(mode, c.Key, ci)
		stars := set >= 0
		c.Gsh = strings.TrimSuffix(c.Viv, ".viv") + "k.gsh"
		offs := make([]int64, len(skyFaces))
		var now, fit []byte
		at := 0
		for i, face := range skyFaces {
			c.Tag = face.tag
			loc, err := locateTex(f, fst, c, 0x1e)
			if err != nil {
				return err
			}
			offs[i] = loc.off
			b := make([]byte, loc.w*loc.h/2)
			if _, err := f.ReadAt(b, loc.off); err != nil {
				return err
			}
			now = append(now, b...)
			size := face.w * face.h / 2
			fit = append(fit, scaleFace(art[max(set, 0)*setSize+at:max(set, 0)*setSize+at+size], face.w, face.h, loc.w, loc.h)...)
			at += size
		}
		if len(fit) != len(now) {
			return errors.New("unexpected sky size in " + c.Viv)
		}
		backup := filepath.Join(dataDir(), "sky_orig_"+c.Key+".bin")
		out := fit
		if stars {
			if _, err := os.Stat(backup); err != nil && !bytes.Equal(now, fit) {
				if err := os.WriteFile(backup, now, 0o644); err != nil {
					return err
				}
			}
		} else {
			old, err := os.ReadFile(backup)
			if err != nil || len(old) != len(now) {
				continue // never changed, so it is still the game's own
			}
			out = old
		}
		at = 0
		for i := range skyFaces {
			// each face goes back where it came from, at the size the court had
			size := faceSize(f, fst, c, skyFaces[i].tag)
			if size == 0 || at+size > len(out) {
				return errors.New("unexpected sky size in " + c.Viv)
			}
			if _, err := f.WriteAt(out[at:at+size], offs[i]); err != nil {
				return err
			}
			at += size
		}
	}
	return nil
}

func faceSize(f *os.File, fst map[string]isoFile, c courtDef, tag string) int {
	c.Tag = tag
	loc, err := locateTex(f, fst, c, 0x1e)
	if err != nil {
		return 0
	}
	return loc.w * loc.h / 2
}
