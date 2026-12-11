package main

import "math"

// GameCube CMPR (S3TC/DXT1-style) textures: 8x8 tiles made of four 4x4 blocks. Used to recolor art on the fly.

func c565(v uint16) (int, int, int) {
	return int(v>>11&31) * 255 / 31, int(v>>5&63) * 255 / 63, int(v&31) * 255 / 31
}

// decodeCMPR returns w*h*3 RGB bytes.
func decodeCMPR(d []byte, w, h int) []byte {
	out := make([]byte, w*h*3)
	p := 0
	for by := 0; by < h; by += 8 {
		for bx := 0; bx < w; bx += 8 {
			for sy := 0; sy < 2; sy++ {
				for sx := 0; sx < 2; sx++ {
					if p+8 > len(d) {
						return out
					}
					v0 := uint16(d[p])<<8 | uint16(d[p+1])
					v1 := uint16(d[p+2])<<8 | uint16(d[p+3])
					r0, g0, b0 := c565(v0)
					r1, g1, b1 := c565(v1)
					var pal [4][3]int
					pal[0] = [3]int{r0, g0, b0}
					pal[1] = [3]int{r1, g1, b1}
					if v0 > v1 {
						pal[2] = [3]int{(2*r0 + r1) / 3, (2*g0 + g1) / 3, (2*b0 + b1) / 3}
						pal[3] = [3]int{(r0 + 2*r1) / 3, (g0 + 2*g1) / 3, (b0 + 2*b1) / 3}
					} else {
						pal[2] = [3]int{(r0 + r1) / 2, (g0 + g1) / 2, (b0 + b1) / 2}
						pal[3] = [3]int{0, 0, 0}
					}
					for y := 0; y < 4; y++ {
						row := d[p+4+y]
						for x := 0; x < 4; x++ {
							c := pal[(row>>(6-2*uint(x)))&3]
							o := ((by+sy*4+y)*w + bx + sx*4 + x) * 3
							out[o], out[o+1], out[o+2] = byte(c[0]), byte(c[1]), byte(c[2])
						}
					}
					p += 8
				}
			}
		}
	}
	return out
}

func q565(r, g, b float64) uint16 {
	cl := func(v, m float64) uint16 {
		if v < 0 {
			v = 0
		}
		if v > 255 {
			v = 255
		}
		return uint16(math.Round(v * m / 255))
	}
	return cl(r, 31)<<11 | cl(g, 63)<<5 | cl(b, 31)
}

// encodeCMPR packs w*h*3 RGB bytes into CMPR. Endpoints come from the block's main color axis, refined once.
func encodeCMPR(rgb []byte, w, h int) []byte {
	out := make([]byte, 0, w*h/2)
	for by := 0; by < h; by += 8 {
		for bx := 0; bx < w; bx += 8 {
			for sy := 0; sy < 2; sy++ {
				for sx := 0; sx < 2; sx++ {
					var px [16][3]float64
					var mean [3]float64
					for i := 0; i < 16; i++ {
						o := ((by+sy*4+i/4)*w + bx + sx*4 + i%4) * 3
						for k := 0; k < 3; k++ {
							px[i][k] = float64(rgb[o+k])
							mean[k] += px[i][k] / 16
						}
					}
					out = append(out, encBlock(px, mean)...)
				}
			}
		}
	}
	return out
}

func encBlock(px [16][3]float64, mean [3]float64) []byte {
	var cov [3][3]float64
	for i := 0; i < 16; i++ {
		var c [3]float64
		for k := 0; k < 3; k++ {
			c[k] = px[i][k] - mean[k]
		}
		for a := 0; a < 3; a++ {
			for b := 0; b < 3; b++ {
				cov[a][b] += c[a] * c[b]
			}
		}
	}
	tr := cov[0][0] + cov[1][1] + cov[2][2]
	if tr < 1 {
		v := q565(mean[0], mean[1], mean[2])
		return []byte{byte(v >> 8), byte(v), byte(v >> 8), byte(v), 0, 0, 0, 0}
	}
	ax := [3]float64{1, 1, 1}
	for it := 0; it < 6; it++ {
		var n [3]float64
		for a := 0; a < 3; a++ {
			for b := 0; b < 3; b++ {
				n[a] += cov[a][b] * ax[b]
			}
		}
		l := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
		if l == 0 {
			break
		}
		ax = [3]float64{n[0] / l, n[1] / l, n[2] / l}
	}
	lo, hi := 1e18, -1e18
	var plo, phi [3]float64
	for i := 0; i < 16; i++ {
		t := (px[i][0]-mean[0])*ax[0] + (px[i][1]-mean[1])*ax[1] + (px[i][2]-mean[2])*ax[2]
		if t < lo {
			lo, plo = t, px[i]
		}
		if t > hi {
			hi, phi = t, px[i]
		}
	}
	c0, c1 := q565(phi[0], phi[1], phi[2]), q565(plo[0], plo[1], plo[2])
	if c0 < c1 {
		c0, c1 = c1, c0
	}
	if c0 == c1 {
		return []byte{byte(c0 >> 8), byte(c0), byte(c1 >> 8), byte(c1), 0, 0, 0, 0}
	}
	r0, g0, b0 := c565(c0)
	r1, g1, b1 := c565(c1)
	pal := [4][3]float64{{float64(r0), float64(g0), float64(b0)}, {float64(r1), float64(g1), float64(b1)},
		{float64(2*r0+r1) / 3, float64(2*g0+g1) / 3, float64(2*b0+b1) / 3}, {float64(r0+2*r1) / 3, float64(g0+2*g1) / 3, float64(b0+2*b1) / 3}}
	res := []byte{byte(c0 >> 8), byte(c0), byte(c1 >> 8), byte(c1), 0, 0, 0, 0}
	for i := 0; i < 16; i++ {
		best, bi := 1e18, 0
		for k := 0; k < 4; k++ {
			d := 0.0
			for c := 0; c < 3; c++ {
				e := px[i][c] - pal[k][c]
				d += e * e
			}
			if d < best {
				best, bi = d, k
			}
		}
		res[4+i/4] |= byte(bi) << (6 - 2*uint(i%4))
	}
	return res
}
