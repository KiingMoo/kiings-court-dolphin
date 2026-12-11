package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// Move Studio: the default dunk and trick for each button combo. The game keeps them as two small lists of move
// ids (11 slots each, slot 0 = all four turbos, 1-4 = three turbos, 5-10 = two turbos). Defaults are Javon's PS2 picks.
var defDunks = []int{51, 35, 36, 38, 33, 24, 11, 22, 19, 10, 25}
var defTricks = []int{89, 77, 76, 88, 87, 54, 56, 63, 59, 58, 67}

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
	if pk.CpuMax {
		if b, err := assetFS.ReadFile("assets/cpumax.txt"); err == nil {
			s = strings.Replace(s, "[Gecko_Enabled]", "$Kiing's Court GC - CPU max (experimental)\n"+strings.TrimSpace(string(b))+"\n[Gecko_Enabled]", 1)
			s = strings.TrimRight(s, "\r\n") + "\n$Kiing's Court GC - CPU max (experimental)\n"
		}
	}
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

// cpuMaxHandler: opt-in experimental CPU boost. Raises the Hard and Legend columns of the game's per-difficulty AI tables to the top value.
func cpuMaxHandler(w http.ResponseWriter, r *http.Request) {
	p := loadPicks()
	if r.Method == "POST" {
		p.CpuMax = r.URL.Query().Get("on") == "1"
		savePicks(p)
	}
	jsonOut(w, map[string]any{"on": p.CpuMax})
}
