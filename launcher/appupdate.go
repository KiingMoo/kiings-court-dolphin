package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// appBuild is this app's own build number. The online server reports the newest build, and the app
// updates itself when the server's number is higher, so nobody has to reinstall for every change.
const appBuild = 64

// fetchNewApp downloads a new app exe, checks it really is a Windows program (and its checksum when
// the server gave one), and leaves it next to the current exe. It never touches the running app.
func fetchNewApp(url, sha string) (string, error) {
	if !strings.HasPrefix(url, "https://") {
		return "", errors.New("the update link is not a secure link")
	}
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	cl := &http.Client{Timeout: 5 * time.Minute}
	r, err := cl.Get(url)
	if err != nil {
		return "", err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return "", errors.New("the update server said " + r.Status)
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, 120<<20))
	if err != nil {
		return "", err
	}
	if len(data) < 2<<20 || !looksLikeApp(data) {
		return "", errors.New("the download was not a complete app for this computer, so nothing was changed")
	}
	if sha != "" {
		sum := sha256.Sum256(data)
		if !strings.EqualFold(hex.EncodeToString(sum[:]), sha) {
			return "", errors.New("the download did not arrive correctly, so nothing was changed")
		}
	}
	out := filepath.Join(filepath.Dir(self), "KiingsCourt_update.exe")
	if runtime.GOOS != "windows" {
		out = filepath.Join(filepath.Dir(self), "KiingsCourt_update")
	}
	os.Remove(out)
	if err := os.WriteFile(out, data, 0o755); err != nil {
		return "", errors.New("could not save the update next to the app: " + err.Error())
	}
	logf("update: downloaded build from %s (%d bytes)", url, len(data))
	return out, nil
}

// swapAppAndRestart hands the swap to a tiny script, because a running program cannot replace itself.
// The script waits for this app to close, copies the new app over it, starts it and removes itself.
func swapAppAndRestart(newExe string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		return swapAppUnix(self, newExe)
	}
	// Windows lets a running program be renamed, just not overwritten. So swap in place: move the running
	// file aside, put the new one where it was, start it. No helper script that can silently fail.
	if err := swapWindowsInPlace(self, newExe); err == nil {
		logf("update: swapped in place, restarting")
		go func() { time.Sleep(400 * time.Millisecond); os.Exit(0) }()
		return nil
	} else {
		logf("update: in-place swap failed (%v), using the helper script", err)
	}
	bat := filepath.Join(os.TempDir(), "kc_update.bat")
	script := "@echo off\r\n" +
		"ping -n 3 127.0.0.1 >nul\r\n" +
		":try\r\n" +
		"copy /y \"" + newExe + "\" \"" + self + "\" >nul 2>&1\r\n" +
		"if errorlevel 1 (ping -n 2 127.0.0.1 >nul & goto try)\r\n" +
		"del \"" + newExe + "\" >nul 2>&1\r\n" +
		"start \"\" \"" + self + "\"\r\n" +
		"del \"%~f0\" >nul 2>&1\r\n"
	if err := os.WriteFile(bat, []byte(script), 0o755); err != nil {
		return err
	}
	cmd := exec.Command("cmd", "/c", "start", "/min", "", bat)
	if err := cmd.Start(); err != nil {
		return err
	}
	logf("update: swap started, closing app")
	go func() { time.Sleep(900 * time.Millisecond); os.Exit(0) }()
	return nil
}

// looksLikeApp checks the first bytes of a download: a Windows program starts with MZ, a Mac program
// with one of the Mach-O markers. It stops a web page or error message being installed as an app.
func looksLikeApp(b []byte) bool {
	if runtime.GOOS == "windows" {
		return len(b) > 2 && b[0] == 'M' && b[1] == 'Z'
	}
	if len(b) < 4 {
		return false
	}
	m := [4]byte{b[0], b[1], b[2], b[3]}
	return m == [4]byte{0xcf, 0xfa, 0xed, 0xfe} || m == [4]byte{0xca, 0xfe, 0xba, 0xbe} || m == [4]byte{0xce, 0xfa, 0xed, 0xfe} || m == [4]byte{0x7f, 0x45, 0x4c, 0x46}
}

// swapAppUnix replaces the running app on a Mac. A running program cannot overwrite itself, so a
// small script waits for this one to close, swaps the file, and starts the app again.
func swapAppUnix(self, newExe string) error {
	sh := filepath.Join(os.TempDir(), "kc_update.sh")
	relaunch := `"` + self + `" &`
	if i := strings.Index(self, ".app/Contents/MacOS/"); i > 0 {
		relaunch = `open "` + self[:i+4] + `"`
	}
	script := "#!/bin/sh\nsleep 2\n" +
		"for i in 1 2 3 4 5 6 7 8 9 10; do\n" +
		"  cp -f \"" + newExe + "\" \"" + self + "\" && break\n" +
		"  sleep 1\n" +
		"done\n" +
		"chmod +x \"" + self + "\"\n" +
		signApp(self) +
		"rm -f \"" + newExe + "\"\n" +
		relaunch + "\n" +
		"rm -f \"$0\"\n"
	if err := os.WriteFile(sh, []byte(script), 0o755); err != nil {
		return err
	}
	if err := exec.Command("sh", sh).Start(); err != nil {
		return err
	}
	logf("update: swap started, closing app")
	go func() { time.Sleep(900 * time.Millisecond); os.Exit(0) }()
	return nil
}

// signApp is the shell lines that re-sign a Mac app after its program file was replaced: macOS refuses to
// start an app whose signature no longer matches.
func signApp(self string) string {
	i := strings.Index(self, ".app/Contents/MacOS/")
	if i < 0 {
		return "xattr -c \"" + self + "\" 2>/dev/null\n"
	}
	app := self[:i+4]
	return "xattr -cr \"" + app + "\" 2>/dev/null\n" +
		"codesign --force --deep -s - \"" + app + "\" 2>/dev/null\n"
}

func swapWindowsInPlace(self, newExe string) error {
	old := self + ".old"
	os.Remove(old)
	if err := os.Rename(self, old); err != nil {
		return err
	}
	if err := copyFile(newExe, self); err != nil {
		os.Remove(self)
		os.Rename(old, self)
		return err
	}
	os.Chmod(self, 0o755)
	os.Remove(newExe)
	cmd := exec.Command(self, os.Args[1:]...)
	cmd.Env = append(os.Environ(), "KC_BOOTED=1")
	if err := cmd.Start(); err != nil {
		os.Remove(self)
		os.Rename(old, self)
		return err
	}
	return nil
}
