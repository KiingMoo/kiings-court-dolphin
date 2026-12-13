package main

import (
	"archive/zip"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// The Kiing's Court Dolphin "engine": stock Dolphin 2609b plus our small patch that lets the app start
// NetPlay hosting/joining by itself (no window clicking, no Accessibility permission on a Mac).
// Source and patch: https://github.com/KiingMoo/kiings-court-dolphin
const engineBase = "https://github.com/KiingMoo/kiings-court-dolphin/releases/download/engine/"

var (
	engineMu    sync.Mutex
	engineBusy  int32
	engineNote  string
	engineEnvKV []string // KC_* variables for the next Dolphin start; empty = start Dolphin normally
	engineLive  int32    // 1 while a Dolphin we started with KC_NETPLAY is the current one
)

func engineDir() string { return filepath.Join(appRoot(), "KCEngine") }

func enginePath() string {
	switch runtime.GOOS {
	case "windows":
		return filepath.Join(engineDir(), "Dolphin.exe")
	case "darwin":
		return filepath.Join(engineDir(), "Dolphin.app", "Contents", "MacOS", "Dolphin")
	}
	return ""
}

func engineAsset() string {
	switch {
	case runtime.GOOS == "windows" && runtime.GOARCH == "amd64":
		return "kc-dolphin-win-x64.zip"
	case runtime.GOOS == "darwin" && runtime.GOARCH == "arm64":
		return "kc-dolphin-mac-arm64.zip"
	}
	return ""
}

// engineVer goes up whenever a new engine is published, so older installs fetch it again.
const engineVer = "5"

func engineVerFile() string { return filepath.Join(engineDir(), "KC_ENGINE_VERSION") }

func engineReady() bool {
	p := enginePath()
	if p == "" {
		return false
	}
	if _, err := os.Stat(p); err != nil {
		return false
	}
	b, _ := os.ReadFile(engineVerFile())
	return strings.TrimSpace(string(b)) == engineVer
}

// engineRequired is true on computers that have an engine build. Online play never falls back to the
// stock Dolphin there: it waits for the engine instead (the stock Dolphin cannot join a Kiing's Court match).
func engineRequired() bool { return engineAsset() != "" }

var engineGot, engineTotal, engineFailAt int64

// engineProgress is the download percentage (0 when unknown).
func engineProgress() int {
	t := atomic.LoadInt64(&engineTotal)
	if t <= 0 {
		return 0
	}
	return int(atomic.LoadInt64(&engineGot) * 100 / t)
}

// engineWait blocks until the engine is ready (starting the download if needed) or max has passed.
func engineWait(max time.Duration) bool {
	end := time.Now().Add(max)
	for time.Now().Before(end) {
		if engineReady() {
			return true
		}
		ensureEngine()
		time.Sleep(time.Second)
	}
	return engineReady()
}

type countWriter struct{ n *int64 }

func (c countWriter) Write(p []byte) (int, error) {
	atomic.AddInt64(c.n, int64(len(p)))
	return len(p), nil
}

func engineStatusFile() string { return filepath.Join(appRoot(), "kc_netplay_status.txt") }

// ensureEngine downloads the engine once, in the background. Safe to call as often as you like.
func ensureEngine() {
	if engineReady() || engineAsset() == "" {
		return
	}
	if time.Now().Unix()-atomic.LoadInt64(&engineFailAt) < 15 { // after a failed download, wait a bit before retrying
		return
	}
	if !atomic.CompareAndSwapInt32(&engineBusy, 0, 1) {
		return
	}
	go func() {
		defer atomic.StoreInt32(&engineBusy, 0)
		atomic.StoreInt64(&engineGot, 0)
		atomic.StoreInt64(&engineTotal, 0)
		if err := downloadEngine(); err != nil {
			engineNote = err.Error()
			atomic.StoreInt64(&engineFailAt, time.Now().Unix())
			logf("engine: download failed: %v", err)
			return
		}
		os.WriteFile(engineVerFile(), []byte(engineVer), 0o644)
		engineNote = ""
		logf("engine: ready at %s", enginePath())
	}()
}

func downloadEngine() error {
	tmp := filepath.Join(appRoot(), "engine_download.zip")
	os.MkdirAll(appRoot(), 0o755)
	c := &http.Client{Timeout: 10 * time.Minute}
	resp, err := c.Get(engineBase + engineAsset())
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return errors.New("engine download: http " + strconv.Itoa(resp.StatusCode))
	}
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	atomic.StoreInt64(&engineTotal, resp.ContentLength)
	_, err = io.Copy(io.MultiWriter(f, countWriter{&engineGot}), resp.Body)
	f.Close()
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	dst := engineDir()
	os.RemoveAll(dst)
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	if runtime.GOOS == "darwin" {
		// ditto keeps the app bundle's links and permissions intact
		out, err := exec.Command("ditto", "-x", "-k", tmp, dst).CombinedOutput()
		if err != nil {
			return errors.New("unzip: " + strings.TrimSpace(string(out)))
		}
		exec.Command("xattr", "-dr", "com.apple.quarantine", dst).Run()
		// the build service strips file permissions and links, so restore them and re-sign locally
		app := filepath.Join(dst, "Dolphin.app")
		exec.Command("chmod", "-R", "u+rwX,go+rX", app).Run()
		exec.Command("sh", "-c", "chmod +x \""+filepath.Join(app, "Contents", "MacOS")+"\"/*").Run()
		if out, err := exec.Command("codesign", "--force", "--deep", "-s", "-", app).CombinedOutput(); err != nil {
			logf("engine: codesign: %v %s", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	zr, err := zip.OpenReader(tmp)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, zf := range zr.File {
		p := filepath.Join(dst, filepath.FromSlash(zf.Name))
		if !strings.HasPrefix(p, filepath.Clean(dst)+string(os.PathSeparator)) {
			continue
		}
		if zf.FileInfo().IsDir() {
			os.MkdirAll(p, 0o755)
			continue
		}
		os.MkdirAll(filepath.Dir(p), 0o755)
		rc, err := zf.Open()
		if err != nil {
			return err
		}
		w, err := os.Create(p)
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(w, rc)
		w.Close()
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// engineStart starts the engine Dolphin with the given KC_* settings and returns the command.
func engineStart(kv ...string) (*exec.Cmd, error) {
	if !engineActive() {
		killOldDolphins() // a leftover Dolphin from an earlier try holds NetPlay's port and a stale window
	}
	tuneDolphin()
	os.Remove(engineStatusFile())
	for _, ext := range []string{".net", ".phase", ".go", ".log"} {
		os.Remove(engineStatusFile() + ext)
	}
	// firewall rules are set up once at launcher start (fw.go); asking again here popped a Windows prompt over the match screen
	cmd := exec.Command(enginePath(), "-u", filepath.Join(dolphinHome(), "User"))
	cmd.Dir = engineDir()
	players := "2"
	if two() {
		players = "4" // 2v2: the game starts only when all four players are in the room
	}
	cmd.Env = append(os.Environ(),
		"KC_GAME_ID=GNZE69",
		"KC_NETPLAY_STATUS="+engineStatusFile(),
		"KC_AUTOSTART_PLAYERS="+players,
		"KC_WAIT_GO=1")
	cmd.Env = append(cmd.Env, kv...)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	atomic.StoreInt32(&engineLive, 1)
	watchDolphin(cmd)
	go engineGoFallback(cmd.Process.Pid)
	go holdUIFront()
	go matchGuard()
	// when the engine ends, send the match log home so a mid-match drop can be read afterwards
	go func(pid int) {
		for atomic.LoadInt32(&engineLive) == 1 {
			time.Sleep(2 * time.Second)
		}
		if _, err := os.Stat(engineStatusFile() + ".go"); err == nil {
			uploadLog("engine ended after start")
		}
	}(cmd.Process.Pid)
	return cmd, nil
}

// engineHolding is true while the engine is running and still waiting for the go-ahead to start the game.
func engineHolding() bool {
	if atomic.LoadInt32(&engineLive) != 1 {
		return false
	}
	_, err := os.Stat(engineStatusFile() + ".go")
	return err != nil
}

// engineGo gives the game the go-ahead to start (the match intro calls this when its countdown ends).
func engineGo() { os.WriteFile(engineStatusFile()+".go", []byte("go"), 0o644) }

// engineGoFallback starts the game by itself if the match screen never does (so a screen problem can
// never leave two players waiting): 40 seconds after both players are in.
func engineGoFallback(pid int) {
	var since time.Time
	for atomic.LoadInt32(&engineLive) == 1 {
		time.Sleep(time.Second)
		if _, p, _ := engineStatus(); p != "" && p != "0" && p != "1" {
			if since.IsZero() {
				since = time.Now()
			}
			if time.Since(since) > 40*time.Second {
				if _, err := os.Stat(engineStatusFile() + ".go"); err != nil {
					logf("engine: match screen never started the game, starting it")
					engineGo()
				}
				return
			}
		}
	}
}

func engineNick() string {
	n := "KC-" + playerID()
	if len(n) > 12 {
		n = n[:12]
	}
	return n
}

// engineStatus reads what the engine Dolphin wrote: code, players, state.
func engineStatus() (code, players, state string) {
	b, err := os.ReadFile(engineStatusFile())
	if err != nil {
		return "", "0", ""
	}
	players = "0"
	for _, ln := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(ln), "=")
		if !ok {
			continue
		}
		switch k {
		case "code":
			if hostCodeRe.MatchString(v) {
				code = strings.ToLower(v)
			}
		case "players":
			players = v
		case "state":
			state = v
		}
	}
	return
}

// engineActive is true while a Dolphin we started with the engine is still running.
func engineActive() bool {
	return atomic.LoadInt32(&engineLive) == 1 && atomic.LoadInt32(&dolphinUp) == 1
}

// lanIP is this computer's address on the local network ("" if there is none).
func lanIP() string {
	c, err := net.Dial("udp", "8.8.8.8:80")
	if err != nil {
		return ""
	}
	defer c.Close()
	if a, ok := c.LocalAddr().(*net.UDPAddr); ok && a.IP.To4() != nil {
		return a.IP.To4().String()
	}
	return ""
}

// The host also tells the server its local-network address, stored as a second "room" whose 8-character
// code is the four address bytes in hex. (Done this way so the server needs no change.)
func publishLAN(room string) {
	ip := net.ParseIP(lanIP()).To4()
	if ip == nil {
		return
	}
	code := hex.EncodeToString(ip)
	pubMu.Lock()
	key := room + "-l"
	if pubCode[key] == code && time.Since(pubLast[key]) < 8*time.Second {
		pubMu.Unlock()
		return
	}
	pubCode[key], pubLast[key] = code, time.Now()
	pubMu.Unlock()
	b, _ := json.Marshal(map[string]string{"room": key, "code": code})
	cl := &http.Client{Timeout: 8 * time.Second}
	if r, err := cl.Post(onlineServer+"/room", "text/plain", strings.NewReader(string(b))); err == nil {
		r.Body.Close()
		logf("host: published local address %s", ip)
	}
}

// hostLAN returns the host's local-network address if it is on the same network as this computer.
func hostLAN(room string) string {
	c, _ := roomCode(room + "-l")
	if len(c) != 8 {
		return ""
	}
	b, err := hex.DecodeString(c)
	if err != nil || len(b) != 4 {
		return ""
	}
	host := net.IP(b).String()
	me := net.ParseIP(lanIP()).To4()
	if me == nil || me[0] != b[0] || me[1] != b[1] || me[2] != b[2] {
		return ""
	}
	return fmt.Sprintf("%s", host)
}

// netStat is what the engine measures while a match is open (the engine writes <status file>.net).
type netStat struct {
	Live    bool   `json:"live"`
	Ping    int    `json:"ping"`
	Peak    int    `json:"peak"`
	Buffer  int    `json:"buffer"`
	Route   string `json:"route"`
	Players int    `json:"players"`
	Quality string `json:"quality"`
	Tip     string `json:"tip"`
	Phase   string `json:"phase"` // starting / playing / ended (empty before the game starts)
}

// engineNet reads the live connection numbers; Live is false when there is no fresh reading.
func engineNet() netStat {
	var n netStat
	if b, err := os.ReadFile(engineStatusFile() + ".phase"); err == nil && engineActive() {
		n.Phase = strings.TrimSpace(string(b))
	}
	p := engineStatusFile() + ".net"
	fi, err := os.Stat(p)
	if err != nil || time.Since(fi.ModTime()) > 20*time.Second || !engineActive() {
		return n
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return n
	}
	for _, ln := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(ln), "=")
		if !ok {
			continue
		}
		num, _ := strconv.Atoi(v)
		switch k {
		case "ping":
			n.Ping = num
		case "peak":
			n.Peak = num
		case "buffer":
			n.Buffer = num
		case "players":
			n.Players = num
		case "route":
			n.Route = v
		}
	}
	n.Live = true
	n.Quality, n.Tip = netQuality(n.Peak)
	return n
}

// netQuality turns the recent worst ping into a plain word and, when it matters, a tip.
func netQuality(peak int) (string, string) {
	switch {
	case peak <= 45:
		return "Great", ""
	case peak <= 90:
		return "Good", ""
	case peak <= 140:
		return "Okay", "The connection is a bit slow. A network cable (Ethernet) instead of Wi-Fi smooths it out."
	}
	return "Rough", "The connection is struggling. Use Ethernet instead of Wi-Fi if you can, and pause downloads on the network."
}
