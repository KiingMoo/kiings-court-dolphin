package main

import (
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
)

// Shoe Store: every player's shoe art is recolored from the game's own original textures, so a pick can be
// changed any time without the art getting worse. The Street Legends' shoes come from their outfits instead.

type shoeTex struct {
	off  uint32 // offset inside xf/xf000002
	w, h int
}

func listShoes(f *os.File, base int64) ([]shoeTex, error) {
	hd := make([]byte, 16)
	if _, err := f.ReadAt(hd, base); err != nil || string(hd[:4]) != "BIGF" {
		return nil, errors.New("art file not recognised")
	}
	n := int(binary.BigEndian.Uint32(hd[8:12]))
	tbl := make([]byte, 16+n*40)
	f.ReadAt(tbl, base)
	pos := 16
	var out []shoeTex
	for i := 0; i < n; i++ {
		if pos+8 > len(tbl) {
			break
		}
		off := binary.BigEndian.Uint32(tbl[pos:])
		e := pos + 8
		for e < len(tbl) && tbl[e] != 0 {
			e++
		}
		pos = e + 1
		if i >= 726 && i <= 778 { // Street Legends
			continue
		}
		head := make([]byte, 16)
		if _, err := f.ReadAt(head, base+int64(off)); err != nil || string(head[:4]) != "SHPG" {
			continue
		}
		cnt := int(binary.BigEndian.Uint32(head[8:12]))
		if cnt <= 0 || cnt > 16 {
			continue
		}
		dir := make([]byte, cnt*8)
		f.ReadAt(dir, base+int64(off)+16)
		for j := 0; j < cnt; j++ {
			if string(dir[j*8:j*8+4]) != "shoe" {
				continue
			}
			o := binary.BigEndian.Uint32(dir[j*8+4:])
			th := make([]byte, 8)
			f.ReadAt(th, base+int64(off)+int64(o))
			w, h := int(binary.BigEndian.Uint16(th[4:])), int(binary.BigEndian.Uint16(th[6:]))
			if th[0] == 0x1e && w == 128 && h == 128 {
				out = append(out, shoeTex{off + o + 0x10, w, h})
			}
		}
	}
	return out, nil
}

func hexRGB(s string) (float64, float64, float64, bool) {
	if len(s) != 7 || s[0] != '#' {
		return 0, 0, 0, false
	}
	var v [3]float64
	for i := 0; i < 3; i++ {
		var x int
		for _, c := range s[1+2*i : 3+2*i] {
			x <<= 4
			switch {
			case c >= '0' && c <= '9':
				x |= int(c - '0')
			case c >= 'a' && c <= 'f':
				x |= int(c-'a') + 10
			case c >= 'A' && c <= 'F':
				x |= int(c-'A') + 10
			default:
				return 0, 0, 0, false
			}
		}
		v[i] = float64(x) / 255
	}
	return v[0], v[1], v[2], true
}

func smooth(a, b, x float64) float64 {
	t := math.Min(1, math.Max(0, (x-a)/(b-a)))
	return t * t * (3 - 2*t)
}

// recolorShoe turns light panels into the primary color and mid-tone panels into the secondary one.
// Dark parts, laces shadows and the sole strip on the right stay as they were.
func recolorShoe(rgb []byte, w, h int, p, s [3]float64) []byte {
	out := make([]byte, len(rgb))
	copy(out, rgb)
	for y := 0; y < h; y++ {
		for x := 0; x < w*98/128; x++ {
			o := (y*w + x) * 3
			r, g, b := float64(rgb[o])/255, float64(rgb[o+1])/255, float64(rgb[o+2])/255
			l := 0.299*r + 0.587*g + 0.114*b
			wl := smooth(0.52, 0.72, l)
			wm := smooth(0.20, 0.34, l) * (1 - wl)
			for k := 0; k < 3; k++ {
				orig := float64(rgb[o+k]) / 255
				v := wl*math.Min(1, p[k]*(0.5+0.62*l)) + wm*math.Min(1, s[k]*(0.45+1.0*l)) + (1-wl-wm)*orig
				out[o+k] = byte(math.Round(math.Min(1, math.Max(0, v)) * 255))
			}
		}
	}
	return out
}

func shoeBackupFile() string { return filepath.Join(dataDir(), "shoe_orig.bin") }

// applyShoes writes the picked shoe colors (or restores the originals) in the game copy.
func applyShoes(f *os.File, fst map[string]isoFile, pk offlinePicks) error {
	fl, ok := fst["xf/xf000002"]
	if !ok {
		return errors.New("missing art file")
	}
	list, err := listShoes(f, fl.off)
	if err != nil {
		return err
	}
	// first time: keep the untouched originals so the art can always be rebuilt from them
	if _, err := os.Stat(shoeBackupFile()); err != nil {
		if pk.ShoeP == "" {
			return nil
		}
		buf := make([]byte, 4)
		binary.BigEndian.PutUint32(buf, uint32(len(list)))
		for _, t := range list {
			d := make([]byte, t.w*t.h/2)
			if _, err := f.ReadAt(d, fl.off+int64(t.off)); err != nil {
				return err
			}
			hd := make([]byte, 4)
			binary.BigEndian.PutUint32(hd, t.off)
			buf = append(buf, hd...)
			buf = append(buf, d...)
		}
		if err := os.WriteFile(shoeBackupFile(), buf, 0o644); err != nil {
			return err
		}
	}
	bk, err := os.ReadFile(shoeBackupFile())
	if err != nil || len(bk) < 4 {
		return errors.New("shoe backup unreadable")
	}
	n := int(binary.BigEndian.Uint32(bk))
	var p, s [3]float64
	recolor := false
	if pk.ShoeP != "" {
		pr, pg, pb, ok1 := hexRGB(pk.ShoeP)
		sr, sg, sb, ok2 := hexRGB(pk.ShoeS)
		if !ok1 || !ok2 {
			return errors.New("bad shoe colors")
		}
		p, s, recolor = [3]float64{pr, pg, pb}, [3]float64{sr, sg, sb}, true
	}
	const rec = 4 + 128*128/2
	for i := 0; i < n; i++ {
		e := 4 + i*(rec)
		if e+rec > len(bk) {
			break
		}
		off := binary.BigEndian.Uint32(bk[e:])
		d := bk[e+4 : e+rec]
		if recolor {
			d = encodeCMPR(recolorShoe(decodeCMPR(d, 128, 128), 128, 128, p, s), 128, 128)
		}
		if _, err := f.WriteAt(d, fl.off+int64(off)); err != nil {
			return err
		}
	}
	return nil
}
