//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	k32          = syscall.NewLazyDLL("kernel32.dll")
	pGetDiskFree = k32.NewProc("GetDiskFreeSpaceExW")
	u32          = syscall.NewLazyDLL("user32.dll")
	pMessageBox  = u32.NewProc("MessageBoxW")
)

func freeBytes(dir string) (uint64, error) {
	var free, total, all uint64
	p, _ := syscall.UTF16PtrFromString(dir)
	r, _, err := pGetDiskFree.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&free)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&all)))
	if r == 0 {
		return 0, err
	}
	return free, nil
}

func fatalBox(msg string) {
	t, _ := syscall.UTF16PtrFromString("Kiing's Court GameCube")
	m, _ := syscall.UTF16PtrFromString(msg)
	pMessageBox.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x10)
}

func hidden(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return c
}

func openUI(url string) {
	if os.Getenv("KC_EDGE") == "" && openWindow(url) {
		return
	}
	for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LOCALAPPDATA")} {
		for _, rel := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
			p := filepath.Join(base, rel)
			if _, err := os.Stat(p); err == nil {
				prof := filepath.Join(dataDir(), "window")
				if exec.Command(p, "--app="+url, "--window-size=1060,760", "--user-data-dir="+prof, "--no-first-run").Start() == nil {
					return
				}
			}
		}
	}
	hidden("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

// psFile runs a PowerShell script from a temp file (avoids command-line quoting problems).
func psFile(script string) (string, error) {
	f, err := os.CreateTemp("", "kc*.ps1")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	f.WriteString(script)
	f.Close()
	cmd := hidden("powershell", "-NoProfile", "-STA", "-ExecutionPolicy", "Bypass", "-File", f.Name())
	var so, se strings.Builder
	cmd.Stdout, cmd.Stderr = &so, &se
	err = cmd.Run()
	if e := strings.TrimSpace(se.String()); e != "" {
		if len(e) > 400 {
			e = e[:400]
		}
		logf("powershell said: %s", strings.ReplaceAll(e, "\n", " | "))
	}
	if err != nil {
		logf("powershell: %v", err)
		// Did the script even parse? A typo shows up here, in the log Javon receives.
		chk := hidden("powershell", "-NoProfile", "-Command", "$e=$null;$t=$null;[void][System.Management.Automation.Language.Parser]::ParseFile('"+f.Name()+"',[ref]$t,[ref]$e);if($e){($e|Select-Object -First 2|ForEach-Object{$_.Message+' @line '+$_.Extent.StartLineNumber}) -join ' ; '}else{'parses fine'}")
		if o, e2 := chk.Output(); e2 == nil {
			logf("powershell parse check: %s", strings.TrimSpace(string(o)))
		}
	}
	return strings.TrimSpace(so.String()), err
}

func q(s string) string { return strings.ReplaceAll(s, "'", "''") }

func browse(kind string) string {
	filter, title := "GameCube game (*.iso;*.ciso;*.gcm;*.rvz;*.gcz)|*.iso;*.ciso;*.gcm;*.rvz;*.gcz|All files (*.*)|*.*", "Pick your NBA Street Vol. 2 GameCube game file"
	if kind == "dolphin" {
		filter, title = "Dolphin (Dolphin.exe)|Dolphin.exe", "Pick Dolphin.exe"
	}
	out, _ := psFile(`Add-Type -AssemblyName System.Windows.Forms
$d = New-Object System.Windows.Forms.OpenFileDialog
$d.Filter = '` + q(filter) + `'
$d.Title = '` + q(title) + `'
$f = New-Object System.Windows.Forms.Form
$f.TopMost = $true
if ($d.ShowDialog($f) -eq 'OK') { $d.FileName }`)
	return out
}

func makeShortcut(target, args, name string) (string, error) {
	out, err := psFile(`$ws = New-Object -ComObject WScript.Shell
$p = Join-Path ([Environment]::GetFolderPath('Desktop')) '` + q(name) + `.lnk'
$l = $ws.CreateShortcut($p)
$l.TargetPath = '` + q(target) + `'
$l.Arguments = '` + q(args) + `'
$l.WorkingDirectory = '` + q(filepath.Dir(target)) + `'
$l.IconLocation = '` + q(target) + `,0'
$l.Save()
$p`)
	return out, err
}

func openFolder(dir string) { exec.Command("explorer", dir).Start() }
func openExternal(u string) { hidden("rundll32", "url.dll,FileProtocolHandler", u).Start() }

// allowFirewall adds an inbound rule for Dolphin so online play can connect. Needs one Windows prompt.
func allowFirewall(exe string) (bool, string) { return allowFirewallRule("Kiings Court Dolphin", exe) }

// allowFirewallRule makes sure one named inbound rule exists for exe. Each Dolphin we ship needs its own rule,
// because the rule is tied to the program file.
func allowFirewallRule(rule, exe string) (bool, string) {
	if err := hidden("netsh", "advfirewall", "firewall", "show", "rule", "name="+rule).Run(); err == nil {
		return true, ""
	}
	// ask Windows only once per program file: a "No" or a closed prompt must never come back at every start or mid-queue
	mark := filepath.Join(dataDir(), "fw_asked_"+strings.ReplaceAll(rule, " ", "_")+".txt")
	if b, err := os.ReadFile(mark); err == nil && string(b) == exe {
		return false, "Windows firewall is not set up for Dolphin. If online play will not connect, allow Dolphin in Windows Firewall."
	}
	_ = os.WriteFile(mark, []byte(exe), 0o644)
	_, err := psFile(`try {
  Start-Process -FilePath netsh -Verb RunAs -Wait -WindowStyle Hidden -ArgumentList 'advfirewall firewall add rule name="` + rule + `" dir=in action=allow program="` + q(exe) + `" enable=yes profile=any'
  'ok'
} catch { 'no' }`)
	if err != nil {
		return false, "Windows firewall was not changed. If online play will not connect, allow Dolphin in Windows Firewall."
	}
	if hidden("netsh", "advfirewall", "firewall", "show", "rule", "name="+rule).Run() == nil {
		return true, ""
	}
	return false, "Windows firewall was not changed (you pressed No). If online play will not connect, allow Dolphin in Windows Firewall."
}

// openNetplayBrowser clicks Tools > Browse NetPlay Sessions in the Dolphin window with the given process id.
func openNetplayBrowser(pid int) bool {
	out, _ := psFile(fmt.Sprintf(`Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes
$pid2 = %d
$p = $null
for ($i = 0; $i -lt 60; $i++) {
  Start-Sleep -Milliseconds 500
  $p = Get-Process -Id $pid2 -ErrorAction SilentlyContinue
  if ($p -and $p.MainWindowHandle -ne [IntPtr]::Zero) { break }
}
if (-not $p) { 'fail'; exit }
Start-Sleep -Seconds 2
try {
  $ae = [System.Windows.Automation.AutomationElement]
  $mi = New-Object System.Windows.Automation.PropertyCondition($ae::ControlTypeProperty, [System.Windows.Automation.ControlType]::MenuItem)
  $win = $ae::FromHandle($p.MainWindowHandle)
  $tools = $null
  foreach ($it in $win.FindAll('Descendants', $mi)) { if ($it.Current.Name.Replace('&', '') -eq 'Tools') { $tools = $it; break } }
  if (-not $tools) { 'fail'; exit }
  $tools.GetCurrentPattern([System.Windows.Automation.ExpandCollapsePattern]::Pattern).Expand()
  Start-Sleep -Milliseconds 700
  $pc = New-Object System.Windows.Automation.PropertyCondition($ae::ProcessIdProperty, $pid2)
  $both = New-Object System.Windows.Automation.AndCondition($mi, $pc)
  foreach ($it in $ae::RootElement.FindAll('Descendants', $both)) {
    if ($it.Current.Name.Replace('&', '') -like '*Browse*NetPlay*') {
      $it.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke()
      'ok'; exit
    }
  }
  'fail'
} catch { 'fail' }`, pid))
	return strings.Contains(out, "ok")
}

// joinNetplay drives Dolphin's NetPlay window for the joiner. The host code is pre-written into
// Dolphin's own config before launch, so the Connect tab opens already filled in: that both saves
// typing and tells us which box is the code box. Falls back to typing, and retries with a fresh code.
func joinNetplay(pid int, code, server, room string) (bool, string) {
	out, _ := psFile(fmt.Sprintf(`Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes
$pid2 = %d
$srv = '%s'
$room = '%s'
$code = '%s'
$ae = [System.Windows.Automation.AutomationElement]
$p = $null
for ($i = 0; $i -lt 60; $i++) { Start-Sleep -Milliseconds 500; $p = Get-Process -Id $pid2 -ErrorAction SilentlyContinue; if ($p -and $p.MainWindowHandle -ne [IntPtr]::Zero) { break } }
if (-not $p) { 'fail:nowin'; exit }
Start-Sleep -Seconds 2
$pc = New-Object System.Windows.Automation.PropertyCondition($ae::ProcessIdProperty, $pid2)
function Kids($el, $type) {
  if (-not $el) { return @() }
  @($el.FindAll('Descendants', (New-Object System.Windows.Automation.PropertyCondition($ae::ControlTypeProperty, $type))))
}
function Dump($d) { (($d.FindAll('Descendants', [System.Windows.Automation.Condition]::TrueCondition) | ForEach-Object { $_.Current.ControlType.ProgrammaticName.Replace('ControlType.', '') + '=' + $_.Current.Name }) -join ' ; ') }
function Val($e) { try { return $e.GetCurrentPattern([System.Windows.Automation.ValuePattern]::Pattern).Current.Value } catch { return '' } }
function HasHostCode($d) {
  foreach ($t in (Kids $d ([System.Windows.Automation.ControlType]::Text))) { if ($t.Current.Name -like '*Host Code*') { return $true } }
  return $false
}
function SetTraversal($d) {
  $cb = $d.FindFirst('Descendants', (New-Object System.Windows.Automation.PropertyCondition($ae::ControlTypeProperty, [System.Windows.Automation.ControlType]::ComboBox)))
  if (-not $cb) { return 'nocombo' }
  if ((Val $cb) -like '*Traversal*') { return 'already' }
  try {
    $cb.GetCurrentPattern([System.Windows.Automation.ExpandCollapsePattern]::Pattern).Expand()
    Start-Sleep -Milliseconds 600
    foreach ($li in (Kids $cb ([System.Windows.Automation.ControlType]::ListItem))) {
      if ($li.Current.Name -like '*Traversal*') { $li.GetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern).Select(); Start-Sleep -Milliseconds 500; return 'picked' }
    }
    try { $cb.GetCurrentPattern([System.Windows.Automation.ExpandCollapsePattern]::Pattern).Collapse() } catch {}
  } catch {}
  return 'failed'
}
try {
  $mi = New-Object System.Windows.Automation.PropertyCondition($ae::ControlTypeProperty, [System.Windows.Automation.ControlType]::MenuItem)
  $win = $ae::FromHandle($p.MainWindowHandle)
  $dlg = $null
  foreach ($w2 in $ae::RootElement.FindAll('Children', $pc)) { if ($w2.Current.ClassName -eq 'NetPlayDialog') { 'ok already in a session'; exit } }
  $wc = New-Object System.Windows.Automation.PropertyCondition($ae::AutomationIdProperty, 'QApplication.NetPlaySetupDialog')
  $dlg = $win.FindFirst('Descendants', $wc)
  if (-not $dlg) {
    $tools = $null
    foreach ($it in $win.FindAll('Descendants', $mi)) { if ($it.Current.Name.Replace('&', '') -eq 'Tools') { $tools = $it; break } }
    if (-not $tools) { 'fail:no Tools menu'; exit }
    $tools.GetCurrentPattern([System.Windows.Automation.ExpandCollapsePattern]::Pattern).Expand()
    Start-Sleep -Milliseconds 700
    $hit = $false
    $both = New-Object System.Windows.Automation.AndCondition($mi, $pc)
    foreach ($it in $ae::RootElement.FindAll('Descendants', $both)) {
      if ($it.Current.Name.Replace('&', '') -like 'Start*NetPlay*') { $it.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke(); $hit = $true; break }
    }
    if (-not $hit) { 'fail:no Start NetPlay menu item'; exit }
    for ($i = 0; $i -lt 20 -and -not $dlg; $i++) { Start-Sleep -Milliseconds 400; $dlg = $win.FindFirst('Descendants', $wc) }
  }
  if (-not $dlg) { 'fail:NetPlay window never opened'; exit }
  $log = 'combo=' + (SetTraversal $dlg) + ' '
  foreach ($t in (Kids $dlg ([System.Windows.Automation.ControlType]::TabItem))) {
    if ($t.Current.Name -eq 'Connect') { try { $t.GetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern).Select() } catch {} }
  }
  Start-Sleep -Milliseconds 800
  if (-not (HasHostCode $dlg)) { $log += 'retrycombo=' + (SetTraversal $dlg) + ' '; Start-Sleep -Milliseconds 600 }
  $log += 'hostcodebox=' + (HasHostCode $dlg) + ' '
  $btn = $null
  foreach ($b in (Kids $dlg ([System.Windows.Automation.ControlType]::Button))) { if ($b.Current.Name -eq 'Connect') { $btn = $b; break } }
  if (-not $btn) { 'fail:no Connect button | ' + $log + (Dump $dlg); exit }
  for ($try = 0; $try -lt 8; $try++) {
    try { $c = (Invoke-RestMethod -Uri ($srv + '/room?room=' + $room) -TimeoutSec 5).code; if ($c -match '^[0-9a-zA-Z]{8}$') { $code = $c } } catch {}
    $edits = @(Kids $dlg ([System.Windows.Automation.ControlType]::Edit))
    $edit = $null
    foreach ($e in $edits) { if ((Val $e).ToLower() -eq $code.ToLower()) { $edit = $e; break } }
    if (-not $edit -and $edits.Count -gt 0) { $edit = $edits[$edits.Count - 1] }
    if (-not $edit) { 'fail:no code box | ' + $log + (Dump $dlg); exit }
    if ((Val $edit) -ne $code) {
      try { $edit.GetCurrentPattern([System.Windows.Automation.ValuePattern]::Pattern).SetValue($code) } catch {}
      Start-Sleep -Milliseconds 300
      if ((Val $edit) -ne $code) { $log += 'setvaluefailed ' }
    }
    Start-Sleep -Milliseconds 300
    $log += 'try' + $try + '=' + $code + '/' + (Val $edit) + ' '
    try { $btn.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke() } catch { $log += 'clickfail ' }
    $good = $false; $bad = ''
    for ($i = 0; $i -lt 30 -and -not $good -and $bad -eq ''; $i++) {
      Start-Sleep -Milliseconds 500
      foreach ($w2 in $ae::RootElement.FindAll('Children', $pc)) {
        if ($w2.Current.ClassName -eq 'NetPlayDialog') { $good = $true }
        elseif ($w2.Current.Name -eq 'Error' -or $w2.Current.ClassName -eq 'QMessageBox') {
          foreach ($tx in (Kids $w2 ([System.Windows.Automation.ControlType]::Text))) { if ($tx.Current.Name.Length -gt 5) { $bad = $tx.Current.Name } }
          if ($bad -eq '') { $bad = 'error box' }
          foreach ($ob in (Kids $w2 ([System.Windows.Automation.ControlType]::Button))) { if ($ob.Current.Name -eq 'OK') { try { $ob.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke() } catch {} } }
        }
      }
    }
    if ($good) { 'ok ' + $log; exit }
    $log += 'err=' + $bad + ' '
    Start-Sleep -Seconds 4
  }
  'fail:could not connect | ' + $log + (Dump $dlg)
} catch { 'fail:' + $_.Exception.Message }`, pid, server, room, code))
	out = strings.TrimSpace(out)
	logf("joinNetplay: %s", out)
	return strings.HasPrefix(out, "ok"), out
}

// joinByName is the second way in: it finds the host's session in Dolphin's own public session list
// by the name both apps work out from the match id, so no code has to travel through our server.
func joinByName(pid int, name string) (bool, string) {
	out, _ := psFile(fmt.Sprintf(`Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes
$pid2 = %d
$want = '%s'
$ae = [System.Windows.Automation.AutomationElement]
$p = $null
for ($i = 0; $i -lt 60; $i++) { Start-Sleep -Milliseconds 500; $p = Get-Process -Id $pid2 -ErrorAction SilentlyContinue; if ($p -and $p.MainWindowHandle -ne [IntPtr]::Zero) { break } }
if (-not $p) { 'fail:nowin'; exit }
$pc = New-Object System.Windows.Automation.PropertyCondition($ae::ProcessIdProperty, $pid2)
function Kids($el, $type) { if (-not $el) { return @() } @($el.FindAll('Descendants', (New-Object System.Windows.Automation.PropertyCondition($ae::ControlTypeProperty, $type)))) }
function Dump($d) { (($d.FindAll('Descendants', [System.Windows.Automation.Condition]::TrueCondition) | ForEach-Object { $_.Current.ControlType.ProgrammaticName.Replace('ControlType.', '') + '=' + $_.Current.Name }) -join ' ; ') }
try {
  foreach ($w2 in $ae::RootElement.FindAll('Children', $pc)) { if ($w2.Current.ClassName -eq 'NetPlayDialog') { 'ok already in a session'; exit } }
  $win = $ae::FromHandle($p.MainWindowHandle)
  $mi = New-Object System.Windows.Automation.PropertyCondition($ae::ControlTypeProperty, [System.Windows.Automation.ControlType]::MenuItem)
  $tools = $null
  foreach ($it in $win.FindAll('Descendants', $mi)) { if ($it.Current.Name.Replace('&', '') -eq 'Tools') { $tools = $it; break } }
  if (-not $tools) { 'fail:no Tools menu'; exit }
  $tools.GetCurrentPattern([System.Windows.Automation.ExpandCollapsePattern]::Pattern).Expand()
  Start-Sleep -Milliseconds 700
  $hit = $false
  $both = New-Object System.Windows.Automation.AndCondition($mi, $pc)
  foreach ($it in $ae::RootElement.FindAll('Descendants', $both)) {
    if ($it.Current.Name.Replace('&', '') -like 'Browse*NetPlay*') { $it.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke(); $hit = $true; break }
  }
  if (-not $hit) { 'fail:no Browse NetPlay Sessions menu item'; exit }
  $br = $null
  for ($i = 0; $i -lt 30 -and -not $br; $i++) {
    Start-Sleep -Milliseconds 500
    foreach ($w2 in $ae::RootElement.FindAll('Children', $pc)) { if ($w2.Current.ClassName -eq 'NetPlayBrowser' -or $w2.Current.Name -like '*Browse*Session*' -or $w2.Current.Name -like '*NetPlay Session*') { $br = $w2 } }
  }
  if (-not $br) { 'fail:the session list never opened'; exit }
  foreach ($e in (Kids $br ([System.Windows.Automation.ControlType]::Edit))) {
    try { $e.GetCurrentPattern([System.Windows.Automation.ValuePattern]::Pattern).SetValue($want); break } catch {}
  }
  $row = $null
  for ($i = 0; $i -lt 24 -and -not $row; $i++) {
    Start-Sleep -Seconds 1
    foreach ($ty in @([System.Windows.Automation.ControlType]::DataItem, [System.Windows.Automation.ControlType]::ListItem, [System.Windows.Automation.ControlType]::TreeItem, [System.Windows.Automation.ControlType]::Text)) {
      foreach ($it in (Kids $br $ty)) { if ($it.Current.Name -like ('*' + $want + '*')) { $row = $it; break } }
      if ($row) { break }
    }
  }
  if (-not $row) { 'fail:session ' + $want + ' is not in the list yet | ' + (Dump $br); exit }
  try { $row.GetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern).Select() } catch {}
  Start-Sleep -Milliseconds 400
  try { $row.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke() } catch {}
  foreach ($b in (Kids $br ([System.Windows.Automation.ControlType]::Button))) {
    if ($b.Current.Name -eq 'Connect' -or $b.Current.Name -eq 'Join') { try { $b.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke() } catch {} }
  }
  for ($i = 0; $i -lt 40; $i++) {
    Start-Sleep -Milliseconds 500
    foreach ($w2 in $ae::RootElement.FindAll('Children', $pc)) {
      if ($w2.Current.ClassName -eq 'NetPlayDialog') { 'ok joined by name'; exit }
      if ($w2.Current.Name -eq 'Error' -or $w2.Current.ClassName -eq 'QMessageBox') {
        $msg = 'error box'
        foreach ($tx in (Kids $w2 ([System.Windows.Automation.ControlType]::Text))) { if ($tx.Current.Name.Length -gt 5) { $msg = $tx.Current.Name } }
        foreach ($ob in (Kids $w2 ([System.Windows.Automation.ControlType]::Button))) { if ($ob.Current.Name -eq 'OK') { try { $ob.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke() } catch {} } }
        'fail:' + $msg; exit
      }
    }
  }
  'fail:selected the session but never got into it'
} catch { 'fail:' + $_.Exception.Message }`, pid, q(name)))
	out = strings.TrimSpace(out)
	logf("joinByName: %s", out)
	return strings.HasPrefix(out, "ok"), out
}

// netplayDialog finds Dolphin's NetPlay window (class NetPlayDialog) for this process.
const psFindDlg = `Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes
$ae = [System.Windows.Automation.AutomationElement]
$pc = New-Object System.Windows.Automation.PropertyCondition($ae::ProcessIdProperty, $pid2)
$dlg = $null
foreach ($w in $ae::RootElement.FindAll('Children', $pc)) { if ($w.Current.ClassName -eq 'NetPlayDialog') { $dlg = $w; break } }
`

// readHostState returns the 8-character host code shown in the NetPlay window and how many players are listed.
func readHostState(pid int) (string, string) {
	out, _ := psFile(fmt.Sprintf("$pid2 = %d\n", pid) + psFindDlg + `
if (-not $dlg) { 'none'; exit }
$code = ''
foreach ($t in $dlg.FindAll('Descendants', (New-Object System.Windows.Automation.PropertyCondition($ae::ControlTypeProperty, [System.Windows.Automation.ControlType]::Text)))) {
  if ($t.Current.Name -match '^[0-9a-zA-Z]{8}$' -and $t.Current.AutomationId -like '*ClickBlurLabel*') { $code = $t.Current.Name; break }
}
$n = 0
foreach ($d in $dlg.FindAll('Descendants', (New-Object System.Windows.Automation.PropertyCondition($ae::ControlTypeProperty, [System.Windows.Automation.ControlType]::DataItem)))) {
  if ($d.Current.Name -match 'ms$') { $n++ }
}
"$code|$n"`)
	out = strings.TrimSpace(out)
	if i := strings.Index(out, "|"); i >= 0 {
		return out[:i], out[i+1:]
	}
	return "", "0"
}

// startNetplayGame presses the Start button in the host's NetPlay window.
func startNetplayGame(pid int) bool {
	out, _ := psFile(fmt.Sprintf("$pid2 = %d\n", pid) + psFindDlg + `
if (-not $dlg) { 'no'; exit }
foreach ($b in $dlg.FindAll('Descendants', (New-Object System.Windows.Automation.PropertyCondition($ae::ControlTypeProperty, [System.Windows.Automation.ControlType]::Button)))) {
  if ($b.Current.Name -eq 'Start' -and $b.Current.IsEnabled) { $b.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke(); 'ok'; exit }
}
'no'`)
	return strings.Contains(out, "ok")
}

// hostNetplay drives Dolphin's NetPlay window for the host: forces Traversal mode, opens the Host
// tab, picks the game, presses Host and waits for the session window. It logs what it saw on failure.
func hostNetplay(pid int) (bool, string) {
	out, _ := psFile(fmt.Sprintf(`Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes
$pid2 = %d
$ae = [System.Windows.Automation.AutomationElement]
$p = $null
for ($i = 0; $i -lt 60; $i++) { Start-Sleep -Milliseconds 500; $p = Get-Process -Id $pid2 -ErrorAction SilentlyContinue; if ($p -and $p.MainWindowHandle -ne [IntPtr]::Zero) { break } }
if (-not $p) { 'fail:nowin'; exit }
Start-Sleep -Seconds 2
function Dump($d) { ($d.FindAll('Descendants', [System.Windows.Automation.Condition]::TrueCondition) | ForEach-Object { $_.Current.ControlType.ProgrammaticName + ':' + $_.Current.Name + ':' + $_.Current.AutomationId }) -join ' ; ' }
function SetTraversal($dlg) {
  $cb = $dlg.FindFirst('Descendants', (New-Object System.Windows.Automation.PropertyCondition($ae::ControlTypeProperty, [System.Windows.Automation.ControlType]::ComboBox)))
  if (-not $cb) { return 'nocombo' }
  try { $v = $cb.GetCurrentPattern([System.Windows.Automation.ValuePattern]::Pattern).Current.Value; if ($v -like '*Traversal*') { return 'already' } } catch {}
  try {
    $cb.GetCurrentPattern([System.Windows.Automation.ExpandCollapsePattern]::Pattern).Expand()
    Start-Sleep -Milliseconds 600
    foreach ($li in $cb.FindAll('Descendants', (New-Object System.Windows.Automation.PropertyCondition($ae::ControlTypeProperty, [System.Windows.Automation.ControlType]::ListItem)))) {
      if ($li.Current.Name -like '*Traversal*') { $li.GetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern).Select(); Start-Sleep -Milliseconds 500; return 'set' }
    }
    $cb.GetCurrentPattern([System.Windows.Automation.ExpandCollapsePattern]::Pattern).Collapse()
  } catch {}
  return 'unknown'
}
function FixIndex($d) {
  # The region box only matters because we publish the session to the Dolphin list. Fill it in, and if
  # that cannot be done, switch the list off so that hosting is never blocked by it.
  foreach ($cb in @($d.FindAll('Descendants', (New-Object System.Windows.Automation.PropertyCondition($ae::ControlTypeProperty, [System.Windows.Automation.ControlType]::ComboBox))))) {
    $v = ''
    try { $v = $cb.GetCurrentPattern([System.Windows.Automation.ValuePattern]::Pattern).Current.Value } catch {}
    if ($v -like '*Traversal*' -or $v -like '*Direct*') { continue }
    if ($v.Trim() -ne '') { return 'already:' + $v }
    try {
      $cb.GetCurrentPattern([System.Windows.Automation.ExpandCollapsePattern]::Pattern).Expand()
      Start-Sleep -Milliseconds 700
      $items = @($cb.FindAll('Descendants', (New-Object System.Windows.Automation.PropertyCondition($ae::ControlTypeProperty, [System.Windows.Automation.ControlType]::ListItem))))
      foreach ($li in $items) { if ($li.Current.Name -like '*North America*') { $li.GetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern).Select(); Start-Sleep -Milliseconds 400; return 'set:NorthAmerica' } }
      foreach ($li in $items) { if ($li.Current.Name.Trim() -ne '') { $li.GetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern).Select(); Start-Sleep -Milliseconds 400; return 'set:' + $li.Current.Name } }
      try { $cb.GetCurrentPattern([System.Windows.Automation.ExpandCollapsePattern]::Pattern).Collapse() } catch {}
    } catch {}
  }
  return 'noregionbox'
}
function ListOff($d) {
  foreach ($cx in @($d.FindAll('Descendants', (New-Object System.Windows.Automation.PropertyCondition($ae::ControlTypeProperty, [System.Windows.Automation.ControlType]::CheckBox))))) {
    if ($cx.Current.Name -like '*list*' -or $cx.Current.Name -like '*index*' -or $cx.Current.Name -like '*public*' -or $cx.Current.Name -like '*lobby*') {
      try {
        $tp = $cx.GetCurrentPattern([System.Windows.Automation.TogglePattern]::Pattern)
        if ($tp.Current.ToggleState -ne [System.Windows.Automation.ToggleState]::Off) { $tp.Toggle(); Start-Sleep -Milliseconds 300; return 'listoff' }
      } catch {}
    }
  }
  return 'nocheckbox'
}
try {
  $mi = New-Object System.Windows.Automation.PropertyCondition($ae::ControlTypeProperty, [System.Windows.Automation.ControlType]::MenuItem)
  $win = $ae::FromHandle($p.MainWindowHandle)
  $tools = $null
  foreach ($it in $win.FindAll('Descendants', $mi)) { if ($it.Current.Name.Replace('&', '') -eq 'Tools') { $tools = $it; break } }
  if (-not $tools) { 'fail:tools'; exit }
  $tools.GetCurrentPattern([System.Windows.Automation.ExpandCollapsePattern]::Pattern).Expand()
  Start-Sleep -Milliseconds 700
  $pc = New-Object System.Windows.Automation.PropertyCondition($ae::ProcessIdProperty, $pid2)
  $both = New-Object System.Windows.Automation.AndCondition($mi, $pc)
  $hit = $false
  foreach ($it in $ae::RootElement.FindAll('Descendants', $both)) {
    if ($it.Current.Name.Replace('&', '') -like 'Start*NetPlay*') { $it.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke(); $hit = $true; break }
  }
  if (-not $hit) { 'fail:menu'; exit }
  $dlg = $null
  for ($i = 0; $i -lt 20 -and -not $dlg; $i++) {
    Start-Sleep -Milliseconds 400
    $wc = New-Object System.Windows.Automation.PropertyCondition($ae::AutomationIdProperty, 'QApplication.NetPlaySetupDialog')
    $dlg = $win.FindFirst('Descendants', $wc)
  }
  if (-not $dlg) { 'fail:dialog'; exit }
  $log = 'combo=' + (SetTraversal $dlg) + ' '
  foreach ($t in $dlg.FindAll('Descendants', (New-Object System.Windows.Automation.PropertyCondition($ae::ControlTypeProperty, [System.Windows.Automation.ControlType]::TabItem)))) {
    if ($t.Current.Name -eq 'Host') { $t.GetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern).Select() }
  }
  Start-Sleep -Milliseconds 700
  $sel = $false
  foreach ($ty in @([System.Windows.Automation.ControlType]::ListItem, [System.Windows.Automation.ControlType]::DataItem)) {
    foreach ($li in $dlg.FindAll('Descendants', (New-Object System.Windows.Automation.PropertyCondition($ae::ControlTypeProperty, $ty)))) {
      try { $li.GetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern).Select(); $sel = $true; break } catch {}
    }
    if ($sel) { break }
  }
  Start-Sleep -Milliseconds 300
  $log += 'region=' + (FixIndex $dlg) + ' '
  $pc2 = New-Object System.Windows.Automation.PropertyCondition($ae::ProcessIdProperty, $pid2)
  for ($attempt = 0; $attempt -lt 2; $attempt++) {
    $btn = $null
    foreach ($b in $dlg.FindAll('Descendants', (New-Object System.Windows.Automation.PropertyCondition($ae::ControlTypeProperty, [System.Windows.Automation.ControlType]::Button)))) {
      if ($b.Current.Name -eq 'Host' -and $b.Current.IsEnabled) { $btn = $b; break }
    }
    if (-not $btn) { 'fail:hostbutton selected=' + $sel + ' | ' + $log + (Dump $dlg); exit }
    $btn.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke()
    $bad = ''
    for ($i = 0; $i -lt 30; $i++) {
      Start-Sleep -Milliseconds 500
      foreach ($w2 in $ae::RootElement.FindAll('Children', $pc2)) {
        if ($w2.Current.ClassName -eq 'NetPlayDialog') { 'ok ' + $log; exit }
        if ($w2.Current.Name -eq 'Error' -or $w2.Current.ClassName -eq 'QMessageBox') {
          foreach ($tx in @($w2.FindAll('Descendants', (New-Object System.Windows.Automation.PropertyCondition($ae::ControlTypeProperty, [System.Windows.Automation.ControlType]::Text))))) { if ($tx.Current.Name.Length -gt 5) { $bad = $tx.Current.Name } }
          foreach ($ob in @($w2.FindAll('Descendants', (New-Object System.Windows.Automation.PropertyCondition($ae::ControlTypeProperty, [System.Windows.Automation.ControlType]::Button))))) { if ($ob.Current.Name -eq 'OK') { try { $ob.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke() } catch {} } }
          break
        }
      }
      if ($bad -ne '') { break }
    }
    if ($bad -eq '') { break }
    # Dolphin refused. Whatever it complained about, the session list is the only thing we added, so
    # drop it and host anyway: being in the list is a convenience, hosting is not.
    $log += 'hosterr=' + $bad + ' ' + (ListOff $dlg) + ' '
    Start-Sleep -Milliseconds 500
  }
  'fail:session window never appeared | ' + $log + (Dump $dlg)
} catch { 'fail:' + $_.Exception.Message }`, pid))
	out = strings.TrimSpace(out)
	logf("hostNetplay: %s", out)
	return strings.HasPrefix(out, "ok"), out
}

func uiPermission() (bool, string) { return true, "" }

func selfTest() string { return "" }

func fastGameCandidates() []string { return nil }

// holdUIFront keeps the launcher window (the matchup cutscene) on top of the game's window until the game is
// released, so the engine's window never shows through. When the hold ends the launcher drops behind the game.
var (
	pEnumWindows    = u32.NewProc("EnumWindows")
	pGetWindowPid   = u32.NewProc("GetWindowThreadProcessId")
	pIsWindowVis    = u32.NewProc("IsWindowVisible")
	pSetWindowPos   = u32.NewProc("SetWindowPos")
	pGetWindowTextW = u32.NewProc("GetWindowTextW")
)

// Windows only allows a couple of thousand callbacks per program and never frees them, so the two window
// enumerators below each create their callback ONCE and reuse it (making one per call killed the launcher).
var (
	enumMu   sync.Mutex
	enumOut  []uintptr
	enumPid  uint32
	enumMe   uint32
	ourCb    = syscall.NewCallback(ourWindowsCb)
	engineCb = syscall.NewCallback(engineWindowsCb)
)

func ourWindowsCb(h uintptr, _ uintptr) uintptr {
	if v, _, _ := pIsWindowVis.Call(h); v == 0 {
		return 1
	}
	var pid uint32
	pGetWindowPid.Call(h, uintptr(unsafe.Pointer(&pid)))
	buf := make([]uint16, 256)
	n, _, _ := pGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&buf[0])), 255)
	title := syscall.UTF16ToString(buf[:n])
	if pid == enumMe && title != "" {
		enumOut = append(enumOut, h)
	} else if title != "" && strings.Contains(title, "Kiing") && !strings.Contains(title, "Dolphin") {
		enumOut = append(enumOut, h) // the browser-window fallback
	}
	return 1
}

func engineWindowsCb(h uintptr, _ uintptr) uintptr {
	if v, _, _ := pIsWindowVis.Call(h); v == 0 {
		return 1
	}
	var wp uint32
	pGetWindowPid.Call(h, uintptr(unsafe.Pointer(&wp)))
	if wp == enumPid {
		enumOut = append(enumOut, h)
	}
	return 1
}

func ourWindows() []uintptr {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumOut, enumMe = nil, uint32(os.Getpid())
	pEnumWindows.Call(ourCb, 0)
	return append([]uintptr(nil), enumOut...)
}

// engineWindows are the visible windows of the engine process (the game window, NetPlay window, pop-ups).
func engineWindows(pid uint32) []uintptr {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumOut, enumPid = nil, pid
	pEnumWindows.Call(engineCb, 0)
	return append([]uintptr(nil), enumOut...)
}

// raiseUI brings the launcher window back in front once the game has closed, so both players land back on the app.
func raiseUI() {
	showWin := u32.NewProc("ShowWindow")
	fg := u32.NewProc("SetForegroundWindow")
	for _, h := range ourWindows() {
		showWin.Call(h, 9)                                     // SW_RESTORE
		pSetWindowPos.Call(h, ^uintptr(0), 0, 0, 0, 0, 0x0003) // topmost, no size/move
		pSetWindowPos.Call(h, ^uintptr(1), 0, 0, 0, 0, 0x0003) // then back to normal, but now above the rest
		fg.Call(h)
	}
}

func holdUIFront() {
	const topmost, notopmost, bottom, top = ^uintptr(0), ^uintptr(1), uintptr(1), uintptr(0)
	const flags = 0x0001 | 0x0002 | 0x0010 // no size, no move, no activate
	enginePid := func() uint32 {
		if c := dolphinCmd; c != nil && c.Process != nil {
			return uint32(c.Process.Pid)
		}
		return 0
	}
	for i := 0; i < 2400 && engineHolding(); i++ {
		for _, h := range ourWindows() {
			pSetWindowPos.Call(h, topmost, 0, 0, 0, 0, flags)
		}
		// Every engine window (game, NetPlay, pop-ups) is pushed behind everything while the match screen is up.
		if pid := enginePid(); pid != 0 {
			for _, h := range engineWindows(pid) {
				pSetWindowPos.Call(h, bottom, 0, 0, 0, 0, flags)
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	for _, h := range ourWindows() {
		pSetWindowPos.Call(h, notopmost, 0, 0, 0, 0, flags)
	}
	if atomic.LoadInt32(&engineLive) == 1 { // released into the game: only the game takes the screen
		for _, h := range ourWindows() {
			pSetWindowPos.Call(h, bottom, 0, 0, 0, 0, flags)
		}
		keepGameFront(enginePid)
	}
}

type winInfo struct {
	h     uintptr
	area  int
	title string
}

// engineWindowInfo lists the engine's visible windows with their size and title.
func engineWindowInfo(pid uint32) []winInfo {
	rectProc := u32.NewProc("GetWindowRect")
	var out []winInfo
	for _, h := range engineWindows(pid) {
		var r struct{ l, t, r, b int32 }
		rectProc.Call(h, uintptr(unsafe.Pointer(&r)))
		buf := make([]uint16, 256)
		n, _, _ := pGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&buf[0])), 255)
		out = append(out, winInfo{h, int(r.r-r.l) * int(r.b-r.t), syscall.UTF16ToString(buf[:n])})
	}
	return out
}

// keepGameFront runs while the match is on. Only the game window comes to the front. Dolphin's own windows (NetPlay,
// main window) stay hidden behind it, and if one of them grabs focus, the game takes it straight back. Small
// pop-ups (error boxes) are left alone so they can still be read and closed.
func keepGameFront(enginePid func() uint32) {
	const top, bottom = uintptr(0), uintptr(1)
	const flags = 0x0001 | 0x0002 | 0x0010
	showWin := u32.NewProc("ShowWindow")
	fgProc := u32.NewProc("GetForegroundWindow")
	setFg := u32.NewProc("SetForegroundWindow")
	first := true
	for i := 0; i < 7200 && atomic.LoadInt32(&engineLive) == 1; i++ {
		pid := enginePid()
		if pid == 0 {
			return
		}
		wins := engineWindowInfo(pid)
		var game winInfo
		for _, w := range wins {
			if w.area > game.area {
				game = w
			}
		}
		if game.h != 0 {
			for _, w := range wins {
				if w.h == game.h {
					continue
				}
				if strings.Contains(w.title, "NetPlay") {
					showWin.Call(w.h, 0) // hide the NetPlay window
				} else if w.area*2 >= game.area {
					pSetWindowPos.Call(w.h, bottom, 0, 0, 0, 0, flags) // another big Dolphin window: behind the game
				}
			}
			fg, _, _ := fgProc.Call()
			var fgPid uint32
			pGetWindowPid.Call(fg, uintptr(unsafe.Pointer(&fgPid)))
			stray := fgPid == pid && fg != game.h
			for _, w := range wins {
				if w.h == fg && w.area*2 < game.area && !strings.Contains(w.title, "NetPlay") {
					stray = false // a small pop-up the player is reading
				}
			}
			if first || stray {
				pSetWindowPos.Call(game.h, top, 0, 0, 0, 0, flags)
				setFg.Call(game.h)
				first = false
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
}
