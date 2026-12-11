package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// getDolphinMac puts a private copy of Dolphin.app into our own folder. It downloads Dolphin's
// official universal build (runs natively on Apple Silicon), and if that cannot be done it copies
// the Dolphin.app the player already has in Applications.
func getDolphinMac(root, v string, online bool) (string, error) {
	if _, err := os.Stat(privateDolphin()); err == nil && installedVersion() == v {
		return v, nil
	}
	home := dolphinHome()
	app := filepath.Join(home, "Dolphin.app")

	var dlErr error
	if online {
		url := fmt.Sprintf("https://dl.dolphin-emu.org/releases/%s/dolphin-%s-universal.dmg", v, v)
		dmg := filepath.Join(root, "dolphin.dmg")
		if dlErr = download(url, dmg, 3, 55, "Downloading Dolphin "+v); dlErr == nil {
			setStage(1, "Unpacking Dolphin")
			dlErr = copyAppFromDMG(dmg, root, app)
			os.Remove(dmg)
		}
		if dlErr == nil {
			stripQuarantine(app)
			if _, e := os.Stat(privateDolphin()); e == nil {
				return v, nil
			}
			dlErr = errors.New("the downloaded Dolphin did not contain Dolphin.app")
		}
		logf("mac dolphin download: %v", dlErr)
	}

	// Fallback: the Dolphin the player already installed.
	userHome, _ := os.UserHomeDir()
	for _, src := range []string{"/Applications/Dolphin.app", filepath.Join(userHome, "Applications", "Dolphin.app")} {
		if _, err := os.Stat(filepath.Join(src, "Contents", "MacOS", "Dolphin")); err != nil {
			continue
		}
		setStage(1, "Copying your Dolphin")
		os.RemoveAll(app)
		os.MkdirAll(home, 0o755)
		if out, err := exec.Command("ditto", src, app).CombinedOutput(); err != nil {
			logf("ditto %s: %v %s", src, err, out)
			continue
		}
		stripQuarantine(app)
		setPct(78)
		return "manual", nil
	}
	if !online {
		return "", errors.New("The installer could not reach the internet to download Dolphin. Connect to the internet and try again, or install Dolphin from dolphin-emu.org/download, drag it into Applications, and run this installer again.")
	}
	return "", fmt.Errorf("could not download Dolphin (%v). Install Dolphin from dolphin-emu.org/download (the macOS one), drag it into Applications, then run this installer again and it will use that copy", dlErr)
}

// copyAppFromDMG mounts the disk image, copies Dolphin.app out of it, and always unmounts it again.
func copyAppFromDMG(dmg, root, dest string) error {
	mnt := filepath.Join(root, "dmgmount")
	os.MkdirAll(mnt, 0o755)
	if out, err := exec.Command("hdiutil", "attach", "-nobrowse", "-readonly", "-noverify", "-mountpoint", mnt, dmg).CombinedOutput(); err != nil {
		return fmt.Errorf("could not open the Dolphin disk image: %v %s", err, strings.TrimSpace(string(out)))
	}
	defer func() {
		exec.Command("hdiutil", "detach", "-force", mnt).Run()
		os.Remove(mnt)
	}()
	var src string
	filepath.WalkDir(mnt, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && d.Name() == "Dolphin.app" {
			src = p
			return filepath.SkipAll
		}
		if d.IsDir() && strings.Count(p, "/")-strings.Count(mnt, "/") > 2 {
			return filepath.SkipDir
		}
		return nil
	})
	if src == "" {
		return errors.New("Dolphin.app was not inside the disk image")
	}
	os.RemoveAll(dest)
	os.MkdirAll(filepath.Dir(dest), 0o755)
	if out, err := exec.Command("ditto", src, dest).CombinedOutput(); err != nil {
		return fmt.Errorf("could not copy Dolphin: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// stripQuarantine removes the "downloaded from the internet" mark so macOS does not ask about it again.
func stripQuarantine(path string) {
	exec.Command("xattr", "-dr", "com.apple.quarantine", path).Run()
}
