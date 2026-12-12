package main

import (
	"os"
	"path/filepath"
)

// allowDolphinFirewall adds Windows Firewall rules for both Dolphin programs (KC engine and the private Dolphin), all
// ports and protocols, so no "Windows Defender Firewall has blocked some features" pop-up and no silent join failure.
// It asks Windows once (the player presses Yes); an existing rule is never asked again. No-op on Mac and Linux.
func allowDolphinFirewall() {
	for _, p := range []struct{ rule, exe string }{{"Kiings Court Engine", enginePath()}, {"Kiings Court Dolphin", privateDolphin()}} {
		if _, err := os.Stat(p.exe); err != nil {
			continue
		}
		// ask Windows only once per program file: a "No" or a closed prompt must never come back at every start or mid-queue
		mark := filepath.Join(dataDir(), "fw_asked_"+p.rule+".txt")
		if b, err := os.ReadFile(mark); err == nil && string(b) == p.exe {
			continue
		}
		_ = os.WriteFile(mark, []byte(p.exe), 0o644)
		if ok, note := allowFirewallRule(p.rule, p.exe); !ok {
			logf("firewall: %s: %s", p.rule, note)
		}
	}
}
