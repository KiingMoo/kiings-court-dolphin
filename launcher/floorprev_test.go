package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
)

func TestFloorPreview(t *testing.T) {
	if os.Getenv("FLOORPREV") == "" {
		t.Skip()
	}
	for _, c := range courtDefs {
		base, err := courtFloor(c.Key)
		if err != nil {
			t.Fatal(err)
		}
		w, h := 512, 256
		if len(base) != w*h/2 {
			w, h = 256, 256
		}
		rgb := decodeCMPR(base, w, h)
		pick, ok := courtStandard[c.Key]
		if c.Key == "mosswd" {
			pick, ok = midnightCourt, true
		}
		std := true
		if ok {
			fr, fg, fb, _ := hexRGB(pick.F)
			lr, lg, lb, _ := hexRGB(pick.L)
			rgb = recolorCourt(rgb, w, h, c, [3]float64{fr, fg, fb}, [3]float64{lr, lg, lb})
		}
		rgb = ombreFloor(rgb, w, h, c.Key, std)
		im := image.NewRGBA(image.Rect(0, 0, w, h))
		for i := 0; i < w*h; i++ {
			im.Set(i%w, i/w, color.RGBA{rgb[i*3], rgb[i*3+1], rgb[i*3+2], 255})
		}
		f, _ := os.Create("/tmp/floor_" + c.Key + ".png")
		png.Encode(f, im)
		f.Close()
	}
}
