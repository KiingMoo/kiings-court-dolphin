package main

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// liveScore is the score read from the game's memory by the engine (the ".score" status file).
// Host/guest mapping to teams is NOT verified yet, so A/B are reported as the engine saw them.
type liveScore struct {
	OK    bool `json:"ok"`
	A     int  `json:"a"`
	B     int  `json:"b"`
	Final bool `json:"final"` // one side has reached 21 and the other has not
}

// parseScore reads "a=<n> b=<n> addr=<n>" (or "none").
func parseScore(s string) liveScore {
	var ls liveScore
	s = strings.TrimSpace(s)
	if s == "" || s == "none" {
		return ls
	}
	got := 0
	for _, f := range strings.Fields(s) {
		k, v, ok := strings.Cut(f, "=")
		if !ok {
			continue
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 200 {
			continue
		}
		switch k {
		case "a":
			ls.A = n
			got++
		case "b":
			ls.B = n
			got++
		}
	}
	ls.OK = got == 2
	ls.Final = ls.OK && ((ls.A >= 21 && ls.B < 21) || (ls.B >= 21 && ls.A < 21))
	return ls
}

var lastScoreLog string

// engineScore returns the freshest score (the engine writes it twice a second while a game runs).
func engineScore() liveScore {
	p := engineStatusFile() + ".score"
	fi, err := os.Stat(p)
	if err != nil || time.Since(fi.ModTime()) > 5*time.Second || !engineActive() {
		return liveScore{}
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return liveScore{}
	}
	ls := parseScore(string(b))
	if ls.OK {
		// Log every change so the first real game shows how the numbers map to players.
		k := strconv.Itoa(ls.A) + "-" + strconv.Itoa(ls.B)
		if k != lastScoreLog {
			lastScoreLog = k
			logf("score: a=%d b=%d final=%v", ls.A, ls.B, ls.Final)
		}
	}
	return ls
}
