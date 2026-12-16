package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// joinState is what the joining player sees on screen. The whole join happens here in the app, not
// in the browser page, so no step can fail quietly and every step lands in the problem log.
type joinState struct {
	mu   sync.Mutex
	step string
	done bool
	ok   bool
	note string
	gen  int32
}

var jst joinState

func (s *joinState) set(step string, done, ok bool, note string) {
	s.mu.Lock()
	s.step, s.done, s.ok, s.note = step, done, ok, note
	s.mu.Unlock()
	logf("join: %s %s", step, note)
}

func (s *joinState) snapshot() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return map[string]any{"step": s.step, "done": s.done, "ok": s.ok, "note": s.note}
}

// roomCode asks the online server for the host's session code for this match. It also reports what
// the server said, so the problem log shows whether the code was missing, malformed or the server old.
func roomCode(room string) (string, string) {
	cl := &http.Client{Timeout: 6 * time.Second}
	r, err := cl.Get(onlineServer + "/room?room=" + room)
	if err != nil {
		return "", "server unreachable: " + err.Error()
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<16))
	var v struct {
		Code string `json:"code"`
		V    int    `json:"v"`
	}
	json.Unmarshal(b, &v)
	if hostCodeRe.MatchString(v.Code) {
		return strings.ToLower(v.Code), "ok"
	}
	note := "http " + r.Status + " no code yet"
	if v.V < 2 {
		note += " (SERVER IS OLD: run Deploy.bat)"
	}
	return "", note
}

// autoJoin opens Dolphin straight away (so the host's setup time is not wasted), then keeps looking for
// the host for up to 5 minutes by BOTH routes: the session code from the server, and Dolphin's own
// session list. The joining player does not touch the mouse or keyboard at any point.
func autoJoin(room string) {
	mine := atomic.AddInt32(&jst.gen, 1) // a newer attempt always wins over an older one
	live := func() bool { return atomic.LoadInt32(&jst.gen) == mine }

	exe := privateDolphin()
	if _, err := os.Stat(exe); err != nil {
		jst.set("", true, false, "Dolphin is missing from this install. Run the installer again.")
		return
	}
	dir := dolphinHome()
	ini := dolphinIni()
	setIni(ini, "NetPlay", "TraversalChoice", "traversal")
	if l := loadLast(); l != nil {
		writeGameIniStd(dir, true) // online: everything unlocked for every player, so all games match
	}
	if dolphinCmd != nil && dolphinCmd.Process != nil && atomic.LoadInt32(&dolphinUp) == 1 {
		dolphinCmd.Process.Kill()
	}
	killOldDolphins()
	if l := loadLast(); l != nil {
		applyOnlinePicks(l.Patched) // same standard game data as the host, so the match cannot desync at frame 0
		setCurRoom(room)
		go postFingerprint()
	}
	if engineRequired() {
		jst.set("Getting the game engine ready...", false, false, "")
		if !engineWait(10 * time.Minute) {
			jst.set("", true, false, "The game engine is not ready: "+engineNote)
			return
		}
		autoJoinEngine(room, mine, live)
		return
	}
	atomic.StoreInt32(&engineLive, 0)
	jst.set("Opening Dolphin...", false, false, "")
	cmd := dolphinCommand()
	if err := cmd.Start(); err != nil {
		jst.set("", true, false, "Dolphin would not start: "+err.Error())
		return
	}
	watchDolphin(cmd)
	pid := cmd.Process.Pid
	time.Sleep(3 * time.Second)

	win := func() { jst.set("You are in. Waiting for the host to start the game...", true, true, "") }
	why := ""
	tried := ""
	lastList := time.Time{}
	start := time.Now()
	for time.Since(start) < 300*time.Second {
		if !live() {
			return
		}
		code, note := roomCode(room)
		secs := int(time.Since(start).Seconds())
		if code == "" {
			jst.set("Waiting for the host to be ready... ("+itoa(secs)+"s)", false, false, "")
			logf("join: /room says: %s", note)
			why = "code: " + note
			// While the code is missing, look in Dolphin's session list every 25 s.
			if secs >= 12 && time.Since(lastList) > 25*time.Second {
				lastList = time.Now()
				jst.set("Looking for the host in Dolphin's session list...", false, false, "")
				ok, w2 := joinByName(pid, sessionName(room))
				if ok {
					win()
					return
				}
				why += " | list: " + strings.TrimPrefix(w2, "fail:")
			}
			time.Sleep(2 * time.Second)
			continue
		}
		if code == tried {
			time.Sleep(2 * time.Second)
			continue
		}
		tried = code
		logf("join: got host code %s after %ds", code, secs)
		setIni(ini, "NetPlay", "HostCode", code)
		jst.set("Joining the host's session...", false, false, "")
		ok, w1 := joinNetplay(pid, code, onlineServer, room)
		if ok {
			win()
			go uploadLog("join ok")
			return
		}
		why = "code " + code + ": " + strings.TrimPrefix(w1, "fail:")
		// The code may be stale or the host may have restarted; fall through to the list, then poll again.
		if ok2, w2 := joinByName(pid, sessionName(room)); ok2 {
			win()
			go uploadLog("join ok")
			return
		} else {
			why += " | list: " + strings.TrimPrefix(w2, "fail:")
		}
		tried = "" // allow a retry with the same code if the host is still there
		time.Sleep(3 * time.Second)
	}
	if !live() {
		return
	}
	if strings.HasPrefix(why, "code: ") {
		why = "The host's session code never arrived (" + strings.TrimPrefix(why, "code: ") + "). Ask them to press Find match again."
	}
	jst.set("", true, false, why)
	go uploadLog("join failed")
}

// sessionName is the name the host publishes under and the joiner looks for. Both sides work it out
// from the match id, so nothing has to be passed between them for this to line up.
func sessionName(room string) string { return "KC-" + room }

// autoJoinEngine is the no-clicking join: wait for the host's code from the server, then start the engine
// Dolphin with that code and let it connect and start the game by itself.
func autoJoinEngine(room string, mine int32, live func() bool) {
	start := time.Now()
	for time.Since(start) < 300*time.Second {
		if !live() {
			return
		}
		code, note := roomCode(room)
		jst.set("Connecting to your opponent...", false, false, "")
		if code == "" {
			logf("join(engine): /room says: %s", note)
			time.Sleep(2 * time.Second)
			continue
		}
		logf("join(engine): got host code %s after %ds", code, int(time.Since(start).Seconds()))
		kv := []string{"KC_NETPLAY=join", "KC_HOST_CODE=" + code, "KC_NICK=" + engineNick()}
		if lan := hostLAN(room); lan != "" {
			logf("join(engine): host is on the same network at %s, connecting directly", lan)
			kv = append(kv, "KC_HOST_ADDR="+lan)
		}
		cmd, err := engineStart(kv...)
		if err != nil {
			jst.set("", true, false, "Could not start the game engine: "+err.Error())
			return
		}
		setRole("home", room) // the joiner usually sits on the right (Home); the result screen lets the player correct it
		go joinWatchdog(room, live, cmd)
		jst.set("Connecting to your opponent... (match code "+code+")", true, true, "")
		go uploadLog("join(engine) started")
		return
	}
	if live() {
		jst.set("", true, false, "Your opponent never became ready. Press Find match again.")
	}
}

// joinWatchdog: the first start of the engine can fail to reach the host ("Failed to connect to server: Could not
// communicate with host"), mostly on a Mac while the system is still checking a freshly started app; the next
// start works. The engine only tries to join once, so if the connection is not up 35 s after the engine started
// (and no game has begun), close it and start it again, up to 3 more times, so the player never has to.
func joinWatchdog(room string, live func() bool, cmd *exec.Cmd) {
	for attempt := 1; attempt <= 3; attempt++ {
		deadline := time.Now().Add(35 * time.Second)
		for time.Now().Before(deadline) {
			time.Sleep(time.Second)
			if !live() {
				return
			}
			if n := engineNet(); n.Live || n.Phase != "" {
				return // connected, or the game is already under way
			}
		}
		if !live() {
			return
		}
		logf("join(engine): not connected after 35 s, restarting the engine (retry %d of 3)", attempt)
		jst.set("Connecting to your opponent... (retrying)", false, false, "")
		if cmd != nil && cmd.Process != nil {
			cmd.Process.Kill()
		}
		time.Sleep(3 * time.Second) // let the old engine's watchers finish before starting another
		code, _ := roomCode(room)
		if code == "" {
			continue
		}
		kv := []string{"KC_NETPLAY=join", "KC_HOST_CODE=" + code, "KC_NICK=" + engineNick()}
		if lan := hostLAN(room); lan != "" {
			kv = append(kv, "KC_HOST_ADDR="+lan)
		}
		c, err := engineStart(kv...)
		if err != nil {
			logf("join(engine): restart failed: %v", err)
			return
		}
		cmd = c
		setRole("home", room)
		jst.set("Connecting to your opponent... (match code "+code+")", true, true, "")
	}
}
