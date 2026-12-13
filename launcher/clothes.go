package main

import "os"

// applyClothes puts the PS2 Be a Legend wardrobe (shoes, shorts, pants, jerseys, socks) into the game copy.
// Same record layout as assets/hair.bin, one file per art archive.
func applyClothes(f *os.File, fst map[string]isoFile) error {
	if err := applyPatchFile(f, fst, "xf/xf000001", "assets/clothes_1.bin"); err != nil {
		return err
	}
	return applyPatchFile(f, fst, "xf/xf000002", "assets/clothes_2.bin")
}
