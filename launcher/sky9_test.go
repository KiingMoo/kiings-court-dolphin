package main

import "testing"

func TestNineSkies(t *testing.T) {
	all, err := skyArt()
	if err != nil || len(all) != 9*(4*skySide+skyUp) {
		t.Fatalf("sky art: %v %d", err, len(all))
	}
	if skyChoice("desert", "center", 0) != 6 || skyChoice("original", "center", 0) != -1 || skyChoice("morning", "x", 3) != 0 || skyChoice("variety", "x", 10) != 6 || skyChoice("", "x", 7) != 0 || skyChoice("mixed", "mosswd", 0) != -1 || skyChoice("mixed", "center", 0) != 0 {
		t.Fatal("sky choice")
	}
}
