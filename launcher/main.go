package main

// Kiing's Court GameCube Edition installer: a small local web app shown in its own window.

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed ui/index.html ui/intro.css ui/intro.js ui/fonts ui/three.min.js ui/store3d.js ui/ball3d.js ui/court3d.js ui/shoe3d.js ui/ps5.png ui/store/model ui/store/courts
var uiFS embed.FS

//go:embed assets/patchnotes.md assets/GNZE69.ini assets/GCPadNew_DualSense.ini assets/courts.kcp assets/jersfix.bin assets/hair.bin assets/clothes_1.bin assets/clothes_2.bin assets/courtfloors.bin assets/sky.bin assets/hoops.bin assets/balls100.kcb assets/balls100.json assets/outfits.kcc assets/legends.json assets/moves_catalog.json assets/skintone.bin assets/skintone_extra.bin assets/loadscreen.bin assets/hud.bin assets/xateams_logos.bin assets/xaports_faces.bin assets/xaports_stock.bin assets/sfx_hud.bin assets/sfx_cour.bin assets/texpack assets/texpack_xbox
var assetFS embed.FS

var version = "GC 1.0 TEST 75"
var logger *log.Logger

var (
	lifeMu   sync.Mutex
	lastPing = time.Now()
	byeAt    time.Time
)

func logf(f string, a ...any) {
	if logger != nil {
		logger.Printf(f, a...)
	}
}

func dataDir() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = os.TempDir()
	}
	d = filepath.Join(d, "KiingCourtGC")
	os.MkdirAll(d, 0o755)
	return d
}

func jsonOut(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func saveLast(c Choice) {
	b, _ := json.MarshalIndent(c, "", " ")
	os.WriteFile(filepath.Join(dataDir(), "last.json"), b, 0o644)
}
func loadLast() *Choice {
	b, err := os.ReadFile(filepath.Join(dataDir(), "last.json"))
	if err != nil {
		return nil
	}
	var c Choice
	if json.Unmarshal(b, &c) != nil {
		return nil
	}
	return &c
}

func main() {
	lf, _ := os.Create(filepath.Join(dataDir(), "install_log.txt"))
	logger = log.New(lf, "", log.LstdFlags)
	if launcherBoot() { // installed itself / opened the installed copy: this one is done
		return
	}
	playMode := len(os.Args) > 1 && os.Args[1] == "--play"

	sub, _ := fs.Sub(uiFS, "ui")
	mux := http.NewServeMux()
	fsrv := http.FileServer(http.FS(sub))
	mux.HandleFunc("/api/prefs", prefsHandler)
	registerXbox(mux)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			raw, err := uiFS.ReadFile("ui/index.html")
			if err == nil {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Header().Set("Cache-Control", "no-store")
				w.Write(indexWithPrefs(raw))
				return
			}
		}
		fsrv.ServeHTTP(w, r)
	})
	mux.HandleFunc("/api/patchnotes", func(w http.ResponseWriter, r *http.Request) {
		b, _ := assetFS.ReadFile("assets/patchnotes.md")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write(b)
	})
	registerOffline(mux)
	// Controls, textures and graphics are set up as soon as the launcher opens (before any game), if Dolphin is installed.
	if _, err := os.Stat(dolphinHome()); err == nil {
		go func() {
			tuneDolphin()
			defer writeSetupCheck()
			refreshCopy()
			// bring the game copy up to date (ratings, looks) now, unless a game is already running
			if g := gameCopy(); g != "" && atomic.LoadInt32(&dolphinUp) == 0 {
				if err := applyPicks(g); err != nil {
					logf("startup picks: %v", err)
				}
			}
		}()
	} else {
		go writeSetupCheck()
	}
	mux.HandleFunc("/api/launcher/status", func(w http.ResponseWriter, r *http.Request) { jsonOut(w, lnch.snapshot()) })
	registerFpRoutes(mux)
	// Check for update now (button in the app) and install it on request.
	mux.HandleFunc("/api/launcher/check", func(w http.ResponseWriter, r *http.Request) { checkLauncher(); jsonOut(w, lnch.snapshot()) })
	mux.HandleFunc("/api/launcher/update", func(w http.ResponseWriter, r *http.Request) {
		checkLauncher()
		s := lnch.snapshot()
		if !s.Available {
			jsonOut(w, map[string]any{"ok": false, "note": "You are on the latest build."})
			return
		}
		if engineActive() {
			jsonOut(w, map[string]any{"ok": false, "note": "Finish or close your game first, then update."})
			return
		}
		go func() {
			time.Sleep(600 * time.Millisecond)
			p, err := fetchNewApp(s.URL, s.SHA)
			if err != nil {
				logf("launcher: manual update download failed: %v", err)
				return
			}
			if err := swapAppAndRestart(p); err != nil {
				logf("launcher: manual update install failed: %v", err)
			}
		}()
		jsonOut(w, map[string]any{"ok": true, "note": "Updating to build " + strconv.Itoa(s.Latest) + ". The app will restart by itself."})
	})
	mux.HandleFunc("/api/info", func(w http.ResponseWriter, r *http.Request) {
		tb, termsErr := os.ReadFile(filepath.Join(dataDir(), "terms_ok"))
		jsonOut(w, map[string]any{"version": version, "os": runtime.GOOS, "play": playMode, "terms": termsErr == nil && string(tb) == termsVersion})
	})
	mux.HandleFunc("/api/terms", func(w http.ResponseWriter, r *http.Request) {
		os.WriteFile(filepath.Join(dataDir(), "terms_ok"), []byte(termsVersion), 0o644)
		jsonOut(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/api/detect", func(w http.ResponseWriter, r *http.Request) {
		jsonOut(w, detect(r.URL.Query().Get("iso"), r.URL.Query().Get("dolphin")))
	})
	mux.HandleFunc("/api/quickgame", func(w http.ResponseWriter, r *http.Request) {
		jsonOut(w, map[string]string{"path": quickGame()})
	})
	mux.HandleFunc("/api/opengames", func(w http.ResponseWriter, r *http.Request) {
		opener := "xdg-open"
		switch runtime.GOOS {
		case "darwin":
			opener = "open"
		case "windows":
			opener = "explorer"
		}
		exec.Command(opener, gamesDir()).Start()
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("/api/browse", func(w http.ResponseWriter, r *http.Request) {
		jsonOut(w, map[string]string{"path": browse(r.URL.Query().Get("kind"))})
	})
	mux.HandleFunc("/api/install", func(w http.ResponseWriter, r *http.Request) {
		var c Choice
		if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if err := startInstall(c); err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
		jsonOut(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) { jsonOut(w, getStatus()) })
	mux.HandleFunc("/api/play", func(w http.ResponseWriter, r *http.Request) {
		ok, note, err := playGame(r.URL.Query().Get("mode"), r.URL.Query().Get("unlock"))
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		jsonOut(w, map[string]any{"ok": ok, "note": note})
	})
	mux.HandleFunc("/api/unlock", func(w http.ResponseWriter, r *http.Request) {
		l := loadLast()
		jsonOut(w, map[string]any{"unlock": lockDefaults || l == nil || !l.Grind})
	})
	mux.HandleFunc("/api/openurl", func(w http.ResponseWriter, r *http.Request) {
		if u := r.URL.Query().Get("u"); strings.HasPrefix(u, "https://") {
			openExternal(u)
		}
		jsonOut(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/api/openfolder", func(w http.ResponseWriter, r *http.Request) {
		openFolder(appRoot())
		jsonOut(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/api/log", func(w http.ResponseWriter, r *http.Request) {
		b, _ := os.ReadFile(filepath.Join(dataDir(), "install_log.txt"))
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write(b)
	})
	mux.HandleFunc("/api/ping", func(w http.ResponseWriter, r *http.Request) {
		lifeMu.Lock()
		lastPing = time.Now()
		byeAt = time.Time{}
		lifeMu.Unlock()
		jsonOut(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/api/bye", func(w http.ResponseWriter, r *http.Request) {
		lifeMu.Lock()
		byeAt = time.Now()
		lifeMu.Unlock()
	})
	registerOnline(mux)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fatalBox("Could not start: " + err.Error())
		return
	}
	url := fmt.Sprintf("http://%s/", ln.Addr().String())
	logf("serving %s (app build %d)", url, appBuild)
	go func() {
		selfNote = selfTest()
		logf("selftest: %q", selfNote)
		uploadLog("startup")
		go launcherWatch()
		go allowDolphinFirewall() // one Windows prompt at startup, so no firewall pop-ups appear later in a match
		// get the Kiing's Court engine ready in the background, so online play never has to wait for it
		if loadLast() != nil {
			ensureEngine()
		}
	}()
	go http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if x := recover(); x != nil {
				logf("server: %s crashed: %v\n%s", r.URL.Path, x, debug.Stack())
				http.Error(w, "Something broke in the launcher ("+r.URL.Path+"). Use Send log so I can see it.", 500)
			}
		}()
		mux.ServeHTTP(w, r)
	}))
	if os.Getenv("KC_NO_UI") == "" {
		openUI(url)
	} else {
		fmt.Println(url)
	}
	for {
		time.Sleep(time.Second)
		lifeMu.Lock()
		quiet := time.Since(lastPing) > 60*time.Second
		closed := !byeAt.IsZero() && time.Since(byeAt) > 4*time.Second
		lifeMu.Unlock()
		if getStatus().Running {
			continue
		}
		if (quiet || closed) && os.Getenv("KC_NO_UI") == "" {
			logf("window closed, exiting")
			return
		}
	}
}
