package main

// Xbox cross-play: builds everything from the player's own game file. The app downloads the matching
// cross-play Dolphin, makes a standard-look copy of the game (the same for every player, so two computers and an
// Xbox hold the same data) and opens that Dolphin on it. Nothing from the game is ever downloaded.

import (
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

const xboxBase = "https://github.com/KiingMoo/kiings-court-dolphin/releases/download/xbox-crossplay-beta/"

var xboxDone = "Ready."

var xb struct {
	sync.Mutex
	Busy  bool   `json:"busy"`
	Ready bool   `json:"ready"`
	Msg   string `json:"msg"`
}

func xboxDir() string  { return filepath.Join(appRoot(), "Crossplay") }
func xboxGame() string { return filepath.Join(xboxDir(), "Game", "KiingsCourt_CrossPlay.iso") }
func xboxMark() string { return filepath.Join(xboxDir(), "Game", "build.txt") }

func xboxExe() string {
	if runtime.GOOS == "darwin" {
		return filepath.Join(xboxDir(), "Dolphin.app", "Contents", "MacOS", "Dolphin")
	}
	return filepath.Join(xboxDir(), "Dolphin.exe")
}

func xboxReady() bool {
	b, err := os.ReadFile(xboxMark())
	if err != nil || strings.TrimSpace(string(b)) != copyMark() {
		return false
	}
	_, e1 := os.Stat(xboxGame())
	_, e2 := os.Stat(xboxExe())
	return e1 == nil && e2 == nil
}

// xboxMusic is the player's chosen song pack, or "" when it is not on this computer.
func xboxMusic() string {
	m := loadPicks().Music
	if m == "" || m == "original" || strings.ContainsAny(m, "/\\.") || (packNeedsConsent(m) && !mixConsent()) {
		return ""
	}
	ents, _ := os.ReadDir(packDir(m))
	for _, e := range ents {
		if strings.HasSuffix(strings.ToLower(e.Name()), ".asf") {
			return m
		}
	}
	return ""
}

func xboxSay(s string) { xb.Lock(); xb.Msg = s; xb.Unlock() }

func xboxBuild() error {
	asset := map[string]string{"windows": "KiingsCourt-XboxCrossplay-Windows.zip", "darwin": "KiingsCourt-XboxCrossplay-Mac.zip"}[runtime.GOOS]
	if asset == "" {
		return errors.New("This button works on Windows and Mac. On Linux use the cross-play download.")
	}
	l := loadLast()
	if l == nil || l.ISO == "" {
		return errors.New("Run the installer first and pick your own NBA Street Vol. 2 game.")
	}
	if _, err := os.Stat(l.ISO); err != nil {
		return errors.New("Your game file moved. Run the installer again and pick it.")
	}
	if err := os.MkdirAll(filepath.Join(xboxDir(), "Game"), 0o755); err != nil {
		return err
	}
	if fb, e := freeBytes(appRoot()); e == nil && fb < 4<<30 {
		return errors.New("Not enough free space. This needs about 4 GB free.")
	}
	if _, err := os.Stat(xboxExe()); err != nil {
		xboxSay("Downloading the cross-play Dolphin...")
		arc := filepath.Join(appRoot(), "crossplay_download.zip")
		defer os.Remove(arc)
		if err := download(xboxBase+asset, arc, 0, 0, "Downloading"); err != nil {
			return err
		}
		xboxSay("Unpacking...")
		var cmd *exec.Cmd
		if runtime.GOOS == "darwin" {
			cmd = hidden("ditto", "-x", "-k", arc, xboxDir()) // keeps the app's links and permissions
		} else {
			cmd = hidden("tar", "-xf", arc, "-C", xboxDir())
		}
		if b, err := cmd.CombinedOutput(); err != nil {
			logf("crossplay unpack: %v %s", err, b)
			return errors.New("Could not unpack the cross-play Dolphin.")
		}
		if _, err := os.Stat(xboxExe()); err != nil {
			return errors.New("The cross-play download did not contain Dolphin.")
		}
	}
	xboxSay("Making your cross-play copy of the game. This takes a minute or two...")
	src, tmp := l.ISO, filepath.Join(xboxDir(), "Game", "unpacked.tmp")
	defer os.Remove(tmp)
	low := strings.ToLower(src)
	if strings.HasSuffix(low, ".ciso") {
		if err := cisoToISO(src, tmp); err != nil {
			return err
		}
		src = tmp
	} else if ext := filepath.Ext(low); (ext != ".iso" && ext != ".gcm") || strings.Contains(low, ".nkit") {
		tool := dolphinTool()
		if tool == "" {
			return errors.New("Pick a plain .iso or .ciso copy of your game in the installer.")
		}
		if b, err := hidden(tool, "convert", "-i", src, "-o", tmp, "-f", "iso").CombinedOutput(); err != nil {
			logf("crossplay convert: %v %s", err, b)
			return errors.New("Could not unpack your game file.")
		}
		src = tmp
	}
	os.Remove(xboxMark())
	if err := buildPatchedGame(src, xboxGame(), currentKCP(appRoot()), func(float64) {}); err != nil {
		return err
	}
	// The standard look for everyone, plus the player's own menu music when that song pack is already on this
	// computer (it is never downloaded here). The Xbox gets this same file, so both sides hold the same songs.
	pk := canonicalPicks()
	music := "" // the cross-play file always holds the game's original songs, so every player and the Xbox hold the same game
	pk.Music = music
	if err := applyPicksWith(xboxGame(), pk); err != nil {
		return err
	}
	if err := xboxSettings(); err != nil {
		return err
	}
	if music != "" {
		xboxDone = "Ready, with your " + music + " songs."
	} else {
		xboxDone = "Ready, with the standard songs."
	}
	return os.WriteFile(xboxMark(), []byte(copyMark()), 0o644)
}

// xboxSettings points the cross-play Dolphin at its game and gives it the current codes and textures.
func xboxSettings() error {
	user := filepath.Join(xboxDir(), "User")
	ini := filepath.Join(user, "Config", "Dolphin.ini")
	for _, s := range [][3]string{
		{"General", "ISOPaths", "1"}, {"General", "ISOPath0", filepath.Dir(xboxGame())},
		{"Core", "EnableCheats", "True"}, {"NetPlay", "TraversalChoice", "traversal"},
		{"Interface", "OnScreenDisplayMessages", "False"}, {"Interface", "UsePanicHandlers", "False"},
	} {
		if err := setIni(ini, s[0], s[1], s[2]); err != nil {
			return err
		}
	}
	if err := writeGameIniStd(xboxDir(), true); err != nil {
		return err
	}
	tex := filepath.Join(user, "Load", "Textures", "GNZE69")
	if err := os.MkdirAll(tex, 0o755); err != nil {
		return err
	}
	for name, b := range texturePack() {
		if err := os.WriteFile(filepath.Join(tex, name), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func registerXbox(mux *http.ServeMux) {
	state := func(w http.ResponseWriter) {
		xb.Lock()
		defer xb.Unlock()
		jsonOut(w, map[string]any{"busy": xb.Busy, "ready": !xb.Busy && xboxReady(), "msg": xb.Msg, "os": runtime.GOOS})
	}
	mux.HandleFunc("/api/xbox/status", func(w http.ResponseWriter, r *http.Request) { state(w) })
	mux.HandleFunc("/api/xbox/build", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			xb.Lock()
			if !xb.Busy {
				xb.Busy, xb.Msg = true, "Starting..."
				go func() {
					err := xboxBuild()
					xb.Lock()
					defer xb.Unlock()
					xb.Busy, xb.Msg = false, xboxDone
					if err != nil {
						logf("crossplay: %v", err)
						xb.Msg = err.Error()
					}
				}()
			}
			xb.Unlock()
		}
		state(w)
	})
	mux.HandleFunc("/api/xbox/open", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && xboxReady() {
			args := []string{}
			if runtime.GOOS == "darwin" {
				args = []string{"-u", filepath.Join(xboxDir(), "User")}
			}
			cmd := exec.Command(xboxExe(), args...)
			cmd.Dir = xboxDir()
			if err := cmd.Start(); err != nil {
				xboxSay("Could not open Dolphin: " + err.Error())
			} else {
				xboxSay("Cross-play Dolphin is open. Choose Tools, then Start NetPlay or Browse NetPlay Sessions.")
			}
		}
		state(w)
	})
	mux.HandleFunc("/api/xbox/show", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && xboxReady() {
			var cmd *exec.Cmd
			if runtime.GOOS == "darwin" {
				cmd = exec.Command("open", "-R", xboxGame())
			} else {
				cmd = exec.Command("explorer", "/select,", xboxGame())
			}
			_ = cmd.Start()
		}
		state(w)
	})
}
