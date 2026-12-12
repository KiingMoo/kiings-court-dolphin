package main

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Game-file fingerprints: before an online match every player's launcher hashes its game copy and sends the hash to
// the server under the match's room. The host only starts when all hashes are identical, so mismatched game files
// (the cause of "desynced at frame 0") are caught before the game, not after it.

var curRoom atomic.Value // string: the room of the match being set up

func setCurRoom(r string) { curRoom.Store(r) }
func getCurRoom() string  { s, _ := curRoom.Load().(string); return s }

var fpMu sync.Mutex
var fpCached struct {
	path      string
	size, mod int64
	hash      string
}

func gameFingerprint(path string) (string, error) {
	fpMu.Lock()
	defer fpMu.Unlock()
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if fpCached.path == path && fpCached.size == st.Size() && fpCached.mod == st.ModTime().UnixNano() && fpCached.hash != "" {
		return fpCached.hash, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha1.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	sum := hex.EncodeToString(h.Sum(nil))
	fpCached.path, fpCached.size, fpCached.mod, fpCached.hash = path, st.Size(), st.ModTime().UnixNano(), sum
	return sum, nil
}

// postFingerprint hashes this player's game copy and sends it to the server for the current room.
func postFingerprint() {
	room := getCurRoom()
	l := loadLast()
	if room == "" || l == nil || l.Patched == "" {
		return
	}
	h, err := gameFingerprint(l.Patched)
	if err != nil {
		logf("fingerprint: %v", err)
		return
	}
	body, _ := json.Marshal(map[string]string{"room": room, "id": playerID(), "hash": h})
	cl := &http.Client{Timeout: 8 * time.Second}
	if r, err := cl.Post(onlineServer+"/fp", "text/plain", strings.NewReader(string(body))); err == nil {
		r.Body.Close()
	}
	logf("fingerprint %s sent for room %s", h[:8], room)
}

func registerFpRoutes(mux *http.ServeMux) {
	// rebuild this player's game copy from their original game, then put the standard look back in
	mux.HandleFunc("/api/online/fprepair", func(w http.ResponseWriter, r *http.Request) {
		l := loadLast()
		if l == nil || l.ISO == "" || engineActive() {
			jsonOut(w, map[string]any{"ok": false})
			return
		}
		go func() {
			root := appRoot()
			out := filepath.Join(root, "KiingsCourt_GNZE69.iso")
			if err := buildPatchedGame(l.ISO, out, currentKCP(root), nil); err != nil {
				logf("fingerprint repair: %v", err)
				return
			}
			l.Patched = out
			saveLast(*l)
			applyOnlinePicks(out)
			postFingerprint()
		}()
		jsonOut(w, map[string]any{"ok": true})
	})
}
