package main

// Finds the user's GameCube copy of NBA Street Vol. 2, and the Dolphin this installer manages.

import (
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Used only if Dolphin's website cannot be read.
const fallbackVersion = "2609b"

type Found struct {
	ISO          string  `json:"iso"`
	ISOState     string  `json:"isoState"` // ok | missing | wrong
	ISONote      string  `json:"isoNote"`
	DolphinState string  `json:"dolphinState"` // ok | update | missing | manual
	DolphinPath  string  `json:"dolphinPath"`
	DolphinVer   string  `json:"dolphinVer"`
	Newest       string  `json:"newest"`
	Online       bool    `json:"online"`
	FreeGB       float64 `json:"freeGB"`
	NeedGB       float64 `json:"needGB"`
}

var skipDirs = map[string]bool{"windows": true, "$recycle.bin": true, "system volume information": true, "programdata": true,
	"appdata": true, "library": true, ".trash": true, "applications": true, "node_modules": true, ".git": true, "winsxs": true, "microsoft": true}

func roots() []string {
	if e := os.Getenv("KC_ROOTS"); e != "" { // used by tests
		return strings.Split(e, string(os.PathListSeparator))
	}
	var r []string
	home, _ := os.UserHomeDir()
	r = append(r, gamesDir())
	for _, d := range []string{"Desktop", "Downloads", "Documents", "Games", "OneDrive\\Desktop", "OneDrive\\Documents"} {
		r = append(r, filepath.Join(home, d))
	}
	if runtime.GOOS == "windows" {
		for c := 'C'; c <= 'Z'; c++ {
			d := string(c) + ":\\"
			if _, err := os.Stat(d); err == nil {
				r = append(r, d)
			}
		}
	} else {
		r = append(r, filepath.Join(home, "Emulation"), home)
	}
	return r
}

func walk(maxDepth int, deadline time.Time, fn func(path string, d fs.DirEntry) bool) {
	seen := map[string]bool{}
	for _, root := range roots() {
		base := strings.Count(filepath.Clean(root), string(os.PathSeparator))
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if time.Now().After(deadline) {
				return filepath.SkipAll
			}
			if err != nil {
				if d != nil && d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				if seen[strings.ToLower(p)] {
					return filepath.SkipDir
				}
				seen[strings.ToLower(p)] = true
				if skipDirs[strings.ToLower(d.Name())] || (runtime.GOOS != "windows" && strings.HasPrefix(d.Name(), ".") && len(d.Name()) > 1) || strings.Count(filepath.Clean(p), string(os.PathSeparator))-base > maxDepth {
					return filepath.SkipDir
				}
				return nil
			}
			if fn(p, d) {
				return filepath.SkipAll
			}
			return nil
		})
	}
}

// gameCheck says whether a file is the GameCube NBA Street Vol. 2 (ID GNZE69).
// state: ok | wrong | unknown (compressed formats we cannot read the ID from)
// readGameID returns the 6-letter GameCube game ID stored inside the file, or "" if it cannot be read.
// Supported: .iso/.gcm (ID at start), .ciso (ID after its 0x8000 header), .rvz/.wia (ID inside the disc header copy at 0x58).
func readGameID(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	head := make([]byte, 4)
	if _, err := io.ReadFull(f, head); err != nil {
		return ""
	}
	off := int64(0)
	switch string(head) {
	case "CISO":
		off = 0x8000
	case "RVZ\x01", "WIA\x01":
		off = 0x58
	}
	id := make([]byte, 6)
	if _, err := f.ReadAt(id, off); err != nil {
		return ""
	}
	for _, c := range id {
		if !(c >= '0' && c <= '9' || c >= 'A' && c <= 'Z') {
			return ""
		}
	}
	return string(id)
}

const wantID = "GNZE69" // NBA Street Vol. 2, GameCube, USA: the only game this patch fits

var gameNames = map[string]string{
	"GN3E69": "NBA Street V3", "GN3P69": "NBA Street V3 (PAL)", "GNZP69": "NBA Street Vol. 2 (PAL/Europe)",
	"GNZJ13": "NBA Street Vol. 2 (Japan)", "GNSE69": "NBA Street", "GNSP69": "NBA Street (PAL)",
}

func gameCheck(path string) (state, note string) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".iso", ".gcm", ".ciso", ".rvz", ".wia":
	case ".gcz":
		return "wrong", "GCZ files cannot be checked safely. In Dolphin, right-click the game, Convert File, and save it as ISO or RVZ, then pick that."
	default:
		return "wrong", "Pick a GameCube game file (.iso, .ciso, .gcm, .rvz or .wia)."
	}
	id := readGameID(path)
	switch {
	case id == wantID:
		return "ok", ""
	case id == "":
		return "wrong", "That file does not look like a GameCube game, or it is the PS2 version. Pick your NBA Street Vol. 2 GameCube file."
	}
	name := id
	if n, ok := gameNames[id]; ok {
		name = n + ", " + id
	}
	return "wrong", "That is a different game (" + name + "). This mod only works with NBA Street Vol. 2 for GameCube (USA, game ID " + wantID + ")."
}

// gamesDir is a folder the app always checks first: drop the game file in here and it is picked up.
func gamesDir() string {
	p := filepath.Join(appRoot(), "Games")
	os.MkdirAll(p, 0o755)
	return p
}

var searchNote string

// quickGame checks only the Games folder and the game used last time. It is cheap, so the page can call it every few seconds.
func quickGame() string {
	var cands []string
	if l := loadLast(); l != nil && l.ISO != "" {
		cands = append(cands, l.ISO)
	}
	ents, _ := os.ReadDir(gamesDir())
	for _, e := range ents {
		if !e.IsDir() {
			cands = append(cands, filepath.Join(gamesDir(), e.Name()))
		}
	}
	for _, p := range cands {
		if st, _ := gameCheck(p); st == "ok" && originalCheck(p) == "" {
			return p
		}
	}
	return ""
}

func findGame() string {
	var found string
	searchNote = ""
	checked, notes := 0, []string{}
	look := func(p string) bool {
		info, err := os.Stat(p)
		if err != nil || info.IsDir() || info.Size() < 50<<20 {
			return false
		}
		switch strings.ToLower(filepath.Ext(p)) {
		case ".iso", ".gcm", ".ciso", ".rvz", ".wia", ".gcz":
		default:
			return false
		}
		checked++
		st, note := gameCheck(p)
		if st == "ok" {
			if why := originalCheck(p); why != "" {
				st, note = "wrong", why
			}
		}
		if st == "ok" {
			return true
		}
		if len(notes) < 3 {
			notes = append(notes, filepath.Base(p)+": "+note)
		}
		return false
	}
	if q := quickGame(); q != "" {
		return q
	}
	for _, p := range fastGameCandidates() {
		if look(p) {
			return p
		}
	}
	defer func() {
		if found != "" {
			return
		}
		if checked == 0 {
			searchNote = "I looked everywhere I can and found no game files. Put your NBA Street Vol. 2 GameCube file in this folder and it will be picked up by itself: " + gamesDir()
		} else {
			searchNote = "I checked " + itoa(checked) + " game file(s) and none was NBA Street Vol. 2 for GameCube (USA). " + strings.Join(notes, " | ")
		}
	}()
	walk(5, time.Now().Add(25*time.Second), func(p string, d fs.DirEntry) bool {
		if strings.HasPrefix(p, appRoot()+string(os.PathSeparator)) && !strings.HasPrefix(p, gamesDir()) {
			return false
		}
		if look(p) {
			found = p
			return true
		}
		return false
	})
	return found
}

// ---- newest Dolphin release ----

var (
	nvMu   sync.Mutex
	nvVal  string
	nvOK   bool
	nvTime time.Time
)

var verRe = regexp.MustCompile(`releases/(\d{4}[a-z]?)/dolphin-(\d{4}[a-z]?)-x64\.7z`)

func versionKey(v string) int {
	if len(v) < 4 {
		return -1
	}
	k := 0
	for _, c := range v[:4] {
		k = k*10 + int(c-'0')
	}
	k *= 100
	if len(v) > 4 {
		k += int(v[4]-'a') + 1
	}
	return k
}

// parseNewest picks the highest release number found in Dolphin's download page.
func parseNewest(html string) string {
	best, bk := "", -1
	for _, m := range verRe.FindAllStringSubmatch(html, -1) {
		if m[1] != m[2] {
			continue
		}
		if k := versionKey(m[1]); k > bk {
			best, bk = m[1], k
		}
	}
	return best
}

// fetchNewest returns the newest stable Dolphin version and whether the internet was reachable.
func fetchNewest() (string, bool) {
	nvMu.Lock()
	defer nvMu.Unlock()
	if nvVal != "" && time.Since(nvTime) < 2*time.Minute {
		return nvVal, nvOK
	}
	c := http.Client{Timeout: 10 * time.Second}
	req, _ := http.NewRequest("GET", "https://dolphin-emu.org/download/", nil)
	req.Header.Set("User-Agent", "KiingsCourtGC")
	resp, err := c.Do(req)
	v, online := fallbackVersion, false
	if err == nil {
		online = true
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 6<<20))
		resp.Body.Close()
		if p := parseNewest(string(b)); p != "" {
			v = p
		}
	}
	logf("newest dolphin: %s (online=%v err=%v)", v, online, err)
	nvVal, nvOK, nvTime = v, online, time.Now()
	return v, online
}

func appRoot() string {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		if l := os.Getenv("LOCALAPPDATA"); l != "" {
			return filepath.Join(l, "KiingsCourtGC")
		}
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "KiingsCourtGC")
	}
	return filepath.Join(home, ".local", "share", "KiingsCourtGC")
}

func dolphinExeName() string {
	if runtime.GOOS == "windows" {
		return "Dolphin.exe"
	}
	return "dolphin-emu"
}

// dolphinHome is the folder that holds our private Dolphin and its User settings folder.
// It is the same place on every system, so the settings paths below do not care about the OS.
func dolphinHome() string { return filepath.Join(appRoot(), "Dolphin-x64") }

func privateDolphin() string {
	if runtime.GOOS == "darwin" {
		return filepath.Join(dolphinHome(), "Dolphin.app", "Contents", "MacOS", "Dolphin")
	}
	return filepath.Join(dolphinHome(), dolphinExeName())
}

// dolphinIni is our private Dolphin's main settings file.
func dolphinIni() string { return filepath.Join(dolphinHome(), "User", "Config", "Dolphin.ini") }

// dolphinCommand builds a command that starts our private Dolphin. On a Mac there is no portable
// mode, so Dolphin is pointed at our own settings folder explicitly.
func dolphinCommand(args ...string) *exec.Cmd {
	if runtime.GOOS == "darwin" {
		args = append([]string{"-u", filepath.Join(dolphinHome(), "User")}, args...)
	}
	cmd := exec.Command(privateDolphin(), args...)
	cmd.Dir = dolphinHome()
	return cmd
}

// dolphinTool is Dolphin's own file converter, or "" if this Dolphin does not have one.
func dolphinTool() string {
	var cands []string
	switch runtime.GOOS {
	case "windows":
		cands = []string{filepath.Join(dolphinHome(), "DolphinTool.exe")}
	case "darwin":
		mac := filepath.Join(dolphinHome(), "Dolphin.app", "Contents", "MacOS")
		cands = []string{filepath.Join(mac, "dolphin-tool"), filepath.Join(mac, "DolphinTool")}
	default:
		cands = []string{filepath.Join(dolphinHome(), "dolphin-tool")}
	}
	for _, c := range cands {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return ""
}

func installedVersion() string {
	b, err := os.ReadFile(filepath.Join(appRoot(), "dolphin_version.txt"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func detect(isoHint, dolphinHint string) Found {
	f := Found{NeedGB: 0.6}
	// game
	cand := isoHint
	if cand == "" {
		if l := loadLast(); l != nil && l.ISO != "" {
			if _, err := os.Stat(l.ISO); err == nil {
				cand = l.ISO
			}
		}
	}
	if cand != "" {
		st, note := gameCheck(cand)
		if st == "ok" {
			if why := originalCheck(cand); why != "" {
				st, note = "wrong", why
			}
		}
		if st == "ok" || st == "unknown" {
			f.ISO, f.ISOState = cand, "ok"
		} else {
			f.ISO, f.ISOState, f.ISONote = cand, "wrong", note
		}
	} else if g := findGame(); g != "" {
		f.ISO, f.ISOState = g, "ok"
	} else {
		f.ISOState = "missing"
		f.ISONote = searchNote
	}
	// Dolphin
	f.Newest, f.Online = fetchNewest()
	have := installedVersion()
	_, err := os.Stat(privateDolphin())
	switch {
	case dolphinHint != "":
		f.DolphinState, f.DolphinPath, f.DolphinVer = "manual", dolphinHint, "your copy"
	case err == nil && (have == f.Newest || !f.Online || have == "manual"):
		f.DolphinState, f.DolphinPath, f.DolphinVer = "ok", privateDolphin(), have
	case err == nil:
		f.DolphinState, f.DolphinPath, f.DolphinVer = "update", privateDolphin(), have
	default:
		f.DolphinState = "missing"
	}
	if b, err := freeBytes(filepath.Dir(appRoot())); err == nil {
		f.FreeGB = float64(b) / (1 << 30)
	}
	return f
}

// killOldDolphins stops any copy of OUR private Dolphin that is still running from an earlier attempt
// or an earlier run of this app. A leftover copy keeps a stale, unreadable NetPlay window that makes the
// automation think a session is already open. Other Dolphins (the player's own) are never touched.
func killOldDolphins() {
	killDolphinAt(privateDolphin())
	// the engine copy too, but never one this launcher is currently running a match in
	if !engineActive() {
		killDolphinAt(enginePath())
	}
	waitNetplayPortFree()
	time.Sleep(1500 * time.Millisecond)
}

// waitNetplayPortFree waits up to 6 s for NetPlay's fixed port (2626) to be free, so a leftover Dolphin cannot make the host's listen fail.
func waitNetplayPortFree() {
	for i := 0; i < 12; i++ {
		pc, err := net.ListenPacket("udp", ":2626")
		if err == nil {
			pc.Close()
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	logf("netplay port 2626 still busy after waiting")
}

// killDolphinAt stops every running Dolphin that was started from exactly this file. Other Dolphins (the player's own) are never touched.
func killDolphinAt(exe string) {
	if exe == "" {
		return
	}
	if runtime.GOOS == "windows" {
		ps := "Get-Process Dolphin -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq '" + strings.ReplaceAll(exe, "'", "''") + "' } | Stop-Process -Force"
		hidden("powershell", "-NoProfile", "-Command", ps).Run()
	} else {
		exec.Command("pkill", "-f", exe).Run()
	}
}
