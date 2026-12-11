package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDecide(t *testing.T) {
	m := appManifest{Build: 50, Min: 45, Win: asset{URL: "https://x/win.exe"}, Mac: asset{URL: "https://x/mac"}, Linux: asset{URL: "https://x/lin"}}
	if a, r, _ := decide(m, 50); a || r {
		t.Fatal("same build must not update")
	}
	if a, r, _ := decide(m, 48); !a || r {
		t.Fatal("48 should be offered an optional update")
	}
	if a, r, _ := decide(m, 40); !a || !r {
		t.Fatal("40 is below min, update required")
	}
	m.Win.URL, m.Mac.URL, m.Linux.URL = "http://insecure", "http://insecure", "http://insecure"
	if a, _, _ := decide(m, 1); a {
		t.Fatal("insecure link must be refused")
	}
}

func TestInstallSelfCopiesProgram(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("mac install needs an app bundle")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "a.exe")
	os.WriteFile(src, []byte("MZ-program-bytes"), 0o755)
	dst := filepath.Join(dir, "app", "Kiings Court GC.exe")
	if err := installSelf(src, dst); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(dst)
	if string(b) != "MZ-program-bytes" {
		t.Fatal("copy differs")
	}
	// installing again over an existing copy must work too
	os.WriteFile(src, []byte("MZ-newer"), 0o755)
	if err := installSelf(src, dst); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(dst)
	if string(b) != "MZ-newer" {
		t.Fatal("not replaced")
	}
}
