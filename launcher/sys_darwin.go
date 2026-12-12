//go:build darwin

package main

// macOS support: the window, file picker and the NetPlay automation. Dolphin on a Mac is driven
// through the system accessibility interface (AppleScript "System Events"), which is the Mac
// counterpart of the Windows UI Automation code in sys_windows.go.

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func freeBytes(dir string) (uint64, error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(dir, &s); err != nil {
		return 0, err
	}
	return s.Bavail * uint64(s.Bsize), nil
}

func asQ(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`)
}

func fatalBox(msg string) {
	exec.Command("osascript", "-e", `display alert "Kiing's Court" message "`+asQ(msg)+`"`).Run()
}

func hidden(name string, args ...string) *exec.Cmd { return exec.Command(name, args...) }

func openFolder(dir string)                                  { exec.Command("open", dir).Start() }
func openExternal(u string)                                  { exec.Command("open", u).Start() }
func makeShortcut(target, args, name string) (string, error) { return "", nil }
func allowFirewall(exe string) (bool, string)                { return true, "" }

// openUI shows the app in its own window using Chrome, Edge or Brave when one is installed, and in
// the default browser otherwise.
var uiApp string

// holdUIFront keeps the match screen on top while the game engine starts up, so Dolphin's own windows
// stay behind it until the game itself begins. It needs no Mac permission (it just activates our window).
func holdUIFront() {
	if uiApp == "" {
		return
	}
	deadline := time.Now().Add(4 * time.Minute)
	for time.Now().Before(deadline) && engineHolding() {
		exec.Command("open", "-a", uiApp).Run()
		time.Sleep(1200 * time.Millisecond)
	}
}

// raiseUI brings the launcher window back in front once the game has closed.
func raiseUI() {
	if uiApp != "" {
		exec.Command("open", "-a", uiApp).Run()
		return
	}
	exec.Command("osascript", "-e", `tell application "Safari" to activate`).Run()
}

func openUI(url string) {
	prof := filepath.Join(dataDir(), "browserprofile")
	for _, app := range []string{"Google Chrome", "Microsoft Edge", "Brave Browser"} {
		if _, err := os.Stat("/Applications/" + app + ".app"); err == nil {
			if exec.Command("open", "-na", app, "--args", "--app="+url, "--window-size=1240,860",
				"--user-data-dir="+prof, "--no-first-run").Start() == nil {
				uiApp = app
				return
			}
		}
	}
	if reuseSafariTab(url) {
		return
	}
	exec.Command("open", url).Start()
}

// reuseSafariTab brings an already open launcher tab to the front and reloads it, and closes any
// extra launcher tabs, so an update or restart never leaves a pile of Safari tabs behind.
func reuseSafariTab(url string) bool {
	script := `tell application "System Events" to set up to (exists process "Safari")
if up is false then return "no"
tell application "Safari"
	set found to false
	repeat with w in windows
		set n to count of tabs of w
		repeat with i from n to 1 by -1
			set t to tab i of w
			if (URL of t) starts with "` + asQ(url) + `" then
				if found then
					close t
				else
					set found to true
					set URL of t to "` + asQ(url) + `"
					set current tab of w to t
					set index of w to 1
				end if
			end if
		end repeat
	end repeat
	if found then activate
	if found then return "yes" else return "no"
end tell`
	out, err := exec.Command("osascript", "-e", script).Output()
	return err == nil && strings.TrimSpace(string(out)) == "yes"
}

func browse(kind string) string {
	if kind == "dolphin" {
		return ""
	}
	out, _ := exec.Command("osascript", "-e", `tell current application to activate`, "-e",
		`POSIX path of (choose file with prompt "Pick your NBA Street Vol. 2 GameCube game file")`).Output()
	return strings.TrimSpace(string(out))
}

// ---- running AppleScript ----

const permMsg = "macOS blocked the app from controlling Dolphin. Open System Settings, Privacy and Security, Accessibility, switch on Kiings Court GC (and Automation if it is listed), then press Find match again."

var permShown bool

// osa runs an AppleScript file with arguments and returns its text result. A permission refusal is
// turned into a plain explanation and the right System Settings page is opened once.
func osa(script string, args ...string) string {
	f, err := os.CreateTemp("", "kc*.applescript")
	if err != nil {
		return "fail:" + err.Error()
	}
	defer os.Remove(f.Name())
	f.WriteString(macLib + script)
	f.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 110*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "osascript", append([]string{f.Name()}, args...)...)
	var so, se strings.Builder
	cmd.Stdout, cmd.Stderr = &so, &se
	err = cmd.Run()
	out := strings.TrimSpace(so.String())
	if err != nil {
		e := strings.TrimSpace(se.String())
		logf("osascript: %v %s", err, e)
		low := strings.ToLower(e)
		if strings.Contains(low, "-1719") || strings.Contains(low, "-25211") || strings.Contains(low, "assistive") ||
			strings.Contains(low, "not allowed") || strings.Contains(low, "-1743") {
			// Never jump the player out of the app into System Settings on our own; the UI shows the steps instead.
			permShown = true
			return "fail:needs-permission " + permMsg
		}
		if out == "" {
			out = "fail:" + e
		}
	}
	if len(out) > 1800 {
		out = out[:1800]
	}
	return out
}

// macLib is shared by every script: small helpers for finding windows and controls by name.
const macLib = `
on procFor(thePid)
	tell application "System Events"
		repeat 80 times
			try
				set p to first application process whose unix id is thePid
				if (count of windows of p) > 0 then return p
			end try
			delay 0.5
		end repeat
	end tell
	return missing value
end procFor

on elems(root)
	tell application "System Events"
		try
			return entire contents of root
		end try
	end tell
	return {}
end elems

on elName(e)
	tell application "System Events"
		try
			set n to name of e
			if n is missing value then return ""
			return n as text
		end try
	end tell
	return ""
end elName

on elRole(e)
	tell application "System Events"
		try
			return role of e
		end try
	end tell
	return ""
end elRole

on elVal(e)
	tell application "System Events"
		try
			set v to value of e
			if v is missing value then return ""
			return v as text
		end try
	end tell
	return ""
end elVal

on lastEl(root, theRole, theName)
	set hit to missing value
	repeat with e in (my elems(root))
		if (my elRole(e)) is theRole and (my elName(e)) is theName then set hit to (contents of e)
	end repeat
	return hit
end lastEl

on winMatching(p, needle)
	tell application "System Events"
		try
			repeat with w in (windows of p)
				try
					set n to name of w
					if n is not missing value and n contains needle then return (contents of w)
				end try
			end repeat
		end try
	end tell
	return missing value
end winMatching

on sessionWin(p)
	tell application "System Events"
		try
			repeat with w in (windows of p)
				try
					set n to name of w
					if n is not missing value and n contains "NetPlay" and n does not contain "Setup" and n does not contain "Brows" then return (contents of w)
				end try
			end repeat
		end try
	end tell
	return missing value
end sessionWin

on dumpWins(p)
	set out to ""
	tell application "System Events"
		try
			repeat with w in (windows of p)
				try
					set out to out & "[" & (name of w) & "] "
				end try
			end repeat
		end try
	end tell
	return out
end dumpWins

on dumpEls(root)
	set out to ""
	repeat with e in (my elems(root))
		set out to out & (my elRole(e)) & "=" & (my elName(e)) & "/" & (my elVal(e)) & " ; "
	end repeat
	return out
end dumpEls

on clickMenu(p, menuName, needle)
	tell application "System Events"
		try
			tell p
				set mnu to menu 1 of (first menu bar item of menu bar 1 whose name is menuName)
				repeat with mi in (menu items of mnu)
					try
						set n to name of mi
						if n is not missing value and n contains needle then
							click mi
							return true
						end if
					end try
				end repeat
			end tell
		end try
	end tell
	return false
end clickMenu

on grabErrors(p)
	set msg to ""
	tell application "System Events"
		try
			repeat with w in (windows of p)
				set sh to missing value
				try
					if (count of sheets of w) > 0 then set sh to sheet 1 of w
				end try
				if sh is missing value then
					try
						set n to name of w
						if n is "Error" or n is "Warning" or n is "Critical" or n is "Information" then set sh to (contents of w)
					end try
				end if
				if sh is not missing value then
					repeat with e in (my elems(sh))
						if (my elRole(e)) is "AXStaticText" then
							set t to my elVal(e)
							if t is "" then set t to my elName(e)
							if (length of t) > 5 then set msg to t
						end if
					end repeat
					set ok to my lastEl(sh, "AXButton", "OK")
					if ok is not missing value then
						try
							click ok
						end try
					end if
					if msg is "" then set msg to "a message box appeared"
					return msg
				end if
			end repeat
		end try
	end tell
	return ""
end grabErrors

on ensureTraversal(dlg)
	set pb to missing value
	repeat with e in (my elems(dlg))
		set r to my elRole(e)
		if r is "AXPopUpButton" or r is "AXComboBox" then
			set pb to (contents of e)
			exit repeat
		end if
	end repeat
	if pb is missing value then return "nocombo"
	if (my elVal(pb)) contains "Traversal" then return "already"
	tell application "System Events"
		try
			click pb
			delay 0.5
			repeat with mi in (menu items of menu 1 of pb)
				try
					if (name of mi) contains "Traversal" then
						click mi
						delay 0.4
						return "picked"
					end if
				end try
			end repeat
			key code 53
		end try
	end tell
	return "failed"
end ensureTraversal

on pickTab(dlg, tabName)
	repeat with e in (my elems(dlg))
		if (my elRole(e)) is "AXRadioButton" and (my elName(e)) is tabName then
			tell application "System Events"
				try
					click e
					delay 0.6
					return "tab"
				end try
			end tell
		end if
	end repeat
	return "notab"
end pickTab

on putCode(dlg, theCode)
	set tgt to missing value
	repeat with e in (my elems(dlg))
		if (my elRole(e)) is "AXTextField" then
			if (my elVal(e)) is theCode then return "already"
			set tgt to (contents of e)
		end if
	end repeat
	if tgt is missing value then return "nofield"
	tell application "System Events"
		try
			set value of tgt to theCode
		end try
		delay 0.3
		if (my elVal(tgt)) is theCode then return "set"
		try
			set focused of tgt to true
			keystroke "a" using command down
			keystroke theCode
		end try
	end tell
	if (my elVal(tgt)) is theCode then return "typed"
	return "failed"
end putCode

on openSetup(p)
	set dlg to my winMatching(p, "Setup")
	if dlg is not missing value then return dlg
	if not (my clickMenu(p, "Tools", "Start NetPlay")) then return missing value
	repeat 24 times
		delay 0.5
		set dlg to my winMatching(p, "Setup")
		if dlg is not missing value then return dlg
	end repeat
	return missing value
end openSetup
`

// ---- joining ----

const macJoinScript = `
on run argv
	set thePid to (item 1 of argv) as integer
	set theCode to item 2 of argv
	set lg to ""
	set p to my procFor(thePid)
	if p is missing value then return "fail:Dolphin window never appeared"
	tell application "System Events" to set frontmost of p to true
	delay 1
	if (my sessionWin(p)) is not missing value then return "ok already in a session"
	set dlg to my openSetup(p)
	if dlg is missing value then return "fail:NetPlay setup window never opened | " & (my dumpWins(p))
	set lg to lg & "combo=" & (my ensureTraversal(dlg)) & " "
	set lg to lg & (my pickTab(dlg, "Connect")) & " "
	set lg to lg & "code=" & (my putCode(dlg, theCode)) & " "
	set btn to my lastEl(dlg, "AXButton", "Connect")
	if btn is missing value then return "fail:no Connect button | " & lg & (my dumpEls(dlg))
	tell application "System Events"
		try
			click btn
		on error
			return "fail:could not press Connect | " & lg
		end try
	end tell
	repeat 40 times
		delay 0.5
		if (my sessionWin(p)) is not missing value then return "ok " & lg
		set er to my grabErrors(p)
		if er is not "" then return "err:" & er & " | " & lg
	end repeat
	return "fail:pressed Connect but no session window | " & lg & (my dumpWins(p))
end run
`

func joinNetplay(pid int, code, server, room string) (bool, string) {
	lg := ""
	for try := 0; try < 6; try++ {
		if c, _ := roomCode(room); c != "" {
			code = c
		}
		out := osa(macJoinScript, strconv.Itoa(pid), code)
		lg += fmt.Sprintf("try%d=%s/%s ", try, code, oneLine(out, 160))
		if strings.HasPrefix(out, "ok") {
			logf("joinNetplay: ok %s", lg)
			return true, "ok " + lg
		}
		if strings.HasPrefix(out, "fail:needs-permission") {
			return false, out
		}
		time.Sleep(4 * time.Second)
	}
	logf("joinNetplay: fail %s", lg)
	return false, "fail:could not connect | " + lg
}

func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > n {
		s = s[:n]
	}
	return s
}

// ---- second way in: the public session list ----

const macByNameScript = `
on run argv
	set thePid to (item 1 of argv) as integer
	set want to item 2 of argv
	set p to my procFor(thePid)
	if p is missing value then return "fail:Dolphin window never appeared"
	tell application "System Events" to set frontmost of p to true
	delay 1
	if (my sessionWin(p)) is not missing value then return "ok already in a session"
	set br to my winMatching(p, "Brows")
	if br is missing value then
		if not (my clickMenu(p, "Tools", "Browse NetPlay")) then return "fail:no Browse NetPlay Sessions menu | " & (my dumpWins(p))
		repeat 30 times
			delay 0.5
			set br to my winMatching(p, "Brows")
			if br is not missing value then exit repeat
		end repeat
	end if
	if br is missing value then return "fail:the session list never opened | " & (my dumpWins(p))
	set hitEl to missing value
	repeat 24 times
		delay 1
		repeat with e in (my elems(br))
			set r to my elRole(e)
			if r is "AXStaticText" or r is "AXCell" then
				if (my elVal(e)) contains want or (my elName(e)) contains want then
					set hitEl to (contents of e)
					exit repeat
				end if
			end if
		end repeat
		if hitEl is not missing value then exit repeat
	end repeat
	if hitEl is missing value then return "fail:session " & want & " is not in the list yet | " & (my dumpEls(br))
	tell application "System Events"
		try
			click hitEl
		end try
		delay 0.4
	end tell
	set jb to my lastEl(br, "AXButton", "Connect")
	if jb is missing value then set jb to my lastEl(br, "AXButton", "Join")
	if jb is not missing value then
		tell application "System Events"
			try
				click jb
			end try
		end tell
	end if
	repeat 40 times
		delay 0.5
		if (my sessionWin(p)) is not missing value then return "ok joined by name"
		set er to my grabErrors(p)
		if er is not "" then return "fail:" & er
	end repeat
	return "fail:selected the session but never got into it"
end run
`

func joinByName(pid int, name string) (bool, string) {
	out := osa(macByNameScript, strconv.Itoa(pid), name)
	logf("joinByName: %s", oneLine(out, 400))
	return strings.HasPrefix(out, "ok"), out
}

func openNetplayBrowser(pid int) bool {
	out := osa(`
on run argv
	set p to my procFor((item 1 of argv) as integer)
	if p is missing value then return "no"
	tell application "System Events" to set frontmost of p to true
	delay 1
	if my clickMenu(p, "Tools", "Browse NetPlay") then return "ok"
	return "no"
end run`, strconv.Itoa(pid))
	return strings.HasPrefix(out, "ok")
}

// ---- hosting ----

const macHostScript = `
on run argv
	set thePid to (item 1 of argv) as integer
	set lg to ""
	set p to my procFor(thePid)
	if p is missing value then return "fail:Dolphin window never appeared"
	tell application "System Events" to set frontmost of p to true
	delay 2
	if (my sessionWin(p)) is not missing value then return "ok already hosting"
	set dlg to my openSetup(p)
	if dlg is missing value then return "fail:NetPlay setup window never opened | " & (my dumpWins(p))
	set lg to lg & "combo=" & (my ensureTraversal(dlg)) & " "
	set lg to lg & (my pickTab(dlg, "Host")) & " "
	delay 4
	-- choose the game in the list (the private Dolphin only knows our one game, so the first entry is it)
	set picked to ""
	tell application "System Events"
		repeat with e in (my elems(dlg))
			set r to my elRole(e)
			if r is "AXTable" or r is "AXList" or r is "AXOutline" then
				try
					set rws to rows of e
					if (count of rws) > 0 then
						try
							set value of attribute "AXSelectedRows" of e to {item 1 of rws}
							set picked to "selrows"
						end try
						if picked is "" then
							try
								set selected of (item 1 of rws) to true
								set picked to "selected"
							end try
						end if
						if picked is "" then
							try
								click (item 1 of rws)
								set picked to "click-row"
							end try
						end if
					end if
				end try
				if picked is "" then
					try
						click (item 1 of (UI elements of e))
						set picked to "click-child"
					end try
				end if
				if picked is not "" then exit repeat
			end if
		end repeat
		if picked is "" then
			repeat with e in (my elems(dlg))
				if (my elRole(e)) is "AXRow" then
					try
						set value of attribute "AXSelected" of e to true
						set picked to "axrow"
					end try
					if picked is not "" then exit repeat
				end if
			end repeat
		end if
	end tell
	if picked is "" then set lg to lg & (my dumpEls(dlg))
	set lg to lg & "game=" & picked & " "
	-- the public list needs a region; fill any empty drop-down so hosting is never blocked by it
	set isFirst to true
	repeat with e in (my elems(dlg))
		if (my elRole(e)) is "AXPopUpButton" then
			if isFirst then
				set isFirst to false
			else if (my elVal(e)) is "" then
				tell application "System Events"
					try
						click e
						delay 0.5
						set done to false
						repeat with mi in (menu items of menu 1 of e)
							if (name of mi) contains "North America" then
								click mi
								set done to true
								exit repeat
							end if
						end repeat
						if not done then click (menu item 1 of menu 1 of e)
					end try
				end tell
				set lg to lg & "region "
			end if
		end if
	end repeat
	repeat with attempt from 1 to 2
		set btn to my lastEl(dlg, "AXButton", "Host")
		if btn is missing value then return "fail:no Host button | " & lg & (my dumpEls(dlg))
		tell application "System Events"
			try
				click btn
			end try
		end tell
		set bad to ""
		repeat 40 times
			delay 0.5
			if (my sessionWin(p)) is not missing value then return "ok " & lg
			set bad to my grabErrors(p)
			if bad is not "" then exit repeat
		end repeat
		if bad is "" then exit repeat
		-- Dolphin refused: drop the public list (the only optional thing we turn on) and host again
		set lg to lg & "hosterr=" & bad & " "
		repeat with e in (my elems(dlg))
			if (my elRole(e)) is "AXCheckBox" then
				set n to my elName(e)
				if n contains "rowser" or n contains "list" or n contains "ublic" then
					tell application "System Events"
						try
							if (value of e) is 1 then click e
						end try
					end tell
					set lg to lg & "listoff "
				end if
			end if
		end repeat
		delay 0.5
	end repeat
	return "fail:session window never appeared | " & lg & (my dumpWins(p))
end run
`

func hostNetplay(pid int) (bool, string) {
	out := osa(macHostScript, strconv.Itoa(pid))
	logf("hostNetplay: %s", oneLine(out, 600))
	return strings.HasPrefix(out, "ok"), out
}

const macStateScript = `
on run argv
	set p to my procFor((item 1 of argv) as integer)
	if p is missing value then return "none"
	set sw to my sessionWin(p)
	if sw is missing value then return "none"
	set out to ""
	repeat with e in (my elems(sw))
		set r to my elRole(e)
		if r is "AXStaticText" or r is "AXCell" then
			set v to my elVal(e)
			if v is "" then set v to my elName(e)
			if v is not "" then set out to out & v & linefeed
		end if
	end repeat
	return out
end run
`

var pingRe = regexp.MustCompile(`^\d+\s?ms$`)

// readHostState returns the session code Dolphin shows and how many players are connected.
func readHostState(pid int) (string, string) {
	out := osa(macStateScript, strconv.Itoa(pid))
	if out == "none" || strings.HasPrefix(out, "fail:") {
		return "", "0"
	}
	code, n := "", 0
	for _, ln := range strings.Split(out, "\n") {
		ln = strings.TrimSpace(ln)
		if code == "" && hostCodeRe.MatchString(ln) && ln == strings.ToLower(ln) {
			code = ln
		}
		if pingRe.MatchString(ln) {
			n++
		}
	}
	return code, strconv.Itoa(n)
}

func startNetplayGame(pid int) bool {
	out := osa(`
on run argv
	set p to my procFor((item 1 of argv) as integer)
	if p is missing value then return "no"
	set sw to my sessionWin(p)
	if sw is missing value then return "no"
	set b to my lastEl(sw, "AXButton", "Start")
	if b is missing value then return "no"
	tell application "System Events"
		try
			if enabled of b then
				click b
				return "ok"
			end if
		end try
	end tell
	return "no"
end run`, strconv.Itoa(pid))
	return strings.HasPrefix(out, "ok")
}

// uiPermission checks that this app may control other apps' windows (Accessibility + Automation).
// Every new build is signed afresh, so macOS can forget an earlier "allow"; this finds out up front.
func uiPermission() (bool, string) {
	out := osa(`on run argv
	tell application "System Events" to tell process "Finder" to return (count of windows) as text
end run`)
	if strings.HasPrefix(out, "fail:needs-permission") {
		return false, permMsg
	}
	return true, ""
}

// selfTest compiles every AppleScript this app uses, so a typo shows up at startup (and in the log
// uploaded to Javon) instead of as a silent "nothing happens".
func selfTest() string {
	bad := ""
	for name, s := range map[string]string{"join": macJoinScript, "joinByName": macByNameScript, "host": macHostScript, "state": macStateScript} {
		f, err := os.CreateTemp("", "kc*.applescript")
		if err != nil {
			continue
		}
		f.WriteString(macLib + s)
		f.Close()
		out, err := exec.Command("osacompile", "-o", f.Name()+".scpt", f.Name()).CombinedOutput()
		os.Remove(f.Name())
		os.Remove(f.Name() + ".scpt")
		if err != nil {
			bad += name + ": " + oneLine(string(out), 240) + " | "
		}
	}
	return bad
}

// fastGameCandidates asks Spotlight for disc-image files anywhere on the Mac (including external drives),
// and reads the game folders other Dolphins have set up. The folder walk alone misses a lot on macOS,
// because macOS hides Desktop, Documents, Downloads and external drives from an app until it is allowed in.
func fastGameCandidates() []string {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	for _, ext := range []string{"iso", "gcm", "ciso", "rvz", "wia"} {
		b, _ := exec.Command("mdfind", "-name", "."+ext).Output()
		for _, ln := range strings.Split(string(b), "\n") {
			if strings.EqualFold(filepath.Ext(ln), "."+ext) {
				add(ln)
			}
		}
	}
	home, _ := os.UserHomeDir()
	var inis []string
	base := filepath.Join(home, "Library", "Application Support")
	ents, _ := os.ReadDir(base)
	for _, e := range ents {
		for _, rel := range []string{"Config/Dolphin.ini", "User/Config/Dolphin.ini", "Dolphin-x64/User/Config/Dolphin.ini"} {
			inis = append(inis, filepath.Join(base, e.Name(), filepath.FromSlash(rel)))
		}
	}
	for _, ini := range inis {
		b, err := os.ReadFile(ini)
		if err != nil {
			continue
		}
		for _, ln := range strings.Split(string(b), "\n") {
			k, v, ok := strings.Cut(strings.TrimSpace(ln), "=")
			if ok && strings.HasPrefix(strings.TrimSpace(k), "ISOPath") && strings.TrimSpace(v) != "" {
				dir := strings.TrimSpace(v)
				fs, _ := os.ReadDir(dir)
				for _, f := range fs {
					add(filepath.Join(dir, f.Name()))
				}
			}
		}
	}
	logf("mac game search: %d candidates from Spotlight and Dolphin folders", len(out))
	return out
}

func allowFirewallRule(rule, exe string) (bool, string) { return true, "" }
