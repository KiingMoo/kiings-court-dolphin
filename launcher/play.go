package main

import (
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
)

// playGame starts Dolphin. "single" boots the game; "multi" opens Dolphin and the NetPlay session browser.
func playGame(mode, unlock string) (bool, string, error) {
	l := loadLast()
	if l == nil || l.ISO == "" {
		return false, "", errors.New("Please run the installer first.")
	}
	exe := privateDolphin()
	if _, err := os.Stat(exe); err != nil {
		return false, "", errors.New("Dolphin was not found. Please run the installer again.")
	}
	if _, err := os.Stat(l.ISO); err != nil {
		return false, "", errors.New("Your game file moved. Please run the installer again and pick it.")
	}
	if st, note := gameCheck(l.ISO); st != "ok" {
		return false, "", errors.New(note + " Run the installer again and pick the right game.")
	}
	if unlock == "0" || unlock == "1" {
		l.Grind = unlock == "0"
		saveLast(*l)
	}
	if lockDefaults {
		l.Grind = false
	}
	// Online games always start with everything unlocked, whatever the player chose for offline play: every player must
	// have the exact same roster and game state or the match desyncs (locked players show as yellow triangles).
	unlockAll := !l.Grind
	if mode != "single" {
		unlockAll = true
	}
	write := writeGameIni
	if mode != "single" {
		write = writeGameIniStd // online: standard move combos for everyone, so no one's own picks cause a desync
	}
	if err := write(dolphinHome(), unlockAll); err != nil {
		return false, "", err
	}
	boot := l.ISO
	if updateURL != "" {
		root := appRoot()
		if _, _, got, err := checkUpdate(updateURL, root); err == nil && got {
			out := filepath.Join(root, "KiingsCourt_GNZE69.iso")
			if berr := rebuildPatched(l.ISO, out, root); berr == nil {
				l.Patched = out
				saveLast(*l)
			}
		}
	}
	if l.Patched != "" {
		if _, err := os.Stat(l.Patched); err == nil {
			if mode != "single" {
				applyOnlinePicks(l.Patched) // online: everyone gets the same standard game data
				go postFingerprint()
			} else if aerr := applyPicks(l.Patched); aerr != nil {
				logf("picks: %v", aerr)
			}
			boot = l.Patched
		}
	}
	tuneDolphin() // textures, controls, graphics: set up for every player before the first game
	if mode == "single" {
		cmd := dolphinCommand("-e", boot)
		return true, "", cmd.Start()
	}
	setIni(dolphinIni(), "NetPlay", "TraversalChoice", "traversal")
	if mode == "dolphin" {
		if dolphinCmd != nil && dolphinCmd.Process != nil && atomic.LoadInt32(&dolphinUp) == 1 {
			dolphinCmd.Process.Kill()
		}
		killOldDolphins()
		if engineRequired() {
			if !engineWait(10 * time.Minute) {
				return false, "", errors.New("The Kiing's Court game engine is not ready yet (" + engineNote + "). Press Find match again in a minute.")
			}
			if _, err := engineStart("KC_NETPLAY=host", "KC_NICK="+engineNick()); err != nil {
				logf("host: engine start failed: %v", err)
				return false, "", errors.New("The Kiing's Court game engine would not start: " + err.Error())
			}
			logf("host: started the Kiing's Court engine")
			return true, "", nil
		}
		atomic.StoreInt32(&engineLive, 0)
		cmd := dolphinCommand()
		if err := cmd.Start(); err != nil {
			return false, "", err
		}
		watchDolphin(cmd)
		return true, "", nil
	}
	cmd := dolphinCommand()
	if err := cmd.Start(); err != nil {
		return false, "", err
	}
	if openNetplayBrowser(cmd.Process.Pid) {
		return true, "", nil
	}
	return false, "Dolphin is open. Click Tools at the top, then Browse NetPlay Sessions.", nil
}
