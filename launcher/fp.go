package main

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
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
	// Hash only what the game uses (disc header, file table, every file's bytes in disc order), so two copies of the same
	// game that differ only in unused padding (a .ciso or .rvz unpacked versus a plain .iso) still match.
	if fst, ferr := readFST(f); ferr == nil {
		hdr := make([]byte, 0x2440)
		f.ReadAt(hdr, 0)
		h.Write(hdr)
		fstOff, fstSize := int64(0), int64(0)
		b := make([]byte, 8)
		if _, e := f.ReadAt(b, 0x424); e == nil {
			fstOff = int64(uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3]))
			fstSize = int64(uint32(b[4])<<24 | uint32(b[5])<<16 | uint32(b[6])<<8 | uint32(b[7]))
		}
		if _, e := io.Copy(h, io.NewSectionReader(f, fstOff, fstSize)); e != nil {
			return "", e
		}
		names := make([]string, 0, len(fst))
		for n := range fst {
			names = append(names, n)
		}
		sort.Slice(names, func(i, j int) bool { return fst[names[i]].off < fst[names[j]].off })
		for _, n := range names {
			if _, e := io.Copy(h, io.NewSectionReader(f, fst[n].off, fst[n].size)); e != nil {
				return "", e
			}
		}
	} else if _, err := io.Copy(h, f); err != nil {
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
			if err := rebuildPatched(l.ISO, out, root); err != nil {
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

// rebuildPatched makes a fresh patched copy from the player's original game in any supported format
// (.iso/.gcm directly; .ciso unpacked first; .rvz/.wia/.gcz/.nkit through Dolphin's converter).
func rebuildPatched(orig, out, root string) error {
	src := orig
	low := strings.ToLower(orig)
	tmp := ""
	ext := filepath.Ext(low)
	if ext == ".ciso" {
		tmp = filepath.Join(root, "unpacked.tmp.iso")
		os.Remove(tmp)
		if e := cisoToISO(orig, tmp); e != nil {
			os.Remove(tmp)
			return e
		}
		src = tmp
	} else if (ext != ".iso" && ext != ".gcm") || strings.Contains(low, ".nkit") {
		tool := dolphinTool()
		if tool == "" {
			return errors.New("no Dolphin converter for a compressed game")
		}
		tmp = filepath.Join(root, "unpacked.tmp.iso")
		os.Remove(tmp)
		if outb, e := hidden(tool, "convert", "-i", orig, "-o", tmp, "-f", "iso").CombinedOutput(); e != nil {
			os.Remove(tmp)
			return fmt.Errorf("convert: %v %s", e, outb)
		}
		src = tmp
	}
	err := buildPatchedGame(src, out, currentKCP(root), nil)
	if tmp != "" {
		os.Remove(tmp)
	}
	return err
}
