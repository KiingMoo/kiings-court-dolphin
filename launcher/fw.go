package main

import "os"

// allowDolphinFirewall adds Windows Firewall rules for both Dolphin programs (KC engine and the private Dolphin), all
// ports and protocols, so no "Windows Defender Firewall has blocked some features" pop-up and no silent join failure.
// It asks Windows once (the player presses Yes); an existing rule is never asked again. No-op on Mac and Linux.
func allowDolphinFirewall() {
	for _, p := range []struct{ rule, exe string }{{"Kiings Court Engine", enginePath()}, {"Kiings Court Dolphin", privateDolphin()}} {
		if _, err := os.Stat(p.exe); err != nil {
			continue
		}
		if ok, note := allowFirewallRule(p.rule, p.exe); !ok {
			logf("firewall: %s: %s", p.rule, note)
		}
	}
}
