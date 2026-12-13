package main

import (
	"strings"
	"testing"
)

// The four shot button pairs and the Jam City dunk must be in the game codes the launcher writes.
func TestShotPicksAndJamCity(t *testing.T) {
	s := string(gameIni(false))
	for _, want := range []string{
		"042C55F8 00028000", "042C5834 00000004", // LT+RT Chainlink
		"042C5600 00014000", "042C5838 00000001", // LB+RB Rainbow
		"042C5608 00030000", "042C583C 00000001", // RB+RT Rainbow
		"042C5610 0000C000", "042C5840 00000008", // LB+LT Whitewater
		"042A5A90 001C", // RB+RT Jam City
	} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q", want)
		}
	}
	if d := validMoves(nil, defDunks, 1); d[10] != jamCity {
		t.Fatalf("RB+RT dunk = %d", d[10])
	}
}
