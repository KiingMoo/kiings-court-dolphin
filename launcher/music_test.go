package main

import (
	"bytes"
	"os"
	"testing"
)

func TestFitStream(t *testing.T) {
	b, err := os.ReadFile("/tmp/mus/out_cf/dilat.asf")
	if err != nil {
		t.Skip("no sample")
	}
	for _, size := range []int{len(b) + 5000, len(b) - 300000} {
		o := fitStream(b, size)
		if o == nil || len(o) != size {
			t.Fatalf("size %d: bad fit", size)
		}
		if !bytes.HasPrefix(o, []byte("SCHl")) {
			t.Fatal("lost header")
		}
	}
}

func TestMixNeedsConsent(t *testing.T) {
	if packNeedsConsent("copyright-free") || packNeedsConsent("original") || !packNeedsConsent("2026-mix") {
		t.Fatal("only the commercial pack needs its own agreement")
	}
}
