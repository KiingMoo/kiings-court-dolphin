package main

import (
	"encoding/binary"
	"errors"
	"math"
	"os"
)

// Court Studio: the Kiing's Court court art is two-tone (floor, lines) with a darker sideline strip, so a court can be
// recolored to any floor/line pair by sliding each pixel between the old pair and the new one.

type courtDef struct {
	Key   string  `json:"key"`
	Name  string  `json:"name"`
	Viv   string  // file inside xf/
	Gsh   string
	Tag   string
	Floor string `json:"floor"`
	Line  string `json:"line"`
	Strip string
	SX    float64
}

var courtDefs = []courtDef{
	{"forest", "Forest Park", "forest.viv", "foresto.gsh", "cort", "#F1F1EE", "#101114", "#C9C9C6", 0.78},
	{"center", "Center Court", "center.viv", "centero.gsh", "cort", "#2158C4", "#F4F1E6", "#0E2552", 0.78},
	{"foster", "Foster Park", "foster.viv", "fostero.gsh", "cort", "#7E1B27", "#F2E8D8", "#3C0C13", 0.84},
	{"mosswd", "Mosswood Park", "mosswd.viv", "mosswdo.gsh", "cort", "#0F8F95", "#F4EFE2", "#08403F", 0.78},
	{"ruckrc", "Rucker Classic", "ruckrc.viv", "ruckrco.gsh", "cort", "#5C6572", "#F5F5F2", "#272B33", 0.68},
	{"seattl", "Seattle", "seattl.viv", "seattlo.gsh", "cort", "#B9C2CF", "#13224A", "#5A5F68", 0.75},
	{"rucker", "Rucker Park", "rucker.viv", "ruckero.gsh", "crt2", "#63309F", "#FFC81E", "#2F1650", 0.78},
	{"solhol", "Soul Hoops", "solhol.viv", "solholo.gsh", "qtct", "#D8671C", "#FFF6E8", "#5B2A0B", 0.90},
	{"nycage", "NYC Cage", "nycage.viv", "nycageo.gsh", "qtct", "#14161C", "#F4F1E6", "#000000", 1.0},
	{"philly", "Philly", "philly.viv", "phillyo.gsh", "cort", "#1B1C22", "#3A3C46", "#000000", 1.0},
}

// courtStandard is the look a court gets when the player has not picked colors for it.
var courtStandard = map[string]courtPick{
	"rucker": {F: "#121214", L: "#ffc81e"}, // black with yellow lines
	"forest": {F: "#123d29", L: "#f3e7c3"}, // Lincoln College: forest green with cream lines
}

type courtPick struct {
	F string `json:"f"`
	L string `json:"l"`
}

type courtLoc struct {
	off  int64 // absolute offset of the texture data in the game image
	w, h int
}

func locateCourt(f *os.File, fst map[string]isoFile, c courtDef) (courtLoc, error) {
	return locateTex(f, fst, c, 0x1e)
}

// locateTex finds a named texture of the given stored format inside a court file.
func locateTex(f *os.File, fst map[string]isoFile, c courtDef, format byte) (courtLoc, error) {
	fl, ok := fst["xf/"+c.Viv]
	if !ok {
		return courtLoc{}, errors.New("court file missing: " + c.Viv)
	}
	hd := make([]byte, 16)
	if _, err := f.ReadAt(hd, fl.off); err != nil || string(hd[:4]) != "BIGF" {
		return courtLoc{}, errors.New("court file not recognised")
	}
	n := int(binary.BigEndian.Uint32(hd[8:12]))
	tbl := make([]byte, 16+n*40)
	f.ReadAt(tbl, fl.off)
	pos := 16
	for i := 0; i < n && pos+8 < len(tbl); i++ {
		off := int64(binary.BigEndian.Uint32(tbl[pos:]))
		e := pos + 8
		for e < len(tbl) && tbl[e] != 0 {
			e++
		}
		name := string(tbl[pos+8 : e])
		pos = e + 1
		if name != c.Gsh {
			continue
		}
		head := make([]byte, 16)
		f.ReadAt(head, fl.off+off)
		cnt := int(binary.BigEndian.Uint32(head[8:12]))
		dir := make([]byte, cnt*8)
		f.ReadAt(dir, fl.off+off+16)
		for j := 0; j < cnt; j++ {
			if string(dir[j*8:j*8+4]) == c.Tag {
				o := int64(binary.BigEndian.Uint32(dir[j*8+4:]))
				th := make([]byte, 8)
				f.ReadAt(th, fl.off+off+o)
				if th[0] != format {
					return courtLoc{}, errors.New("unexpected court texture format")
				}
				return courtLoc{fl.off + off + o + 0x10, int(binary.BigEndian.Uint16(th[4:])), int(binary.BigEndian.Uint16(th[6:]))}, nil
			}
		}
	}
	return courtLoc{}, errors.New("court art not found in " + c.Viv)
}

// accentDist is how far from the floor-to-line blend a pixel must be to count as painted accent.
const accentDist = 0.5

func lum3(c [3]float64) float64 { return 0.299*c[0] + 0.587*c[1] + 0.114*c[2] }

func recolorCourt(rgb []byte, w, h int, c courtDef, f1, l1 [3]float64) []byte {
	pr, pg, pb, _ := hexRGB(c.Floor)
	F0 := [3]float64{pr, pg, pb}
	pr, pg, pb, _ = hexRGB(c.Line)
	L0 := [3]float64{pr, pg, pb}
	pr, pg, pb, _ = hexRGB(c.Strip)
	S0 := [3]float64{pr, pg, pb}
	S1 := [3]float64{f1[0] * 0.42, f1[1] * 0.42, f1[2] * 0.42}
	var dv [3]float64
	dd := 0.0
	for k := 0; k < 3; k++ {
		dv[k] = L0[k] - F0[k]
		dd += dv[k] * dv[k]
	}
	gain := math.Min(2, math.Max(0.5, lum3(f1)/math.Max(lum3(F0), 0.05)))
	sx := int(c.SX * float64(w))
	out := make([]byte, len(rgb))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			o := (y*w + x) * 3
			p := [3]float64{float64(rgb[o]) / 255, float64(rgb[o+1]) / 255, float64(rgb[o+2]) / 255}
			var n [3]float64
			if c.SX < 1 && x >= sx {
				lr := lum3(p) / math.Max(lum3(S0), 0.02)
				for k := 0; k < 3; k++ {
					n[k] = S1[k] * math.Min(lr, 2.2)
				}
			} else {
				t := 0.0
				if dd > 1e-6 {
					t = ((p[0]-F0[0])*dv[0] + (p[1]-F0[1])*dv[1] + (p[2]-F0[2])*dv[2]) / dd
					t = math.Min(1, math.Max(0, t))
				}
				off := 0.0
				for k := 0; k < 3; k++ {
					d := p[k] - (F0[k] + t*dv[k])
					off += d * d
				}
				for k := 0; k < 3; k++ {
					base0 := F0[k] + t*dv[k]
					n[k] = f1[k] + t*(l1[k]-f1[k]) + (p[k]-base0)*gain
					if off > accentDist*accentDist {
						n[k] = p[k] // a painted key in its own colour stays that colour
					}
				}
			}
			for k := 0; k < 3; k++ {
				out[o+k] = byte(math.Round(math.Min(1, math.Max(0, n[k])) * 255))
			}
		}
	}
	return out
}

// applyCourts writes each court's floor, recolored if the player picked colors, and Philly's silver lines.
func applyCourts(f *os.File, fst map[string]isoFile, pk offlinePicks) error {
	for _, c := range courtDefs {
		base, err := courtFloor(c.Key)
		if err != nil {
			return err
		}
		loc, err := locateCourt(f, fst, c)
		if err != nil {
			return err
		}
		if len(base) != loc.w*loc.h/2 {
			return errors.New("unexpected court size in " + c.Viv)
		}
		rgb := decodeCMPR(base, loc.w, loc.h)
		standard := true
		pick, has := pk.Courts[c.Key]
		if !has {
			pick, has = courtStandard[c.Key]
		}
		if has {
			fr, fg, fb, ok1 := hexRGB(pick.F)
			lr, lg, lb, ok2 := hexRGB(pick.L)
			if !ok1 || !ok2 {
				return errors.New("bad court colors")
			}
			rgb = recolorCourt(rgb, loc.w, loc.h, c, [3]float64{fr, fg, fb}, [3]float64{lr, lg, lb})
			standard = pick == courtStandard[c.Key] || (c.Key == "mosswd" && pick == midnightCourt)
		}
		out := encodeCMPR(ombreFloor(rgb, loc.w, loc.h, c.Key, standard), loc.w, loc.h)
		if _, err := f.WriteAt(out, loc.off); err != nil {
			return err
		}
		if c.Key == "philly" {
			c.Gsh, c.Tag = "phillya.gsh", "line"
			line, err := locateTex(f, fst, c, 0x16)
			if err != nil {
				return err
			}
			if line.w != lineW || line.h != lineH {
				return errors.New("unexpected line strip in " + c.Viv)
			}
			if _, err := f.WriteAt(silverLine(), line.off); err != nil {
				return err
			}
		}
	}
	return nil
}
