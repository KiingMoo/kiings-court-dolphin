package main

import (
	"encoding/binary"
	"os"
)

// Street 1 Legends and Dream Team: two extra teams placed before Team Lunatics in the team list.
// database/xdbteam.adf keeps 49 teams as 22-byte records (11 big-endian 16-bit words) from byte 30: words 0-2 are name
// string offsets, words 3-8 are player record numbers (0xFFFF = empty), word 9 a group, word 10 the next team in the menu.
// Adding two teams grows the record list by 44 bytes, so the string table is rebuilt without duplicate strings to stay
// inside the file's original size. The player records themselves (names, sizes, ratings) come from courts.kcp.

const (
	teamHead  = 30
	teamRec   = 22
	teamEmpty = 0xFFFF
	teamAfter = 46
)

// Street 1 Legends and Dream Team take over the Team Whitewater (44) and Team Osmosis (45) slots, which are already in
// the game's team list. Names are rewritten by rebuilding the string table (no duplicates) inside its original size.
// s1group is the group number of Team Lunatics, the only Street Legends team that the Choose Team grid shows; the
// Whitewater/Osmosis group (42) is not listed there, so the two renamed teams join the Lunatics group.
const s1group = 43

type s1team struct {
	idx            int
	name, city, sh string
	players        []uint16
}

var s1teams = []s1team{
	{44, "Street 1 Legends", "Street 1", "Legends", []uint16{192, 189, 200, 208, 146}}, // Takashi, Biggs, DJ, Drake, Bonafide
	{45, "Dream Team", "Dream", "Team", []uint16{214, 210, 194, 206, 216}},             // Alien, Magma, Yeti, Tiny, Skip
}

func cstr(b []byte, at int) string {
	e := at
	for e < len(b) && b[e] != 0 {
		e++
	}
	return string(b[at:e])
}

func addStreet1Teams(b []byte) ([]byte, bool) {
	if len(b) < teamHead+teamRec*49 || binary.BigEndian.Uint32(b[0:]) != 11 || binary.BigEndian.Uint32(b[4:]) != 49 {
		return b, false
	}
	base := int(binary.BigEndian.Uint32(b[8:]))
	if base != int(binary.BigEndian.Uint32(b[12:])) || base != int(binary.BigEndian.Uint32(b[16:])) || base >= len(b) {
		return b, false
	}
	// current strings per team (offset words 0-2)
	str := make([][3]string, 49)
	for t := 0; t < 49; t++ {
		o := teamHead + teamRec*t
		for k := 0; k < 3; k++ {
			str[t][k] = cstr(b, base+int(binary.BigEndian.Uint16(b[o+2*k:])))
		}
	}
	done := true
	for _, t := range s1teams {
		o := teamHead + teamRec*t.idx
		if binary.BigEndian.Uint16(b[o+18:]) != s1group {
			done = false
		}
		if str[t.idx] != [3]string{t.name, t.city, t.sh} {
			done = false
		}
		for k, p := range t.players {
			if binary.BigEndian.Uint16(b[o+6+2*k:]) != p {
				done = false
			}
		}
	}
	if done {
		return b, false
	}
	out := append([]byte(nil), b...)
	for _, t := range s1teams {
		str[t.idx] = [3]string{t.name, t.city, t.sh}
		o := teamHead + teamRec*t.idx
		binary.BigEndian.PutUint16(out[o+18:], s1group)
		for k := 0; k < 6; k++ {
			v := uint16(teamEmpty)
			if k < len(t.players) {
				v = t.players[k]
			}
			binary.BigEndian.PutUint16(out[o+6+2*k:], v)
		}
	}
	// rebuild string table
	pos := map[string]int{}
	var tbl []byte
	for t := 0; t < 49; t++ {
		o := teamHead + teamRec*t
		for k := 0; k < 3; k++ {
			s := str[t][k]
			at, ok := pos[s]
			if !ok {
				at = len(tbl)
				pos[s] = at
				tbl = append(tbl, s...)
				tbl = append(tbl, 0)
			}
			binary.BigEndian.PutUint16(out[o+2*k:], uint16(at))
		}
	}
	if base+len(tbl) > len(out) {
		return b, false // would not fit: leave the file alone
	}
	for i := base; i < len(out); i++ {
		out[i] = 0
	}
	copy(out[base:], tbl)
	return out, true
}

// applyStreet1Teams renames Team Whitewater / Team Osmosis to Street 1 Legends / Dream Team. Safe to run again.
func applyStreet1Teams(f *os.File, fst map[string]isoFile) error {
	fl, ok := fst["database/xdbteam.adf"]
	if !ok {
		return nil
	}
	buf := make([]byte, fl.size)
	if _, err := f.ReadAt(buf, fl.off); err != nil {
		return err
	}
	out, changed := addStreet1Teams(buf)
	logf("street 1 teams: team file %d bytes at %d, header %d/%d, changed=%v", fl.size, fl.off, binary.BigEndian.Uint32(buf[0:]), binary.BigEndian.Uint32(buf[4:]), changed)
	if !changed {
		return nil
	}
	if _, err := f.WriteAt(out, fl.off); err != nil {
		return err
	}
	chk := make([]byte, fl.size)
	if _, err := f.ReadAt(chk, fl.off); err == nil {
		base := int(binary.BigEndian.Uint32(chk[8:]))
		for _, t := range s1teams {
			o := teamHead + teamRec*t.idx
			logf("street 1 teams: team %d now %q, group %d, players %d", t.idx, cstr(chk, base+int(binary.BigEndian.Uint16(chk[o:]))), binary.BigEndian.Uint16(chk[o+18:]), binary.BigEndian.Uint16(chk[o+6:]))
		}
	}
	return nil
}
