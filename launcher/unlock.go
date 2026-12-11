package main

import (
	"os"
	"path/filepath"
	"strings"
)

// Unlock everything: the game keeps its unlocks (courts, legends, jerseys, rewards) as flags in the player
// profile. This Action Replay code writes "all on" into that block every frame, so everything is open from
// the first boot, whatever buttons the player has mapped. Source: the public US Action Replay code
// "Unlock All Rewards" for NBA Street Vol. 2, decoded with Dolphin's own algorithm (checksum verified).
// Dolphin reads it as a normal code from GNZE69.ini, so it also works online.
const unlockName = "Kiing's Court GC - unlock everything"

const unlockSection = "\n[ActionReplay]\n$" + unlockName + "\n02377AA0 000DFFFF\n\n[ActionReplay_Enabled]\n$" + unlockName + "\n"

// gameIni is the Kiing's Court game settings, with or without the unlock code.
func gameIni(unlock bool) []byte {
	b, _ := assetFS.ReadFile("assets/GNZE69.ini")
	s := applyMovesToIni(strings.TrimRight(string(b), "\r\n")+"\n", loadPicks())
	if unlock {
		s += unlockSection
	}
	return []byte(s)
}

func writeGameIni(dolphinDir string, unlock bool) error {
	d := filepath.Join(dolphinDir, "User", "GameSettings")
	if err := os.MkdirAll(d, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(d, "GNZE69.ini"), gameIni(unlock), 0o644)
}
