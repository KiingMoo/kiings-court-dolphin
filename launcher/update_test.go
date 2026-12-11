package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestUpdate(t *testing.T) {
	root := t.TempDir()
	kcp, _ := os.ReadFile("assets/courts.kcp")
	sum := sha256.Sum256(kcp)
	good := hex.EncodeToString(sum[:])
	var mf string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/m.json":
			w.Write([]byte(mf))
		case "/p.kcp":
			w.Write(kcp)
		}
	}))
	defer srv.Close()
	if _, _, ok, err := checkUpdate("", root); ok || err != nil {
		t.Fatal("empty url must do nothing")
	}
	mf = `{"version":1,"url":"` + srv.URL + `/p.kcp","sha256":"` + good + `"}`
	if _, _, ok, _ := checkUpdate(srv.URL+"/m.json", root); ok {
		t.Fatal("same version must not update")
	}
	mf = `{"version":2,"url":"` + srv.URL + `/p.kcp","sha256":"deadbeef"}`
	if _, _, ok, err := checkUpdate(srv.URL+"/m.json", root); ok || err == nil {
		t.Fatal("bad checksum must be refused")
	}
	if installedPatchVersion(root) != 1 {
		t.Fatal("version changed on refused update")
	}
	mf = `{"version":2,"url":"` + srv.URL + `/p.kcp","sha256":"` + good + `","notes":"new courts"}`
	v, n, ok, err := checkUpdate(srv.URL+"/m.json", root)
	if !ok || err != nil || v != 2 || n != "new courts" {
		t.Fatalf("update failed %v %v %v", ok, err, v)
	}
	if installedPatchVersion(root) != 2 || len(currentKCP(root)) != len(kcp) {
		t.Fatal("update not picked up")
	}
}
