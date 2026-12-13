package main

import (
	"bytes"
	"compress/zlib"
	"errors"
	"io"
)

// The court floors are the PS2 mod's art (planks, clean lines) converted to the GameCube texture format.
// Philly's is the PS2 black asphalt; its lines are a separate strip, painted silver below.
var floorArt = []struct {
	key  string
	w, h int
}{
	{"forest", 512, 256}, {"center", 512, 256}, {"foster", 512, 256}, {"mosswd", 512, 256}, {"ruckrc", 512, 256},
	{"seattl", 512, 256}, {"rucker", 512, 256}, {"solhol", 512, 256}, {"nycage", 512, 256}, {"philly", 256, 256},
}

// courtFloor returns the packed floor art for a court.
func courtFloor(key string) ([]byte, error) {
	z, err := assetFS.ReadFile("assets/courtfloors.bin")
	if err != nil {
		return nil, err
	}
	r, err := zlib.NewReader(bytes.NewReader(z))
	if err != nil {
		return nil, err
	}
	all, err := io.ReadAll(r)
	if err != nil {
		return nil, errors.New("court floor art unreadable")
	}
	at := 0
	for _, a := range floorArt {
		size := a.w * a.h / 2
		if at+size > len(all) {
			break
		}
		if a.key == key {
			return all[at : at+size], nil
		}
		at += size
	}
	return nil, errors.New("no floor art for " + key)
}

const lineW, lineH = 128, 16

// silverLine is Philly's line strip: brushed silver with a bright ridge down the middle and soft edges.
// The game stores it as 32-bit color in 4x4 tiles, alpha and red first, then green and blue.
func silverLine() []byte {
	shade := [lineH]int{150, 158, 170, 186, 204, 222, 238, 246, 240, 224, 204, 186, 170, 158, 148, 142}
	alpha := [lineH]int{0, 90, 210, 255, 255, 255, 255, 255, 255, 255, 255, 255, 255, 210, 90, 0}
	out := make([]byte, 0, lineW*lineH*4)
	for ty := 0; ty < lineH; ty += 4 {
		for tx := 0; tx < lineW; tx += 4 {
			var ar, gb []byte
			for y := ty; y < ty+4; y++ {
				for x := tx; x < tx+4; x++ {
					v := shade[y] + (x*37+y*11)%13 - 6 // fine brushed grain
					ar = append(ar, byte(alpha[y]), byte(min(255, v-3)))
					gb = append(gb, byte(min(255, v)), byte(min(255, v+8)))
				}
			}
			out = append(append(out, ar...), gb...)
		}
	}
	return out
}
