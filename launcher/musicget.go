package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

// Song packs are not inside the launcher (they are tens of megabytes). They are downloaded on request from the
// project's "music-packs" release and unpacked into appRoot()/musicpacks/<pack>/.
const packBase = "https://github.com/KiingMoo/kiings-court-dolphin/releases/download/music-packs/"

var packNames = map[string]bool{"copyright-free": true, "2026-mix": true}

var packBusy atomic.Int32

func fetchPack(name string) error {
	if !packNames[name] {
		return fmt.Errorf("unknown pack")
	}
	if packNeedsConsent(name) && !mixConsent() {
		return fmt.Errorf("agreement needed")
	}
	cl := &http.Client{Timeout: 20 * time.Minute}
	resp, err := cl.Get(packBase + name + ".zip")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("download failed (%s)", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 400<<20))
	if err != nil {
		return err
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	dir := filepath.Join(appRoot(), "musicpacks", name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	n := 0
	for _, zf := range zr.File {
		base := strings.ToLower(filepath.Base(zf.Name))
		if zf.FileInfo().IsDir() || !strings.HasSuffix(base, ".asf") || strings.ContainsAny(base, "/\\") {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			return err
		}
		b, err := io.ReadAll(io.LimitReader(rc, 64<<20))
		rc.Close()
		if err != nil || len(b) < 1000 || string(b[:4]) != "SCHl" {
			return fmt.Errorf("bad song file %s", base)
		}
		if err := os.WriteFile(filepath.Join(dir, base), b, 0o644); err != nil {
			return err
		}
		n++
	}
	if n == 0 {
		return fmt.Errorf("pack had no songs")
	}
	return nil
}

// musicGetHandler: POST ?pack=<name> downloads the pack (waits until done), returns {"ok":true} or an error.
func musicGetHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "post only", 405)
		return
	}
	if !packBusy.CompareAndSwap(0, 1) {
		http.Error(w, "a download is already running", 409)
		return
	}
	defer packBusy.Store(0)
	if err := fetchPack(r.URL.Query().Get("pack")); err != nil {
		http.Error(w, err.Error(), 502)
		return
	}
	jsonOut(w, map[string]bool{"ok": true})
}
