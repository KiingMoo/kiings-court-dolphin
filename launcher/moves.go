package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// Move Studio: the default dunk and trick for each button combo. The game keeps them as two small lists of move
// ids (11 slots each, slot 0 = all four turbos, 1-4 = three turbos, 5-10 = two turbos). Defaults are Javon's PS2 picks.
// The last dunk slot (RB+RT) is Jam City, a bigger dunk than that slot normally holds.
var defDunks = []int{51, bonafideDunk, 36, 38, 33, jetStream, jordanDunk, dunkalicious, doctorDunk, niqueDunk, jamCity}
var defTricks = []int{89, biggieTrick, 76, headBangerTrick, 87, 54, 56, 63, 59, 58, 65}

// LB+LT+RB (L1+L2+R1) = Biggie Little's trick, LB+RB+RT (L1+R1+R2) = Head Banger.
const biggieTrick, headBangerTrick = 78, 77

const jamCity = 28

// bonafideDunk is Bonafide's own signature dunk (the game's move named after him), on LB+LT+RB.
const bonafideDunk = 39

// Signature dunks on the two-button combos: LB+RB = Jordan, LT+RB (R1+L2) = The Doctor (Dr. J), LT+RT (L2+R2) = Nique.
const jordanDunk, doctorDunk, niqueDunk = 44, 43, 47

// The two plain two-turbo dunks: LB+LT is Jet Stream, LB+RT is the higher-level Dunkalicious.
const jetStream, mammaJamma, dunkalicious = 24, 27, 30

const dunkTable, trickTable = 0x042A5A7C, 0x042A5A94

type moveEntry struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Cat   int    `json:"cat"`
	Lvl   int    `json:"lvl"`
	Gated bool   `json:"gated"`
}

func moveCatalog() []moveEntry {
	b, err := assetFS.ReadFile("assets/moves_catalog.json")
	if err != nil {
		return nil
	}
	var m []moveEntry
	json.Unmarshal(b, &m)
	return m
}

func slotLevel(i int) int {
	switch {
	case i == 0:
		return 4
	case i <= 4:
		return 3
	}
	return 2
}

// validMoves keeps only picks that fit their slot (right kind, right tier, not card-gated); anything else falls back to the default.
func validMoves(pick, def []int, cat int) []int {
	cs := map[int]moveEntry{}
	for _, m := range moveCatalog() {
		cs[m.ID] = m
	}
	out := make([]int, 11)
	for i := range out {
		out[i] = def[i]
		if i < len(pick) {
			if m, ok := cs[pick[i]]; ok && m.Cat == cat && m.Lvl == slotLevel(i) && !m.Gated {
				out[i] = pick[i]
			}
		}
	}
	return out
}

// moveLines is the Gecko text for the two id lists, in the same layout the game patch already uses.
func moveLines(d, t []int) map[uint32]string {
	m := map[uint32]string{}
	put := func(base uint32, ids []int) {
		w := make([]int, 12)
		copy(w, ids)
		for k := 0; k < 6; k++ {
			m[base+uint32(k*4)] = fmt.Sprintf("%08X %04X%04X", base+uint32(k*4), uint16(w[2*k]), uint16(w[2*k+1]))
		}
	}
	put(dunkTable, d)
	put(trickTable, t)
	return m
}

// applyMovesToIni swaps the picked ids into the game ini text.
func applyMovesToIni(s string, pk offlinePicks) string {
	d := validMoves(pk.Dunks, defDunks, 1)
	t := validMoves(pk.Tricks, defTricks, 2)
	want := moveLines(d, t)
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		f := strings.Fields(l)
		if len(f) == 2 && len(f[0]) == 8 {
			var a uint32
			if _, err := fmt.Sscanf(f[0], "%08X", &a); err == nil {
				if r, ok := want[a]; ok {
					lines[i] = r
				}
			}
		}
	}
	s = strings.Join(lines, "\n")
	return s
}

func movesHandler(w http.ResponseWriter, r *http.Request) {
	p := loadPicks()
	if r.Method == "POST" {
		var in struct {
			Dunks  []int `json:"dunks"`
			Tricks []int `json:"tricks"`
			Reset  bool  `json:"reset"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&in) != nil {
			http.Error(w, "bad", 400)
			return
		}
		if in.Reset {
			p.Dunks, p.Tricks = nil, nil
		} else {
			p.Dunks = validMoves(in.Dunks, defDunks, 1)
			p.Tricks = validMoves(in.Tricks, defTricks, 2)
		}
		savePicks(p)
	}
	jsonOut(w, map[string]any{
		"catalog": moveCatalog(),
		"dunks":   validMoves(p.Dunks, defDunks, 1),
		"tricks":  validMoves(p.Tricks, defTricks, 2),
		"defD":    defDunks, "defT": defTricks,
	})
}
