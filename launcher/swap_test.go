package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSwapInPlace(t *testing.T) {
	d := t.TempDir()
	self, nw := filepath.Join(d, "app"), filepath.Join(d, "new")
	for p, src := range map[string]string{self: "/bin/true", nw: "/bin/echo"} {
		b, err := os.ReadFile(src)
		if err != nil {
			t.Skip("no test binaries")
		}
		os.WriteFile(p, b, 0o755)
	}
	want, _ := os.ReadFile(nw)
	if err := swapWindowsInPlace(self, nw); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(self)
	if string(got) != string(want) {
		t.Fatal("app was not replaced by the new file")
	}
	if _, err := os.Stat(self + ".old"); err != nil {
		t.Fatal("old copy not kept aside")
	}
	if _, err := os.Stat(nw); err == nil {
		t.Fatal("update file should be removed")
	}
}
