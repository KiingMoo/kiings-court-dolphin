package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

type Choice struct {
	ISO     string `json:"iso"`
	Dolphin string `json:"dolphin"` // optional: a Dolphin.exe the player picked
	Patched string `json:"patched"` // the Kiing's Court copy of the game that Play launches
	Grind   bool   `json:"grind"`   // true = player chose to earn the unlocks; default is everything unlocked
}

type Step struct {
	Name  string `json:"name"`
	State string `json:"state"` // todo | run | done
}

type Status struct {
	Running bool    `json:"running"`
	Done    bool    `json:"done"`
	Percent float64 `json:"percent"`
	Stage   string  `json:"stage"`
	Detail  string  `json:"detail"`
	Error   string  `json:"error"`
	Note    string  `json:"note"`
	Version string  `json:"version"`
	Steps   []Step  `json:"steps"`
}

var (
	stMu sync.Mutex
	st   Status
)

var stepNames = []string{"Checking your game", "Getting Dolphin", "Setting up Dolphin", "Adding the Kiing's Court changes", "Online play and firewall", "Final touches"}

func setStage(i int, label string) {
	stMu.Lock()
	defer stMu.Unlock()
	st.Stage = label
	st.Detail = ""
	for k := range st.Steps {
		switch {
		case k < i:
			st.Steps[k].State = "done"
		case k == i:
			st.Steps[k].State = "run"
		default:
			st.Steps[k].State = "todo"
		}
	}
}
func setPct(p float64) {
	stMu.Lock()
	if p > st.Percent {
		st.Percent = p
	}
	stMu.Unlock()
}
func setDetail(s string) { stMu.Lock(); st.Detail = s; stMu.Unlock() }
func fail(err error) {
	logf("install failed: %v", err)
	stMu.Lock()
	st.Error, st.Running = err.Error(), false
	stMu.Unlock()
}
func getStatus() Status {
	stMu.Lock()
	defer stMu.Unlock()
	s := st
	s.Steps = append([]Step(nil), st.Steps...)
	return s
}

func startInstall(c Choice) error {
	stMu.Lock()
	if st.Running {
		stMu.Unlock()
		return errors.New("already installing")
	}
	st = Status{Running: true}
	for _, n := range stepNames {
		st.Steps = append(st.Steps, Step{n, "todo"})
	}
	stMu.Unlock()
	go func() {
		if err := doInstall(c); err != nil {
			fail(err)
		}
	}()
	return nil
}

func doInstall(c Choice) error {
	if runtime.GOOS == "linux" {
		return errors.New("This test build is for Windows and Mac. The Linux version is coming.")
	}
	root := appRoot()
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	// 1. game
	setStage(0, "Checking your game")
	setPct(1)
	if c.ISO == "" {
		return errors.New("No game file was chosen.")
	}
	if s, note := gameCheck(c.ISO); s != "ok" {
		return errors.New(note)
	}
	// 2. Dolphin
	setStage(1, "Getting Dolphin")
	dolDir := dolphinHome()
	ver := ""
	var err error
	if c.Dolphin != "" {
		ver = "manual"
		err = adoptDolphin(c.Dolphin, dolDir)
	} else {
		ver, err = getNewestDolphin(root)
	}
	if err != nil {
		return err
	}
	if _, e := os.Stat(privateDolphin()); e != nil {
		return errors.New("Dolphin did not end up where expected. Press Back and use Pick it myself to choose your own Dolphin.exe.")
	}
	os.WriteFile(filepath.Join(root, "dolphin_version.txt"), []byte(ver), 0o644)
	stMu.Lock()
	st.Version = ver
	stMu.Unlock()
	setPct(80)
	// 3. private settings folder
	setStage(2, "Setting up Dolphin")
	user := filepath.Join(dolDir, "User")
	for _, d := range []string{filepath.Join(user, "Config"), filepath.Join(user, "GameSettings")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	if runtime.GOOS == "windows" {
		os.WriteFile(filepath.Join(dolDir, "portable.txt"), []byte(""), 0o644)
	}
	setPct(84)
	// 4. patch and controller
	setStage(3, "Adding the Kiing's Court changes")
	if runtime.GOOS == "windows" { // the controller layout names Windows input devices
		for src, dst := range map[string]string{
			"assets/GCPadNew_DualSense.ini": filepath.Join(user, "Config", "GCPadNew.ini"),
		} {
			b, _ := assetFS.ReadFile(src)
			if err := os.WriteFile(dst, b, 0o644); err != nil {
				return err
			}
		}
	}
	grind := false
	if l := loadLast(); l != nil {
		grind = l.Grind
	}
	if err := writeGameIni(dolDir, !grind); err != nil {
		return err
	}
	ini := filepath.Join(user, "Config", "Dolphin.ini")
	for _, s := range [][3]string{
		{"Core", "EnableCheats", "True"}, {"General", "ISOPaths", "1"}, {"General", "ISOPath0", filepath.Dir(c.ISO)},
		{"AutoUpdate", "UpdateTrack", ""}, {"Analytics", "Enabled", "False"}, {"Analytics", "PermissionAsked", "True"},
	} {
		if err := setIni(ini, s[0], s[1], s[2]); err != nil {
			return err
		}
	}
	setPct(86)
	// 4b. Kiing's Court art: a patched COPY of the game (the original is never touched)
	patched := ""
	{
		kcp := currentKCP(root)
		if fb, e := freeBytes(root); e == nil && fb < 4<<30 {
			return errors.New("Not enough free space. The installer needs about 4 GB free on this computer to make your Kiing's Court copy of the game.")
		}
		out := filepath.Join(root, "KiingsCourt_GNZE69.iso")
		src := c.ISO
		low := strings.ToLower(src)
		tmpISO := ""
		if filepath.Ext(low) == ".ciso" {
			setDetail("Your game is a .ciso file. Unpacking a plain copy first. This takes a minute.")
			tmpISO = filepath.Join(root, "unpacked.tmp.iso")
			os.Remove(tmpISO)
			if e := cisoToISO(c.ISO, tmpISO); e != nil {
				os.Remove(tmpISO)
				logf("ciso: %v", e)
				return e
			}
			src = tmpISO
		} else if ext := filepath.Ext(low); (ext != ".iso" && ext != ".gcm") || strings.Contains(low, ".nkit") {
			// compressed or trimmed game: let Dolphin's own converter make a plain image first
			setDetail("Your game is a compressed file. Unpacking a plain copy first. This takes a few minutes.")
			tool := dolphinTool()
			if tool == "" {
				return errors.New("This Dolphin does not include its game converter, so your compressed game cannot get the new art. Pick a plain .iso or .ciso copy of the game instead.")
			}
			tmpISO = filepath.Join(root, "unpacked.tmp.iso")
			os.Remove(tmpISO)
			cmd := hidden(tool, "convert", "-i", c.ISO, "-o", tmpISO, "-f", "iso")
			if outb, e := cmd.CombinedOutput(); e != nil {
				os.Remove(tmpISO)
				logf("convert: %v %s", e, outb)
				return errors.New("Dolphin could not unpack your game file. Please pick a different copy of NBA Street Vol. 2 (a plain .iso works best).")
			}
			src = tmpISO
		}
		setDetail("Making your Kiing's Court copy of the game. This takes a minute.")
		err := buildPatchedGame(src, out, kcp, func(f float64) { setPct(86 + f*10) })
		if tmpISO != "" {
			os.Remove(tmpISO)
		}
		if err != nil {
			return err
		}
		patched = out
		if aerr := applyPicks(out); aerr != nil {
			logf("picks: %v", aerr)
		}
	}
	setPct(88)
	// 5. firewall
	setStage(4, "Letting online play through your firewall")
	if runtime.GOOS == "windows" {
		setDetail("Windows may ask for permission. Please click Yes.")
	}
	if ok, note := allowFirewall(privateDolphin()); !ok {
		stMu.Lock()
		st.Note = note
		stMu.Unlock()
	}
	setPct(95)
	// 6. launcher + shortcut
	setStage(5, "Final touches")
	self, _ := os.Executable()
	dst := filepath.Join(root, "KiingsCourtGC.exe")
	if runtime.GOOS != "windows" {
		dst = self // on a Mac the app stays where it is; no copy or shortcut is needed
	}
	if !strings.EqualFold(self, dst) {
		if err := copyFile(self, dst); err != nil {
			logf("copy self: %v", err)
			dst = self
		}
	}
	if _, err := makeShortcut(dst, "--play", "Play Kiing's Court GC"); err != nil {
		logf("shortcut: %v", err)
	}
	saveLast(Choice{ISO: c.ISO, Patched: patched, Grind: grind})
	stMu.Lock()
	for k := range st.Steps {
		st.Steps[k].State = "done"
	}
	st.Percent, st.Done, st.Running, st.Stage, st.Detail = 100, true, false, "All done", ""
	stMu.Unlock()
	return nil
}

func getNewestDolphin(root string) (string, error) {
	v, online := fetchNewest()
	if runtime.GOOS == "darwin" {
		return getDolphinMac(root, v, online)
	}
	if _, err := os.Stat(privateDolphin()); err == nil && installedVersion() == v {
		return v, nil
	}
	if !online {
		return "", errors.New("The installer could not reach the internet to download Dolphin. Connect to the internet and try again, or go Back and press Pick it myself to use a Dolphin you already have.")
	}
	url := fmt.Sprintf("https://dl.dolphin-emu.org/releases/%s/dolphin-%s-x64.7z", v, v)
	arc := filepath.Join(root, "dolphin.7z")
	if err := download(url, arc, 3, 62, "Downloading Dolphin "+v); err != nil {
		return "", fmt.Errorf("could not download Dolphin (%v). Web address: %s. You can go Back, press Manual download, then Pick it myself", err, url)
	}
	setStage(1, "Unpacking Dolphin")
	if err := unpack(arc, root, 62, 78); err != nil {
		return "", err
	}
	os.Remove(arc)
	return v, nil
}

func download(url, dest string, p0, p1 float64, label string) error {
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		last = downloadOnce(url, dest, p0, p1, label, attempt > 0)
		if last == nil {
			return nil
		}
		logf("download attempt %d: %v", attempt+1, last)
		time.Sleep(2 * time.Second)
	}
	return last
}

func downloadOnce(url, dest string, p0, p1 float64, label string, resume bool) error {
	var have int64
	if resume {
		if fi, err := os.Stat(dest); err == nil {
			have = fi.Size()
		}
	} else {
		os.Remove(dest)
	}
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", "KiingsCourtGC")
	if have > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
	}
	client := &http.Client{Transport: &http.Transport{ResponseHeaderTimeout: 30 * time.Second}}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	switch resp.StatusCode {
	case 200:
		have = 0
		flags = os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	case 206:
	default:
		return fmt.Errorf("server said %s", resp.Status)
	}
	total := have + resp.ContentLength
	f, err := os.OpenFile(dest, flags, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	buf := make([]byte, 256<<10)
	start, lastUp, got := time.Now(), time.Now(), int64(0)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				return werr
			}
			got += int64(n)
		}
		if time.Since(lastUp) > 150*time.Millisecond || rerr != nil {
			lastUp = time.Now()
			done := have + got
			setStage(1, label)
			if resp.ContentLength > 0 {
				setPct(p0 + (p1-p0)*float64(done)/float64(total))
				sp := float64(got) / (1 << 20) / maxf(0.2, time.Since(start).Seconds())
				left := 0
				if sp > 0.01 {
					left = int(float64(total-done) / (1 << 20) / sp)
				}
				setDetail(fmt.Sprintf("%.1f of %.1f MB   ·   %.1f MB/s   ·   about %s left", float64(done)/(1<<20), float64(total)/(1<<20), sp, human(left)))
			}
		}
		if rerr == io.EOF {
			return nil
		}
		if rerr != nil {
			return rerr
		}
	}
}

func maxf(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
func human(s int) string {
	if s < 60 {
		return fmt.Sprintf("%d sec", s)
	}
	return fmt.Sprintf("%d min", s/60+1)
}

// runCreep runs a command and nudges the progress bar while it works.
func runCreep(cmd *exec.Cmd, p0, p1 float64) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	cur := p0
	for {
		select {
		case err := <-done:
			return err
		case <-time.After(250 * time.Millisecond):
			if cur < p1-1 {
				cur += 0.4
			}
			setPct(cur)
		}
	}
}

func findDolphinExe(root string) string {
	var found string
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && strings.Count(p, string(os.PathSeparator))-strings.Count(root, string(os.PathSeparator)) > 3 {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.EqualFold(d.Name(), "Dolphin.exe") {
			found = p
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

func unpack(arc, root string, p0, p1 float64) error {
	tryTar := runCreep(hidden("tar", "-xf", arc, "-C", root), p0, p0+(p1-p0)/2)
	logf("tar: %v", tryTar)
	if findDolphinExe(root) == "" {
		z := filepath.Join(root, "7zr.exe")
		setDetail("Getting a small unpacking helper...")
		if err := download("https://www.7-zip.org/a/7zr.exe", z, p0, p0+2, "Getting an unpacking helper"); err != nil {
			return fmt.Errorf("could not unpack Dolphin automatically (%v). Go Back and use Manual download, then Pick it myself", err)
		}
		err := runCreep(hidden(z, "x", arc, "-o"+root, "-y"), p0+(p1-p0)/2, p1)
		logf("7zr: %v", err)
		os.Remove(z)
	}
	exe := findDolphinExe(root)
	if exe == "" {
		return errors.New("Could not unpack Dolphin automatically. Go Back, press Manual download, install Dolphin yourself, then press Pick it myself and choose Dolphin.exe")
	}
	want := filepath.Join(root, "Dolphin-x64")
	if dir := filepath.Dir(exe); !strings.EqualFold(dir, want) {
		if _, err := os.Stat(want); err != nil {
			return os.Rename(dir, want)
		}
	}
	return nil
}

func adoptDolphin(exe, dolDir string) error {
	src := filepath.Dir(exe)
	if strings.EqualFold(src, dolDir) {
		return nil
	}
	if _, err := os.Stat(exe); err != nil {
		return errors.New("That Dolphin.exe could not be found any more. Please pick it again.")
	}
	var n, total int
	filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			total++
		}
		return nil
	})
	setStage(1, "Copying your Dolphin")
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() && strings.EqualFold(d.Name(), "User") { // do not copy their personal Dolphin settings
			return filepath.SkipDir
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dolDir, rel), 0o755)
		}
		if err := copyFile(p, filepath.Join(dolDir, rel)); err != nil {
			return err
		}
		n++
		setPct(3 + 75*float64(n)/float64(maxi(1, total)))
		return nil
	})
	return err
}

func maxi(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	os.MkdirAll(filepath.Dir(dst), 0o755)
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// setIni sets key = value inside [section], creating the section or key if needed.
func setIni(path, section, key, value string) error {
	var lines []string
	if b, err := os.ReadFile(path); err == nil {
		lines = strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
		if len(lines) > 0 && lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
	}
	s := -1
	for i, l := range lines {
		if strings.TrimSpace(l) == "["+section+"]" {
			s = i
			break
		}
	}
	line := key + " = " + value
	if s < 0 {
		lines = append(lines, "["+section+"]", line)
	} else {
		end := len(lines)
		for i := s + 1; i < len(lines); i++ {
			if strings.HasPrefix(strings.TrimSpace(lines[i]), "[") {
				end = i
				break
			}
		}
		found := false
		for i := s + 1; i < end; i++ {
			t := strings.TrimSpace(lines[i])
			if strings.HasPrefix(t, key+" =") || strings.HasPrefix(t, key+"=") {
				lines[i], found = line, true
				break
			}
		}
		if !found {
			lines = append(lines[:end], append([]string{line}, lines[end:]...)...)
		}
	}
	return os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}
