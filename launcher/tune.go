package main

import "path/filepath"

// tuneDolphin sets the graphics and disc options that remove the hitches during dunks and replays.
// Both players get the same values because the app writes them before every game.
//   - hybrid ubershaders: a new effect (a dunk flash, a replay) never freezes while its shader compiles
//   - wait for shaders before starting: known shaders are ready before the tip-off
//   - fast disc speed: the game's animation loads do not wait on a pretend slow disc
func tuneDolphin() {
	cfg := filepath.Join(dolphinHome(), "User", "Config")
	gfx := filepath.Join(cfg, "GFX.ini")
	setIni(gfx, "Settings", "ShaderCompilationMode", "2")
	setIni(gfx, "Settings", "WaitForShadersBeforeStarting", "True")
	setIni(gfx, "Settings", "ShaderPrecompilerThreads", "-1")
	setIni(dolphinIni(), "Core", "FastDiscSpeed", "True")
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
