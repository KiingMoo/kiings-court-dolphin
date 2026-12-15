package main

import (
	"math"
	"sort"
)

// courtGlow is the second color of each court's ombre: both ends glow in it and fade to the floor color mid-court.
var courtGlow = map[string][3]float64{
	"forest": {42, 134, 82}, "center": {69, 149, 255}, "foster": {220, 62, 79}, "mosswd": {42, 78, 170},
	"ruckrc": {238, 119, 32}, "seattl": {16, 44, 98}, "rucker": {46, 46, 54}, "solhol": {255, 183, 65},
	"nycage": {0, 119, 235}, "philly": {100, 102, 107},
}

// ombreFloor fades the floor between its own color and the glow color. Lines and painted keys are far from the
// floor color, so they stay as they are. standard is false when the player picked their own floor color; the
// glow is then a lighter shade of that color.
func ombreFloor(rgb []byte, w, h int, key string, standard bool) []byte {
	var base [3]float64
	for k := 0; k < 3; k++ {
		v := make([]int, w*h)
		for i := range v {
			v[i] = int(rgb[i*3+k])
		}
		sort.Ints(v)
		base[k] = float64(v[len(v)/2])
	}
	glow, ok := courtGlow[key]
	if !ok || !standard {
		for k := range glow {
			glow[k] = math.Min(255, base[k]*1.8+30)
		}
	}
	lum := func(r, g, b float64) float64 { return .3*r + .59*g + .11*b }
	mid := math.Max(1, lum(base[0], base[1], base[2]))
	lift := 0.85
	if key == "forest" {
		lift = 1.0 // Uptown is white: do not darken it
	}
	out := make([]byte, len(rgb))
	copy(out, rgb)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			o := (y*w + x) * 3
			p := [3]float64{float64(rgb[o]), float64(rgb[o+1]), float64(rgb[o+2])}
			dist := math.Sqrt((p[0]-base[0])*(p[0]-base[0]) + (p[1]-base[1])*(p[1]-base[1]) + (p[2]-base[2])*(p[2]-base[2]))
			m := math.Min(1, math.Max(0, (75-dist)/30))
			if m == 0 {
				continue
			}
			t := math.Pow(math.Abs(float64(x)/float64(w-1)*2-1), 1.4)
			grain := math.Min(1.4, math.Max(0.65, lum(p[0], p[1], p[2])/mid))
			if key == "forest" {
				// Uptown stays one even color with no fade toward the ends, but keeps most of the worn paint grain so it does not look flat
				t = 0
				grain = 1 + (grain-1)*0.6
			}
			for k := 0; k < 3; k++ {
				c := math.Min(255, (base[k]*lift*(1-t)+glow[k]*t)*grain)
				out[o+k] = byte(p[k]*(1-m) + c*m + 0.5)
			}
		}
	}
	return out
}
