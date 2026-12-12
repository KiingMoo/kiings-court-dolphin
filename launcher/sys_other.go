//go:build !windows && !darwin

package main

// Stubs so the engine can be built and tested on Linux/macOS. The Windows build is the real one for now.

import (
	"os/exec"
	"syscall"
)

func freeBytes(dir string) (uint64, error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(dir, &s); err != nil {
		return 0, err
	}
	return s.Bavail * uint64(s.Bsize), nil
}
func fatalBox(msg string)                                           { println(msg) }
func openUI(url string)                                             { println("open", url) }
func browse(kind string) string                                     { return "" }
func openFolder(dir string)                                         { exec.Command("xdg-open", dir).Start() }
func openExternal(u string)                                         { exec.Command("xdg-open", u).Start() }
func hidden(n string, a ...string) *exec.Cmd                        { return exec.Command(n, a...) }
func makeShortcut(target, args, name string) (string, error)        { return "", nil }
func allowFirewall(exe string) (bool, string)                       { return true, "" }
func openNetplayBrowser(pid int) bool                               { return false }
func joinNetplay(pid int, code, server, room string) (bool, string) { return false, "unsupported" }
func joinByName(pid int, name string) (bool, string)                { return false, "unsupported" }

func readHostState(pid int) (string, string) { return "", "0" }
func startNetplayGame(pid int) bool          { return false }
func hostNetplay(pid int) (bool, string)     { return false, "unsupported" }

func uiPermission() (bool, string) { return true, "" }

func selfTest() string { return "" }

func fastGameCandidates() []string { return nil }

func allowFirewallRule(rule, exe string) (bool, string) { return true, "" }

func holdUIFront() {}
func raiseUI()     {}
