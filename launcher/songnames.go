package main

import (
	"bytes"
	"os"
	"unicode/utf16"
)

// The 2026 Mix swaps the menu songs, so the names on the EA Trax playlist change with them.
// Each new name is no longer than the one it replaces; `\n` is stored as the two characters the game expects.
var mixSongNames = [][2]string{
	{`They Reminisce Over You (T.R.O.Y)\nPete Rock & CL Smooth`, `Wanna Be a Baller\nLil' Troy`},
	{`Not In My House (Vol. 2 Exclusive)\nNelly `, `Paid in Full\nEric B. & Rakim`},
	{`Choice is Yours\nBlack Sheep`, `Roc The Mic (Remix)\nNelly`},
	{`Chief Rocka\nLords of the Underground`, `Scenario\nA Tribe Called Quest`},
	{`Live on Stage (Remix)\nDilated Peoples`, `Ruff Ryders' Anthem\nDMX`},
	{`Ride Wit Me\nMC Lyte`, `What We Do\nFreeway`},
	{`Rock the Party\nBenzino`, `Ain't No Half-Steppin'`},
	{`React\nErick Sermon feat: Redman`, `Jump\nKris Kross`},
	{`Get Up\nNate Dogg`, `Flava in Ya Ear`},
}

// songSlot is s as it sits in the text file: UTF-16BE, ended and padded with zeros to hold n characters.
func songSlot(s string, n int) []byte {
	out := make([]byte, 2*(n+1))
	for i, u := range utf16.Encode([]rune(s)) {
		out[2*i], out[2*i+1] = byte(u>>8), byte(u)
	}
	return out
}

// renameSongs writes the 2026 Mix names into the playlist, or puts the game's own names back.
func renameSongs(f *os.File, fst map[string]isoFile, mix bool) {
	e, ok := fst["locale/xloc_fe.eus"]
	if !ok || e.size <= 0 || e.size > 4<<20 {
		return
	}
	b := make([]byte, e.size)
	if _, err := f.ReadAt(b, e.off); err != nil {
		return
	}
	for _, p := range mixSongNames {
		n := len(utf16.Encode([]rune(p[0])))
		if len(utf16.Encode([]rune(p[1]))) > n {
			continue
		}
		from, to := songSlot(p[0], n), songSlot(p[1], n)
		if !mix {
			from, to = to, from
		}
		for at := 0; ; {
			i := bytes.Index(b[at:], from)
			if i < 0 {
				break
			}
			at += i
			copy(b[at:], to)
			f.WriteAt(to, e.off+int64(at))
			at += len(to)
		}
	}
}
