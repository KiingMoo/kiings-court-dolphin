package main

import (
	"os"
	"math"
	"testing"
)

func TestCMPRRoundTrip(t *testing.T) {
	w, h := 64, 64
	img := make([]byte, w*h*3)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			o := (y*w + x) * 3
			img[o] = byte(x * 4)
			img[o+1] = byte(y * 4)
			img[o+2] = byte(128 + 60*math.Sin(float64(x+y)/6))
		}
	}
	d := encodeCMPR(img, w, h)
	if len(d) != w*h/2 {
		t.Fatalf("size %d", len(d))
	}
	back := decodeCMPR(d, w, h)
	var se float64
	for i := range img {
		e := float64(img[i]) - float64(back[i])
		se += e * e
	}
	psnr := 10 * math.Log10(255*255/(se/float64(len(img))))
	if psnr < 30 {
		t.Fatalf("psnr %.1f", psnr)
	}
}

func TestCMPRMatchesReference(t *testing.T) {
	raw, err := os.ReadFile("/tmp/shoe_raw.bin")
	ref, err2 := os.ReadFile("/tmp/shoe_py.rgb")
	if err != nil || err2 != nil {
		t.Skip("no reference texture")
	}
	got := decodeCMPR(raw, 128, 128)
	if string(got) != string(ref) {
		t.Fatal("decode differs from the reference decoder")
	}
}
