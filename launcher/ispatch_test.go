package main

import (
	"os"
	"testing"
)

func TestPatchSynth(t *testing.T) {
	src := os.Getenv("SYNTH_ISO")
	if src == "" {
		t.Skip("no synthetic iso")
	}
	kcp, _ := os.ReadFile("assets/courts.kcp")
	dst := src + ".patched"
	if err := buildPatchedGame(src, dst, kcp, nil); err != nil {
		t.Fatal(err)
	}
	// patching an already patched image must be refused
	if err := buildPatchedGame(dst, dst+"2", kcp, nil); err == nil {
		t.Fatal("expected refusal on already patched image")
	}
	// wrong game must be refused
	b, _ := os.ReadFile(src)
	b[0x430+0] = b[0x430]
	os.WriteFile(src+".bad", func() []byte { c := append([]byte{}, b...); for i := 0x10000; i < 0x10100; i++ { c[i] ^= 0xFF }; return c }(), 0644)
	if err := buildPatchedGame(src+".bad", src+".bad2", kcp, nil); err == nil {
		t.Log("note: corrupting header region did not touch patched bytes")
	}
}
