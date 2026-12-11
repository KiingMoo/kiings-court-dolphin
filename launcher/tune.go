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
}
