package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// statsServer keeps results, the win/loss leaderboard and Rep. Separate from onlineServer (room codes).
const statsServer = "https://kc-online.kiingmoo.workers.dev"

var (
	roleMu    sync.Mutex
	matchRole string // "home" for the host, "away" for whoever joins
	matchRoom string
)

// setRole: by default the host sits on the left (Away) and the player who joins on the right (Home). The result screen lets each player correct it.
func setRole(role, room string) {
	if tr := teamRole(); two() && tr != "" { // 2v2: the side follows the team, not host/joiner
		role = tr
	}
	roleMu.Lock()
	matchRole, matchRoom = role, room
	roleMu.Unlock()
	atomic.StoreInt32(&resultSent, 0)
}

func statsCall(method, path string, body any) ([]byte, int, error) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, statsServer+path, rd)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("content-type", "application/json")
	r, err := (&http.Client{Timeout: 8 * time.Second}).Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<16))
	return b, r.StatusCode, nil
}

func registerStats(mux *http.ServeMux) {
	// Which side this player is on, for the "You are HOME / AWAY" prompt.
	mux.HandleFunc("/api/online/role", func(w http.ResponseWriter, r *http.Request) {
		roleMu.Lock()
		defer roleMu.Unlock()
		jsonOutAny(w, map[string]string{"role": matchRole, "room": matchRoom})
	})
	// ?winner=home|away. Both players report; the server only counts it when they agree.
	// A player reports a problem (wrong winner, wrong score...). The admin sees it on the server's admin page.
	// The player confirms which side they really sat on (the host is not always Home): sets the role used for reports.
	mux.HandleFunc("/api/online/side", func(w http.ResponseWriter, r *http.Request) {
		side := r.URL.Query().Get("role")
		if side != "home" && side != "away" {
			http.Error(w, "bad side", 400)
			return
		}
		roleMu.Lock()
		room := matchRoom
		prev := atomic.LoadInt32(&resultSent)
		matchRole = side
		roleMu.Unlock()
		atomic.StoreInt32(&resultSent, prev) // switching side must not undo a report already sent
		logf("stats: player confirmed side %s (room %s)", side, room)
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("/api/online/ticket", func(w http.ResponseWriter, r *http.Request) {
		text := strings.TrimSpace(r.URL.Query().Get("text"))
		if text == "" {
			http.Error(w, "missing text", 400)
			return
		}
		b, code, err := statsCall("POST", "/ticket", map[string]any{"match": matchRoom, "player": playerID(), "name": r.URL.Query().Get("name"), "text": text})
		if err != nil || code != 200 {
			http.Error(w, "could not send: "+string(b), 502)
			return
		}
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("/api/online/report", func(w http.ResponseWriter, r *http.Request) {
		roleMu.Lock()
		role, room := matchRole, matchRoom
		roleMu.Unlock()
		win := r.URL.Query().Get("winner")
		if role == "" || room == "" || (win != "home" && win != "away") {
			w.Write([]byte("no:not in an online game"))
			return
		}
		atomic.StoreInt32(&resultSent, 1)
		if two() { // 2v2: the room server counts teams and teammates; each player reports the score from their own side (a = right/home score)
			a, _ := strconv.Atoi(r.URL.Query().Get("a"))
			bs, _ := strconv.Atoi(r.URL.Query().Get("b"))
			my, opp := a, bs
			if role == "away" {
				my, opp = bs, a
			}
			if (win == "home") != (a > bs) || a == bs { // score missing or contradicts the pick: use the pick
				my, opp = 21, 0
				if win != role {
					my, opp = 0, 21
				}
			}
			rb, _ := json.Marshal(map[string]any{"id": playerID(), "room": room, "my": my, "opp": opp})
			resp, err := (&http.Client{Timeout: 8 * time.Second}).Post(onlineServer+"/result", "application/json", bytes.NewReader(rb))
			if err != nil {
				w.Write([]byte("no:could not reach the server"))
				return
			}
			defer resp.Body.Close()
			out, _ := io.ReadAll(resp.Body)
			logf("stats: 2v2 result sent (my %d, opp %d): %s", my, opp, string(out))
			var o struct {
				Status string `json:"status"`
			}
			json.Unmarshal(out, &o)
			w.Header().Set("content-type", "application/json")
			if o.Status == "counted" {
				w.Write([]byte(`{"counted":true}`))
			} else if o.Status == "disputed" {
				w.Write([]byte(`{"disputed":true}`))
			} else {
				w.Write([]byte(`{"waiting":true}`))
			}
			return
		}
		b, _, err := statsCall("POST", "/report", map[string]string{"match": room, "player": playerID(), "name": r.URL.Query().Get("name"), "role": role, "winner": win, "a": r.URL.Query().Get("a"), "b": r.URL.Query().Get("b")})
		if err != nil {
			logf("stats: report: %v", err)
			w.Write([]byte("no:could not reach the server"))
			return
		}
		if strings.Contains(string(b), "waiting") {
			settleLater(room, role, win, r.URL.Query().Get("name"))
		}
		w.Header().Set("content-type", "application/json")
		w.Write(b)
	})
	mux.HandleFunc("/api/online/leaderboard", func(w http.ResponseWriter, r *http.Request) {
		b, _, err := statsCall("GET", "/leaderboard", nil)
		if err != nil {
			w.Write([]byte(`{"top":[]}`))
			return
		}
		w.Header().Set("content-type", "application/json")
		w.Write(b)
	})
	// Matchmaking: a host posts its room (?room=), a joiner asks for the closest waiting host (no room).
	mux.HandleFunc("/api/online/queue", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		region := q.Get("region")
		if region == "" {
			region = "us"
		}
		body := map[string]any{"player": playerID(), "region": region, "ping": 999}
		if p, err := strconv.Atoi(q.Get("ping")); err == nil {
			body["ping"] = p
		}
		if room := q.Get("room"); room != "" && roomRe.MatchString(room) {
			body["room"] = room
		}
		b, _, err := statsCall("POST", "/queue", body)
		if err != nil {
			w.Write([]byte(`{"none":true}`))
			return
		}
		w.Header().Set("content-type", "application/json")
		w.Write(b)
	})
	// Opens Dolphin itself (the KC engine) so any player can assign their controller: Config > Controllers. Their layout is kept.
	mux.HandleFunc("/api/online/controllers", func(w http.ResponseWriter, r *http.Request) {
		if atomic.LoadInt32(&engineLive) == 1 || atomic.LoadInt32(&dolphinUp) == 1 {
			jsonOutAny(w, map[string]any{"ok": false, "note": "A game is open. Use Options > Controller Settings in the game window."})
			return
		}
		exe := enginePath()
		if _, err := os.Stat(exe); err != nil {
			exe = privateDolphin()
		}
		if _, err := os.Stat(exe); err != nil {
			jsonOutAny(w, map[string]any{"ok": false, "note": "Dolphin is not installed yet. Start the game once first."})
			return
		}
		tuneDolphin()
		cmd := exec.Command(exe, "-u", filepath.Join(dolphinHome(), "User"))
		cmd.Dir = filepath.Dir(exe)
		if err := cmd.Start(); err != nil {
			jsonOutAny(w, map[string]any{"ok": false, "note": "Could not open Dolphin: " + err.Error()})
			return
		}
		go cmd.Wait()
		jsonOutAny(w, map[string]any{"ok": true, "note": "Dolphin is open. Go to Config > Controllers, set Port 1, then close it."})
	})
	mux.HandleFunc("/api/online/matchsize", func(w http.ResponseWriter, r *http.Request) {
		n := int32(1)
		if r.URL.Query().Get("n") == "2" {
			n = 2
		}
		atomic.StoreInt32(&matchSize, n)
		tr := ""
		if q := r.URL.Query().Get("team"); n == 2 && (q == "home" || q == "away") {
			tr = q
		}
		teamRoleV.Store(tr)
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("/api/online/isadmin", func(w http.ResponseWriter, r *http.Request) { // admin build: exe named *ADMIN*, or an admin.flag file beside it
		ok := false
		if self, e := os.Executable(); e == nil {
			if strings.Contains(strings.ToUpper(filepath.Base(self)), "ADMIN") {
				ok = true
			}
			if _, e := os.Stat(filepath.Join(filepath.Dir(self), "admin.flag")); e == nil {
				ok = true
			}
		}
		jsonOutAny(w, map[string]any{"admin": ok})
	})
	mux.HandleFunc("/api/online/ended", func(w http.ResponseWriter, r *http.Request) {
		endedMu.Lock()
		room, ff := endedRoom, forfeitOutcome
		endedMu.Unlock()
		jsonOutAny(w, map[string]string{"room": room, "forfeit": ff})
	})
	mux.HandleFunc("/api/online/me", func(w http.ResponseWriter, r *http.Request) {
		b, _, err := statsCall("GET", "/player?id="+url.QueryEscape(playerID()), nil)
		if err != nil {
			w.Write([]byte(`{"w":0,"l":0,"rep":0}`))
			return
		}
		w.Header().Set("content-type", "application/json")
		w.Write(b)
	})
}

// matchGuard enforces "no quitting": once a game is really being played, closing the game (Escape, Quit,
// closing the window) before the final score counts as a forfeit, so the quitter takes the loss and the
// other player the win. It only counts when the live score was still running moments before the game closed.
// resultSent is set once this player has reported the result, so closing the game afterwards is never a forfeit.
var resultSent int32

// matchSize is 1 for a 1v1 match and 2 for 2v2 (four players). The page sets it when a match is found.
var matchSize int32 = 1

var teamRoleV atomic.Value // "home" or "away" for this player's team in a 2v2 match

func teamRole() string {
	if v, ok := teamRoleV.Load().(string); ok {
		return v
	}
	return ""
}

func two() bool { return atomic.LoadInt32(&matchSize) == 2 }

var endedMu sync.Mutex
var endedRoom string
var forfeitOutcome string // "win" or "loss" when the game ended early (someone left under 21), else ""

func setForfeit(v string) { endedMu.Lock(); forfeitOutcome = v; endedMu.Unlock() }

// rivalLeft asks the server whether the other player already left this match.
func rivalLeft(room, role string) bool {
	b, _, err := statsCall("GET", "/matchinfo?match="+url.QueryEscape(room), nil)
	if err != nil {
		return false
	}
	var m struct {
		Left string `json:"left"`
	}
	if json.Unmarshal(b, &m) != nil {
		return false
	}
	return m.Left != "" && m.Left != role
}

// claimStayWin: the rival left before 21, so this player takes the win right away and the game is closed.
func claimStayWin(room, role string) {
	b, _, err := statsCall("POST", "/report", map[string]any{"match": room, "player": playerID(), "role": role, "left": true})
	logf("stats: rival left before the final score, win counted for the player who stayed: %s %v", string(b), err)
	atomic.StoreInt32(&resultSent, 1)
	setForfeit("win")
	go func() {
		time.Sleep(4 * time.Second)
		if dolphinCmd != nil && dolphinCmd.Process != nil {
			dolphinCmd.Process.Kill()
		}
	}()
}

// matchGuard enforces "no quitting" (see above). It also records that the game closed after being played, so the
// launcher can ask both players who won even when the game's final score could not be read.
func matchGuard() {
	played, final, autoSent := false, false, false
	var lastLive time.Time
	setForfeit("")
	for i := 0; i < 3*3600; i++ {
		time.Sleep(time.Second)
		n, s := engineNet(), engineScore()
		if n.Phase == "starting" || n.Phase == "playing" {
			played = true
		}
		if n.Phase == "ended" || (s.OK && s.Final) || atomic.LoadInt32(&resultSent) == 1 {
			final = true
		}
		if s.OK && !s.Final {
			lastLive = time.Now()
		}
		// The game read its own final score. Close the game shortly after, and send the report ourselves only if the player
		// has not confirmed it on the result screen (side check) a few seconds later. A is the host's... the right side (Home).
		if s.OK && s.Final && !autoSent && !two() {
			autoSent = true
			a, b := s.A, s.B
			go func() { // let the final menu show, then close like a game that ends by itself
				time.Sleep(8 * time.Second)
				if dolphinCmd != nil && dolphinCmd.Process != nil {
					dolphinCmd.Process.Kill()
				}
			}()
			go func() {
				time.Sleep(14 * time.Second)
				if atomic.LoadInt32(&resultSent) != 0 {
					return
				}
				roleMu.Lock()
				role, room := matchRole, matchRoom
				roleMu.Unlock()
				if role == "" || room == "" {
					return
				}
				win := "away"
				if a > b {
					win = "home"
				}
				atomic.StoreInt32(&resultSent, 1)
				bb, _, err := statsCall("POST", "/report", map[string]string{"match": room, "player": playerID(), "role": role, "winner": win, "a": strconv.Itoa(a), "b": strconv.Itoa(b)})
				logf("stats: auto-reported the final score %d-%d (winner %s, role %s): %s %v", a, b, win, role, string(bb), err)
				if strings.Contains(string(bb), "waiting") {
					settleLater(room, role, win, "")
				}
			}()
		}
		if i%3 == 0 && !two() && played && !final && atomic.LoadInt32(&resultSent) == 0 && !(s.OK && s.Final) {
			roleMu.Lock()
			role, room := matchRole, matchRoom
			roleMu.Unlock()
			if role != "" && room != "" && rivalLeft(room, role) {
				claimStayWin(room, role)
			}
		}
		if atomic.LoadInt32(&dolphinUp) == 0 && played {
			roleMu.Lock()
			role, room := matchRole, matchRoom
			roleMu.Unlock()
			endedMu.Lock()
			endedRoom = room
			endedMu.Unlock()
			go func() { raiseUI(); time.Sleep(1500 * time.Millisecond); raiseUI() }() // back to the app, not the desktop/Finder
			if !two() && !final && role != "" && room != "" && atomic.LoadInt32(&resultSent) == 0 && time.Since(lastLive) < 10*time.Second {
				for k := 0; k < 6; k++ { // did the rival leave first? then this player stayed and wins
					if rivalLeft(room, role) {
						claimStayWin(room, role)
						return
					}
					time.Sleep(time.Second)
				}
				setForfeit("loss")
				b, _, err := statsCall("POST", "/report", map[string]any{"match": room, "player": playerID(), "role": role, "left": true})
				logf("stats: game closed before the final score, reported as a forfeit: %s %v", string(b), err)
			} else {
				logf("stats: game closed (final=%v role=%q), no forfeit", final, role)
			}
			return
		}
		if atomic.LoadInt32(&engineLive) == 0 && !played {
			return
		}
	}
}

// settleLater: if the other player never confirms, ask the server to count this player's own result after 100 s.
func settleLater(room, role, win, name string) {
	go func() {
		time.Sleep(100 * time.Second)
		b, _, err := statsCall("POST", "/report", map[string]any{"match": room, "player": playerID(), "name": name, "role": role, "winner": win, "final": true})
		logf("stats: settle after waiting for the opponent: %s %v", string(b), err)
	}()
}
