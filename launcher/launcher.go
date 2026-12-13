package main

// The launcher part of the app: it installs itself once into a stable place, keeps itself up to date from
// the Kiing's Court update channel, and never touches the player's game, saves or settings (those live
// in appRoot(), a different folder from the app).

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The update channel is a GitHub release called "app" with a latest.json and one file per system.
const manifestURL = "https://github.com/KiingMoo/kiings-court-dolphin/releases/download/app/latest.json"

type asset struct {
	URL string `json:"url"`
	SHA string `json:"sha"`
}

type appManifest struct {
	Build int    `json:"build"` // newest build
	Min   int    `json:"min"`   // oldest build still allowed to play online
	Notes string `json:"notes"`
	Win   asset  `json:"win"`
	Mac   asset  `json:"mac"`
	Linux asset  `json:"linux"`
}

func (m appManifest) forThisOS() asset {
	switch runtime.GOOS {
	case "windows":
		return m.Win
	case "darwin":
		return m.Mac
	}
	return m.Linux
}

type launcherInfo struct {
	mu        sync.Mutex
	Checked   bool   `json:"checked"`
	Current   int    `json:"current"`
	Latest    int    `json:"latest"`
	Available bool   `json:"available"`
	Required  bool   `json:"required"`
	Notes     string `json:"notes"`
	URL       string `json:"url"`
	SHA       string `json:"sha"`
	Msg       string `json:"msg"`
}

var lnch = &launcherInfo{Current: appBuild}

func (l *launcherInfo) snapshot() launcherInfo {
	l.mu.Lock()
	defer l.mu.Unlock()
	return launcherInfo{Checked: l.Checked, Current: l.Current, Latest: l.Latest, Available: l.Available,
		Required: l.Required, Notes: l.Notes, URL: l.URL, SHA: l.SHA, Msg: l.Msg}
}

func launcherRequired() bool { return lnch.snapshot().Required }

// fetchManifest reads the update channel. A missing channel (404) simply means "no update".
func fetchManifest() (appManifest, error) {
	var m appManifest
	c := &http.Client{Timeout: 12 * time.Second}
	r, err := c.Get(manifestURL)
	if err != nil {
		return m, err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return m, errors.New("update channel: http " + strconv.Itoa(r.StatusCode))
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return m, err
	}
	err = json.Unmarshal(b, &m)
	return m, err
}

// decide turns a appManifest into what the app should do for a given running build.
func decide(m appManifest, current int) (available, required bool, a asset) {
	a = m.forThisOS()
	if m.Build <= current || !strings.HasPrefix(a.URL, "https://") {
		return false, false, a
	}
	return true, m.Min > current, a
}

func checkLauncher() {
	m, err := fetchManifest()
	lnch.mu.Lock()
	defer lnch.mu.Unlock()
	lnch.Checked = true
	if err != nil {
		lnch.Msg = err.Error()
		return
	}
	lnch.Latest, lnch.Notes = m.Build, m.Notes
	lnch.Available, lnch.Required, _ = decide(m, appBuild)
	a := m.forThisOS()
	lnch.URL, lnch.SHA = a.URL, a.SHA
	lnch.Msg = ""
}

func attemptFile() string { return filepath.Join(appRoot(), "update_attempt.txt") }

// launcherWatch checks for updates when the app opens (and applies one by itself, once per build, so a
// bad update can never loop) and again every 20 minutes (then only the banner appears).
func launcherWatch() {
	time.Sleep(2500 * time.Millisecond)
	first := true
	for {
		checkLauncher()
		s := lnch.snapshot()
		logf("launcher: running build %d, channel build %d, available=%v required=%v msg=%q", s.Current, s.Latest, s.Available, s.Required, s.Msg)
		if first && s.Available && !engineActive() {
			b, _ := os.ReadFile(attemptFile())
			tries := 0
			if p := strings.Split(strings.TrimSpace(string(b)), ":"); len(p) == 2 && p[0] == strconv.Itoa(s.Latest) {
				tries, _ = strconv.Atoi(p[1])
			}
			if tries < 3 { // a few tries per build, so one bad attempt never blocks updating for good
				os.WriteFile(attemptFile(), []byte(strconv.Itoa(s.Latest)+":"+strconv.Itoa(tries+1)), 0o644)
				logf("launcher: updating to build %d", s.Latest)
				if p, err := fetchNewApp(s.URL, s.SHA); err != nil {
					logf("launcher: update download failed: %v", err)
				} else if err := swapAppAndRestart(p); err != nil {
					logf("launcher: update install failed: %v", err)
				}
			}
		}
		first = false
		time.Sleep(20 * time.Minute)
	}
}

// ---------- first-run install into a stable place ----------

// installedExe is where the launcher keeps its own copy, in a folder the player owns (so updates never
// need admin rights, and macOS never runs it from a read-only quarantine location).
func installedExe() string {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		return filepath.Join(appRoot(), "app", "Kiings Court GC.exe")
	case "darwin":
		return filepath.Join(home, "Applications", "Kiings Court GC.app", "Contents", "MacOS", "KiingsCourtGC")
	}
	return filepath.Join(appRoot(), "app", "KiingsCourtGC")
}

// testStamp is set only in test builds: go build -ldflags "-X main.testStamp=..."
var testStamp string

func buildFile() string { return filepath.Join(appRoot(), "launcher_build.txt") }

func installedBuild() int {
	if _, err := os.Stat(installedExe()); err != nil {
		return 0
	}
	b, _ := os.ReadFile(buildFile())
	n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return n
}

func samePath(a, b string) bool {
	if x, err := filepath.EvalSymlinks(a); err == nil {
		a = x
	}
	if x, err := filepath.EvalSymlinks(b); err == nil {
		b = x
	}
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// launcherBoot runs first thing. When this copy is not the installed one it installs itself (or just
// opens the newer installed copy) and returns true, and the caller exits.
func launcherBoot() bool {
	if os.Getenv("KC_BOOTED") == "1" || os.Getenv("KC_NO_BOOT") != "" {
		return false
	}
	self, err := os.Executable()
	if err != nil {
		return false
	}
	dst := installedExe()
	os.Remove(self + ".old") // left behind by an in-place update
	if samePath(self, dst) {
		os.MkdirAll(appRoot(), 0o755)
		os.WriteFile(buildFile(), []byte(strconv.Itoa(appBuild)), 0o644)
		cleanupLegacy(dst)
		go removeOldCopies(dst)
		return false
	}
	// A test build has the same number as the release it was built from, so it always installs itself.
	// Without this it only opened the released copy and none of its changes ran.
	if installedBuild() < appBuild || testStamp != "" {
		if err := installSelf(self, dst); err != nil {
			logf("launcher: could not install itself (%v), running from where it is", err)
			return false
		}
		os.WriteFile(buildFile(), []byte(strconv.Itoa(appBuild)), 0o644)
		makeShortcuts(dst)
	}
	cmd := exec.Command(dst, os.Args[1:]...)
	cmd.Env = append(os.Environ(), "KC_BOOTED=1", "KC_OLDCOPY="+self)
	if err := cmd.Start(); err != nil {
		logf("launcher: could not open the installed copy (%v), running from where it is", err)
		return false
	}
	return true
}

func installSelf(self, dst string) error {
	if runtime.GOOS == "darwin" {
		i := strings.Index(self, ".app/Contents/MacOS/")
		if i < 0 {
			return errors.New("not running from an app bundle")
		}
		src := self[:i+4]
		out := filepath.Dir(filepath.Dir(filepath.Dir(dst))) // ~/Applications/Kiings Court GC.app
		os.MkdirAll(filepath.Dir(out), 0o755)
		os.RemoveAll(out) // our own previous copy
		if o, err := exec.Command("ditto", src, out).CombinedOutput(); err != nil {
			return errors.New("ditto: " + strings.TrimSpace(string(o)))
		}
		exec.Command("xattr", "-cr", out).Run()
		exec.Command("chmod", "+x", dst).Run()
		if o, err := exec.Command("codesign", "--force", "--deep", "-s", "-", out).CombinedOutput(); err != nil {
			logf("launcher: codesign: %v %s", err, strings.TrimSpace(string(o)))
		}
		return nil
	}
	os.MkdirAll(filepath.Dir(dst), 0o755)
	tmp := dst + ".new"
	if err := copyFile(self, tmp); err != nil {
		return err
	}
	os.Chmod(tmp, 0o755)
	os.Remove(dst)
	return os.Rename(tmp, dst)
}

// cleanupLegacy makes the installed app the only copy: older builds also left KiingsCourtGC.exe in the app
// folder and a second Desktop shortcut. Runs once from the installed copy, then points the one Play shortcut at it.
func cleanupLegacy(dst string) {
	if runtime.GOOS != "windows" {
		return
	}
	flag := filepath.Join(appRoot(), "single_copy_v1.txt")
	if _, err := os.Stat(flag); err == nil {
		return
	}
	os.Remove(filepath.Join(appRoot(), "KiingsCourtGC.exe"))
	ps := `$d=[Environment]::GetFolderPath('Desktop');Remove-Item (Join-Path $d 'Kiings Court GC.lnk') -ErrorAction SilentlyContinue`
	hidden("powershell", "-NoProfile", "-NonInteractive", "-Command", ps).Run()
	if _, err := makeShortcut(dst, "--play", "Play Kiing's Court GC"); err != nil {
		logf("launcher: play shortcut: %v", err)
		return
	}
	os.WriteFile(flag, []byte("ok"), 0o644)
}

// makeShortcuts puts a Desktop and Start-menu shortcut on Windows, once.
func makeShortcuts(dst string) {
	if runtime.GOOS != "windows" {
		return
	}
	flag := filepath.Join(appRoot(), "shortcuts_made.txt")
	if _, err := os.Stat(flag); err == nil {
		return
	}
	ps := `$w=New-Object -ComObject WScript.Shell;` +
		`foreach($d in @([Environment]::GetFolderPath('Programs'))){` +
		`$s=$w.CreateShortcut((Join-Path $d 'Kiings Court GC.lnk'));$s.TargetPath='` + strings.ReplaceAll(dst, "'", "''") + `';` +
		`$s.WorkingDirectory='` + strings.ReplaceAll(filepath.Dir(dst), "'", "''") + `';$s.Save()}`
	if err := hidden("powershell", "-NoProfile", "-NonInteractive", "-Command", ps).Run(); err != nil {
		logf("launcher: shortcuts: %v", err)
		return
	}
	os.WriteFile(flag, []byte("ok"), 0o644)
}

// removeOldCopies deletes stray copies of this app that are not the installed one: the copy that just
// handed over to us, plus Kiing's Court GC .exe files left on the Desktop or in Downloads. Windows only.
// The old process may still be exiting, so locked files are retried for a short while.
func removeOldCopies(dst string) {
	if runtime.GOOS != "windows" {
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	isOurs := func(p string) bool {
		n := strings.ToLower(filepath.Base(p))
		if !strings.HasSuffix(n, ".exe") || strings.Contains(n, "installer") || strings.Contains(n, "setup") {
			return false
		}
		n = strings.NewReplacer("'", "", " ", "", "_", "", "-", "").Replace(n)
		if !strings.HasPrefix(n, "kiingscourtgc") {
			return false
		}
		st, err := os.Stat(p)
		return err == nil && st.Size() > 5<<20
	}
	cands := map[string]bool{}
	if old := os.Getenv("KC_OLDCOPY"); old != "" && !samePath(old, dst) && isOurs(old) {
		cands[old] = true
	}
	for _, d := range []string{"Desktop", "Downloads", filepath.Join("OneDrive", "Desktop")} {
		ents, _ := os.ReadDir(filepath.Join(home, d))
		for _, e := range ents {
			p := filepath.Join(home, d, e.Name())
			if !e.IsDir() && !samePath(p, dst) && isOurs(p) {
				cands[p] = true
			}
		}
	}
	for try := 0; try < 12 && len(cands) > 0; try++ {
		for p := range cands {
			if err := os.Remove(p); err == nil || os.IsNotExist(err) {
				logf("launcher: removed old copy %s", p)
				delete(cands, p)
			}
		}
		if len(cands) > 0 {
			time.Sleep(2 * time.Second)
		}
	}
}
