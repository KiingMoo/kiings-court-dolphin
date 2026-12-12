package main

// Online play helpers. Matchmaking talks to the Kiing's Court Online server straight from the UI;
// the engine only supplies a stable player id and clipboard access (Dolphin's NetPlay host code travels by clipboard).

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const onlineServer = "https://kiings-court-online.kiingmoo.workers.dev"

var roomRe = regexp.MustCompile(`^[0-9a-zA-Z_-]{1,64}$`)
var hostCodeRe = regexp.MustCompile(`^[0-9a-zA-Z]{8}$`)

func playerID() string {
	p := filepath.Join(dataDir(), "player_id")
	if b, err := os.ReadFile(p); err == nil && len(b) >= 16 {
		return strings.TrimSpace(string(b))
	}
	b := make([]byte, 12)
	rand.Read(b)
	id := hex.EncodeToString(b)
	os.WriteFile(p, []byte(id), 0o644)
	return id
}

func readClip() string {
	out, err := hidden("powershell", "-NoProfile", "-Command", "Get-Clipboard").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func writeClip(t string) {
	if !hostCodeRe.MatchString(t) {
		return
	}
	hidden("powershell", "-NoProfile", "-Command", "Set-Clipboard -Value '"+t+"'").Run()
}

var dolphinUp int32
var dolphinCmd *exec.Cmd

func watchDolphin(cmd *exec.Cmd) {
	dolphinCmd = cmd
	atomic.StoreInt32(&dolphinUp, 1)
	go func() { cmd.Wait(); atomic.StoreInt32(&dolphinUp, 0) }()
}

func jsonOutAny(w http.ResponseWriter, v any) {
	w.Header().Set("content-type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func registerOnline(mux *http.ServeMux) {
	registerStats(mux)
	mux.HandleFunc("/api/online/update", func(w http.ResponseWriter, r *http.Request) {
		url, sha := r.URL.Query().Get("url"), r.URL.Query().Get("sha")
		newExe, err := fetchNewApp(url, sha)
		if err != nil {
			logf("update failed: %v", err)
			jsonOutAny(w, map[string]any{"ok": false, "note": err.Error()})
			return
		}
		if err := swapAppAndRestart(newExe); err != nil {
			jsonOutAny(w, map[string]any{"ok": false, "note": "Could not install the update: " + err.Error()})
			return
		}
		jsonOutAny(w, map[string]any{"ok": true})
	})
	mux.HandleFunc("/api/online/prephost", func(w http.ResponseWriter, r *http.Request) {
		room := r.URL.Query().Get("room")
		setCurRoom(room)
		ini := dolphinIni()
		setIni(ini, "NetPlay", "TraversalChoice", "traversal")
		if roomRe.MatchString(room) {
			setIni(ini, "NetPlay", "UseIndex", "True")
			setIni(ini, "NetPlay", "IndexName", sessionName(room))
			setIni(ini, "NetPlay", "IndexRegion", "NA")
			logf("host: publishing session as %s", sessionName(room))
		}
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("/api/online/autojoin", func(w http.ResponseWriter, r *http.Request) {
		room := r.URL.Query().Get("room")
		if !roomRe.MatchString(room) {
			w.Write([]byte("no:bad room"))
			return
		}
		go autoJoin(room)
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("/api/online/go", func(w http.ResponseWriter, r *http.Request) {
		engineGo()
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("/api/online/netstat", func(w http.ResponseWriter, r *http.Request) {
		jsonOutAny(w, engineNet())
	})
	mux.HandleFunc("/api/online/score", func(w http.ResponseWriter, r *http.Request) {
		jsonOutAny(w, engineScore())
	})
	mux.HandleFunc("/api/online/joinstatus", func(w http.ResponseWriter, r *http.Request) {
		s := jst.snapshot()
		// "joined" must mean really connected to the host: the engine writes its link status only once it is in the session.
		if engineActive() {
			n := engineNet()
			s["connected"] = n.Live || n.Phase != ""
		}
		jsonOutAny(w, s)
	})
	mux.HandleFunc("/api/online/prep", func(w http.ResponseWriter, r *http.Request) {
		code := r.URL.Query().Get("code")
		ini := dolphinIni()
		setIni(ini, "NetPlay", "TraversalChoice", "traversal")
		if hostCodeRe.MatchString(code) {
			setIni(ini, "NetPlay", "HostCode", strings.ToLower(code))
			logf("prep: host code %s written for join", strings.ToLower(code))
		}
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("/api/online/join", func(w http.ResponseWriter, r *http.Request) {
		code, room := r.URL.Query().Get("code"), r.URL.Query().Get("room")
		if !hostCodeRe.MatchString(code) || !roomRe.MatchString(room) || dolphinCmd == nil || dolphinCmd.Process == nil {
			w.Write([]byte("no:bad request"))
			return
		}
		ok, why := joinNetplay(dolphinCmd.Process.Pid, strings.ToLower(code), onlineServer, room)
		if ok {
			setRole("home", room)
			w.Write([]byte("ok"))
		} else {
			if len(why) > 300 {
				why = why[:300]
			}
			w.Write([]byte("no:" + why))
		}
	})
	mux.HandleFunc("/api/online/host", func(w http.ResponseWriter, r *http.Request) {
		out := map[string]any{"code": "", "players": "0", "posted": false}
		if dolphinCmd == nil || dolphinCmd.Process == nil {
			jsonOutAny(w, out)
			return
		}
		var code, players string
		if engineActive() {
			code, players, _ = engineStatus()
		} else {
			code, players = readHostState(dolphinCmd.Process.Pid)
		}
		out["code"], out["players"] = code, players
		if room := r.URL.Query().Get("room"); code != "" && roomRe.MatchString(room) {
			setRole("away", room)
			out["posted"] = publishRoom(room, code)
			if engineActive() {
				go publishLAN(room)
			}
		}
		jsonOutAny(w, out)
	})
	mux.HandleFunc("/api/online/hoststart", func(w http.ResponseWriter, r *http.Request) {
		if engineActive() {
			w.Write([]byte("ok")) // the engine starts the game by itself once both players are in
		} else if dolphinCmd != nil && dolphinCmd.Process != nil && startNetplayGame(dolphinCmd.Process.Pid) {
			w.Write([]byte("ok"))
		} else {
			w.Write([]byte("no"))
		}
	})
	mux.HandleFunc("/api/online/sendlog", func(w http.ResponseWriter, r *http.Request) {
		go uploadLog("button")
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("/api/online/hostopen", func(w http.ResponseWriter, r *http.Request) {
		if dolphinCmd == nil || dolphinCmd.Process == nil {
			w.Write([]byte("no"))
			return
		}
		if engineActive() {
			w.Write([]byte("ok")) // already hosting by itself
			return
		}
		ok, _ := hostNetplay(dolphinCmd.Process.Pid)
		go uploadLog("hostopen ok=" + strconv.FormatBool(ok))
		if ok {
			w.Write([]byte("ok"))
		} else {
			w.Write([]byte("no"))
		}
	})
	mux.HandleFunc("/api/online/check", func(w http.ResponseWriter, r *http.Request) {
		res := map[string]bool{}
		c := &http.Client{Timeout: 6 * time.Second}
		if resp, err := c.Get(onlineServer + "/online"); err == nil {
			resp.Body.Close()
			res["server"] = resp.StatusCode == 200
		}
		_, derr := net.LookupHost("traversal.dolphin-emu.org")
		res["relay"] = derr == nil
		res["firewall"] = runtime.GOOS != "windows" || hidden("netsh", "advfirewall", "firewall", "show", "rule", "name=Kiings Court Dolphin").Run() == nil
		jsonOutAny(w, res)
	})
	mux.HandleFunc("/api/online/preflight", func(w http.ResponseWriter, r *http.Request) {
		res := map[string]any{}
		c := &http.Client{Timeout: 6 * time.Second}
		if resp, err := c.Get(onlineServer + "/online"); err == nil {
			resp.Body.Close()
			res["server"] = resp.StatusCode == 200
		} else {
			res["server"] = false
		}
		_, derr := net.LookupHost("traversal.dolphin-emu.org")
		res["relay"] = derr == nil
		fw, note := allowFirewall(privateDolphin())
		res["firewall"] = fw
		res["note"] = note
		res["selftest"] = selfNote
		pok, pmsg := true, ""
		if !engineRequired() { // the Kiing's Court engine connects by itself, so it needs no Mac permission; never even probe
			pok, pmsg = uiPermission()
		}
		res["perm"] = pok
		if !pok {
			res["permNote"] = pmsg
		}
		ensureEngine()
		if engineReady() {
			if ok, n := allowFirewallRule("Kiings Court Engine", enginePath()); !ok {
				res["firewall"], res["note"] = false, n
			}
		}
		res["engine"] = engineReady()
		res["enginenote"] = engineNote
		res["enginerequired"] = engineRequired()
		res["updatereq"] = launcherRequired()
		res["engineprog"] = engineProgress()
		res["enginebusy"] = atomic.LoadInt32(&engineBusy) == 1
		if engineReady() { // no Mac permission is needed when the engine does the connecting
			res["perm"] = true
			delete(res, "permNote")
		}
		logf("preflight: %v engine=%v note=%s", res, engineReady(), engineNote)
		go uploadLog("preflight")
		jsonOutAny(w, res)
	})
	mux.HandleFunc("/api/online/fixfw", func(w http.ResponseWriter, r *http.Request) {
		ok, note := allowFirewall(privateDolphin())
		jsonOutAny(w, map[string]any{"ok": ok, "note": note})
	})
	mux.HandleFunc("/api/online/closegame", func(w http.ResponseWriter, r *http.Request) {
		if dolphinCmd != nil && dolphinCmd.Process != nil && atomic.LoadInt32(&dolphinUp) == 1 {
			dolphinCmd.Process.Kill()
		}
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("/api/online/dolphin", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("content-type", "application/json")
		if atomic.LoadInt32(&dolphinUp) == 1 {
			w.Write([]byte(`{"running":true}`))
		} else {
			w.Write([]byte(`{"running":false}`))
		}
	})
	mux.HandleFunc("/api/online/cfg", func(w http.ResponseWriter, r *http.Request) {
		dev := ""
		if self, e := os.Executable(); e == nil {
			if _, e2 := os.Stat(filepath.Join(filepath.Dir(self), "_Developer_Only_Server")); e2 == nil {
				dev = "1"
			}
		}
		devKey := ""
		if dev == "1" {
			if self, e := os.Executable(); e == nil {
				if b, e2 := os.ReadFile(filepath.Join(filepath.Dir(self), "_Developer_Only_Server", "dev_key.txt")); e2 == nil {
					devKey = strings.TrimSpace(string(b))
				}
			}
		}
		jsonOut(w, map[string]string{"server": onlineServer, "id": playerID(), "dev": dev, "build": itoa(appBuild), "devkey": devKey, "os": runtime.GOOS})
	})
	// Returns the clipboard only if it looks like a NetPlay host code.
	mux.HandleFunc("/api/online/clip", func(w http.ResponseWriter, r *http.Request) {
		c := readClip()
		if !hostCodeRe.MatchString(c) {
			c = ""
		}
		jsonOut(w, map[string]string{"code": strings.ToLower(c)})
	})
	mux.HandleFunc("/api/online/setclip", func(w http.ResponseWriter, r *http.Request) {
		writeClip(r.URL.Query().Get("code"))
		jsonOut(w, map[string]bool{"ok": true})
	})
}

var pubMu sync.Mutex
var pubLast = map[string]time.Time{}
var pubCode = map[string]string{}

// publishRoom tells the online server the host's session code, from the app itself (not the web page),
// and writes the server's answer to the problem log. It re-sends every 8 s so the server always has it.
func publishRoom(room, code string) bool {
	pubMu.Lock()
	if pubCode[room] == code && time.Since(pubLast[room]) < 8*time.Second {
		pubMu.Unlock()
		return true
	}
	pubCode[room], pubLast[room] = code, time.Now()
	pubMu.Unlock()
	b, _ := json.Marshal(map[string]string{"room": room, "code": code})
	cl := &http.Client{Timeout: 8 * time.Second}
	r, err := cl.Post(onlineServer+"/room", "text/plain", strings.NewReader(string(b)))
	if err != nil {
		logf("host: could not publish code %s: %v", code, err)
		return false
	}
	defer r.Body.Close()
	rb, _ := io.ReadAll(io.LimitReader(r.Body, 512))
	logf("host: published code %s for room %s -> %s %s", code, room, r.Status, strings.TrimSpace(string(rb)))
	return r.StatusCode == 200
}

var selfNote string
var logUpMu sync.Mutex
var logUpLast time.Time

// uploadLog sends the tail of the problem log to the online server so Javon can read it without anyone
// having to find and send a file. It carries only this app's own log, the build and the OS.
func uploadLog(reason string) {
	logUpMu.Lock()
	if time.Since(logUpLast) < 4*time.Second {
		logUpMu.Unlock()
		return
	}
	logUpLast = time.Now()
	logUpMu.Unlock()
	b, _ := os.ReadFile(filepath.Join(dataDir(), "install_log.txt"))
	if len(b) > 12000 {
		b = b[len(b)-12000:]
	}
	// add what the engine saw during netplay (join steps, each player's game status, ping, route) so a failed 2v2 can be explained
	extra := ""
	for _, ext := range []string{".log", ".net", ""} {
		if eb, err := os.ReadFile(engineStatusFile() + ext); err == nil && len(eb) > 0 {
			if len(eb) > 3000 {
				eb = eb[len(eb)-3000:]
			}
			extra += "\n--- engine" + ext + " ---\n" + string(eb)
		}
	}
	if len(extra) > 0 {
		b = append(b, []byte(extra)...)
	}
	body, _ := json.Marshal(map[string]string{"id": playerID(), "build": itoa(appBuild), "os": runtime.GOOS, "reason": reason, "text": string(b)})
	cl := &http.Client{Timeout: 8 * time.Second}
	if r, err := cl.Post(onlineServer+"/log", "text/plain", strings.NewReader(string(body))); err == nil {
		r.Body.Close()
	}
}
