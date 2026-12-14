package main

import (
	"os"
	"path/filepath"
	"strings"
)

// tuneDolphin sets the graphics and disc options that remove the hitches during dunks and replays.
// Both players get the same values because the app writes them before every game.
//   - hybrid ubershaders: a new effect (a dunk flash, a replay) never freezes while its shader compiles
//   - wait for shaders before starting: known shaders are ready before the tip-off
//   - disc speed: left at the game's normal timing. The "fast disc" option made the game read memory before
//     the disc load had finished on some machines ("Invalid read from 0x0000000c" before a match), which
//     would freeze or desync an online player. Unverified cause; set back to normal timing until tested.
//   - custom textures: loaded and prefetched into memory so clothes and courts never hitch; never dumped
//   - MMU off: it is slow and the game does not need it
func tuneDolphin() {
	installTexturePack()
	installPadLayout()
	// Dolphin's own game list must only show the Kiing's Court copy of the game, never the original, so starting a
	// game from inside Dolphin (or from NetPlay) still gets every change.
	if l := loadLast(); l != nil && l.Patched != "" {
		if _, err := os.Stat(l.Patched); err == nil {
			setIni(dolphinIni(), "General", "ISOPaths", "1")
			setIni(dolphinIni(), "General", "ISOPath0", filepath.Dir(l.Patched))
		}
	}
	cfg := filepath.Join(dolphinHome(), "User", "Config")
	gfx := filepath.Join(cfg, "GFX.ini")
	setIni(gfx, "Settings", "ShaderCompilationMode", "2")
	setIni(gfx, "Settings", "WaitForShadersBeforeStarting", "True")
	setIni(gfx, "Settings", "ShaderPrecompilerThreads", "-1")
	setIni(dolphinIni(), "Core", "FastDiscSpeed", "False")
	setIni(dolphinIni(), "Core", "MMU", "False")
	// Controls: port 1 is a standard GameCube controller (the layout file maps it); no pop-ups, nothing to click through.
	setIni(dolphinIni(), "Core", "SIDevice0", "6")
	for _, k := range []string{"SIDevice1", "SIDevice2", "SIDevice3"} {
		setIni(dolphinIni(), "Core", k, "0")
	}
	setIni(dolphinIni(), "Interface", "ConfirmStop", "False")
	setIni(dolphinIni(), "Interface", "UsePanicHandlers", "False")
	setIni(dolphinIni(), "Interface", "OnScreenDisplayMessages", "False")
	setIni(dolphinIni(), "Display", "Fullscreen", "False") // windowed by default so players can reach controller settings; Alt+Enter goes fullscreen
	// Borderless fullscreen: looks the same, but other windows (Dolphin's controller settings, pairing pop-ups) can appear on top instead of hiding behind the game.
	setIni(gfx, "Settings", "BorderlessFullscreen", "False")
	// Escape no longer stops the game (it used to close it and count as leaving). Alt+Enter still toggles fullscreen.
	setIni(filepath.Join(cfg, "Hotkeys.ini"), "Hotkeys", "Stop", "")
	setIni(gfx, "Settings", "DumpTextures", "False")
	setIni(gfx, "Settings", "HiresTextures", "True")
	setIni(gfx, "Settings", "CacheHiresTextures", "True")
	// Picture quality (chosen in Extras): Dolphin internal resolution scale. 6 = 6x native, about 4K.
	// Not verified on real machines: heavy on weak graphics cards, so the default stays standard.
	switch loadPicks().Quality {
	case "4k":
		setIni(gfx, "Settings", "EFBScale", "6")
		setIni(gfx, "Settings", "MaxAnisotropy", "4")
		setIni(gfx, "Settings", "HiresTextures", "True")
	case "hd":
		setIni(gfx, "Settings", "EFBScale", "3")
		setIni(gfx, "Settings", "MaxAnisotropy", "2")
	default:
		setIni(gfx, "Settings", "EFBScale", "1")
	}
}

// installTexturePack copies the Kiing's Court texture pack (rating bars, controller art) into Dolphin's custom
// texture folder. Files are named after Dolphin's own dump names, so Dolphin swaps them in by itself.
// The pack only holds our own recolored copies; nothing is read from the player's game here.
func installTexturePack() {
	dst := filepath.Join(dolphinHome(), "User", "Load", "Textures", "GNZE69")
	if os.MkdirAll(dst, 0o755) != nil {
		return
	}
	for name, b := range texturePack() {
		p := filepath.Join(dst, name)
		if old, err := os.ReadFile(p); err == nil && string(old) == string(b) {
			continue
		}
		_ = os.WriteFile(p, b, 0o644)
	}
}

// texturePack is every replacement texture by file name. The blue Xbox controller and Xbox button art
// (assets/texpack_xbox) replace the PlayStation versions of the same textures.
func texturePack() map[string][]byte {
	out := map[string][]byte{}
	for _, dir := range []string{"assets/texpack", "assets/texpack_xbox"} {
		ents, err := assetFS.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range ents {
			if b, err := assetFS.ReadFile(dir + "/" + e.Name()); err == nil && !e.IsDir() {
				out[e.Name()] = b
			}
		}
	}
	return out
}

// padLayoutVersion is bumped whenever the shipped controller layout changes.
const padLayoutVersion = "4"

// installPadLayout gives every player (Windows, Mac and Linux) Kiing's exact controller layout. It is written when the
// layout version changes, or whenever port 1 has no buttons mapped at all (a fresh or reset Dolphin). A layout the
// player set up themselves stays, and any layout it replaces is saved as GCPadNew.ini.before-kc. A saved Dolphin
// profile named "Kiings Court" is always refreshed too, so "Load" in Dolphin brings the same layout back.
func installPadLayout() {
	cfg := filepath.Join(dolphinHome(), "User", "Config")
	base, err := assetFS.ReadFile("assets/GCPadNew_DualSense.ini")
	if err != nil || os.MkdirAll(cfg, 0o755) != nil {
		return
	}
	want := buildAnyPadLayout(base)
	writeKiingProfile(want)
	mark := filepath.Join(cfg, "kc_pad_layout.txt")
	dst := filepath.Join(cfg, "GCPadNew.ini")
	old, oerr := os.ReadFile(dst)
	if b, err := os.ReadFile(mark); err == nil && strings.TrimSpace(string(b)) == padLayoutVersion && oerr == nil && padMapped(old) {
		return
	}
	if oerr == nil && padMapped(old) && string(old) != string(want) {
		_ = os.WriteFile(dst+".before-kc", old, 0o644)
	}
	if os.WriteFile(dst, want, 0o644) == nil {
		_ = os.WriteFile(mark, []byte(padLayoutVersion), 0o644)
	}
}

// padMapped says whether port 1 has the A button mapped.
func padMapped(ini []byte) bool {
	in := false
	for _, ln := range strings.Split(string(ini), "\n") {
		ln = strings.TrimSpace(ln)
		if strings.HasPrefix(ln, "[") {
			in = ln == "[GCPad1]"
			continue
		}
		if in && strings.HasPrefix(ln, "Buttons/A") {
			if i := strings.Index(ln, "="); i >= 0 && strings.TrimSpace(ln[i+1:]) != "" {
				return true
			}
		}
	}
	return false
}

// writeKiingProfile saves the layout as a Dolphin controller profile ("Kiings Court") that anyone can load.
func writeKiingProfile(layout []byte) {
	dir := filepath.Join(dolphinHome(), "User", "Config", "Profiles", "GCPad")
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	out := []string{"[Profile]"}
	in := false
	for _, ln := range strings.Split(string(layout), "\n") {
		ln = strings.TrimRight(ln, "\r")
		if strings.HasPrefix(ln, "[") {
			in = ln == "[GCPad1]"
			continue
		}
		if in && strings.TrimSpace(ln) != "" {
			out = append(out, ln)
		}
	}
	_ = os.WriteFile(filepath.Join(dir, "Kiings Court.ini"), []byte(strings.Join(out, "\n")+"\n"), 0o644)
}

// padDevices are the controller names Dolphin reports for the common pads. Every button in the layout is written as
// "this button on any of these devices", so whichever pad the player plugs in works with no setup. A device that is
// not plugged in simply reads as not pressed.
var padDevices = []string{
	"SDL/0/DualSense Wireless Controller", "SDL/0/DualSense Edge Wireless Controller", "SDL/0/PS5 Controller",
	"SDL/0/PS4 Controller", "SDL/0/Wireless Controller", "SDL/0/Xbox Series X Controller",
	"SDL/0/Xbox Wireless Controller", "SDL/0/Xbox One Controller", "SDL/0/Xbox 360 Controller",
	"SDL/0/XInput Controller", "SDL/0/Nintendo Switch Pro Controller", "SDL/0/Pro Controller",
	"SDL/0/Controller", "SDL/0/Gamepad", "XInput/0/Gamepad",
}

// xinputName turns a layout button name into the name Dolphin uses for Windows Xbox pads.
func xinputName(tok string) string {
	switch tok {
	case "Button S":
		return "Button A"
	case "Button E":
		return "Button B"
	}
	return tok
}

// buildAnyPadLayout rewrites the single-pad layout so every control listens to all of padDevices.
func buildAnyPadLayout(base []byte) []byte {
	var out []string
	inPad1 := false
	for _, ln := range strings.Split(strings.ReplaceAll(string(base), "\r\n", "\n"), "\n") {
		if strings.HasPrefix(ln, "[") {
			inPad1 = strings.TrimSpace(ln) == "[GCPad1]"
			out = append(out, ln)
			continue
		}
		eq := strings.Index(ln, " = ")
		if !inPad1 || eq < 0 || !strings.Contains(ln[eq:], "`") || strings.HasPrefix(ln, "Device") {
			out = append(out, ln)
			continue
		}
		var terms []string
		for _, part := range strings.Split(ln[eq+3:], "|") {
			tok := strings.Trim(strings.TrimSpace(part), "`")
			if tok == "" {
				continue
			}
			for _, d := range padDevices {
				name := tok
				if strings.HasPrefix(d, "XInput/") {
					name = xinputName(tok)
				}
				terms = append(terms, "`"+d+":"+name+"`")
			}
		}
		out = append(out, ln[:eq]+" = "+strings.Join(terms, " | "))
	}
	return []byte(strings.Join(out, "\n"))
}
