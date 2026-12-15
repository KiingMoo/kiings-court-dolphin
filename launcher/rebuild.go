package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// A game copy made by an older build already holds that build's art, so newer art would be skipped.
// After an update the copy is made again from the player's own game file (which is never changed).

func copyBuildFile() string { return filepath.Join(dataDir(), "copy_build.txt") }

// copyMark names the launcher that made a game copy. A test build has its own mark, so it remakes the copy
// and its new art is not skipped over art that is already in there.
func copyMark() string { return strconv.Itoa(appBuild) + testStamp }

// tmpISOName gives every conversion its own temp file, so two jobs (the background refresh and an install) never fight over one.
func tmpISOName(root string) string {
	return filepath.Join(root, fmt.Sprintf("unpacked.%d.tmp.iso", time.Now().UnixNano()))
}

func markCopyBuild() { _ = os.WriteFile(copyBuildFile(), []byte(copyMark()), 0o644) }

func refreshCopy() {
	l := loadLast()
	if l == nil || l.ISO == "" || l.Patched == "" || atomic.LoadInt32(&dolphinUp) != 0 {
		return
	}
	if b, err := os.ReadFile(copyBuildFile()); err == nil && strings.TrimSpace(string(b)) == copyMark() {
		return
	}
	if _, err := os.Stat(l.ISO); err != nil {
		logf("update copy: the original game file is not there: %v", err)
		return
	}
	offMu.Lock()
	defer offMu.Unlock()
	root := filepath.Dir(l.Patched)
	src, tmp := l.ISO, tmpISOName(root)
	out := l.Patched + ".new"
	defer os.Remove(tmp)
	defer os.Remove(out)
	low := strings.ToLower(src)
	if strings.HasSuffix(low, ".ciso") {
		if err := cisoToISO(src, tmp); err != nil {
			logf("update copy: %v", err)
			return
		}
		src = tmp
	} else if ext := filepath.Ext(low); (ext != ".iso" && ext != ".gcm") || strings.Contains(low, ".nkit") {
		tool := dolphinTool()
		if tool == "" {
			logf("update copy: no converter for %s", ext)
			return
		}
		if b, err := hidden(tool, "convert", "-i", src, "-o", tmp, "-f", "iso").CombinedOutput(); err != nil {
			logf("update copy: convert: %v %s", err, b)
			return
		}
		src = tmp
	}
	if err := buildPatchedGame(src, out, currentKCP(root), func(float64) {}); err != nil {
		logf("update copy: %v", err)
		return
	}
	if err := replaceFile(out, l.Patched); err != nil {
		logf("update copy: %v", err)
		return
	}
	markCopyBuild()
}
