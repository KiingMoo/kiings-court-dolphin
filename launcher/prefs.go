package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// The launcher listens on a random local port, so the browser's own storage resets every launch.
// Anything the page saves under a "kc" key is mirrored into prefs.json in the data folder and
// written back into the page before it starts.
var prefsMu sync.Mutex

func prefsPath() string { return filepath.Join(dataDir(), "prefs.json") }

func readPrefs() map[string]string {
	m := map[string]string{}
	if b, err := os.ReadFile(prefsPath()); err == nil {
		json.Unmarshal(b, &m)
	}
	return m
}

func prefsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		prefsMu.Lock()
		jsonOut(w, readPrefs())
		prefsMu.Unlock()
		return
	}
	var in struct {
		K string  `json:"k"`
		V *string `json:"v"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in) != nil || !strings.HasPrefix(in.K, "kc") || len(in.K) > 40 {
		http.Error(w, "bad", 400)
		return
	}
	prefsMu.Lock()
	defer prefsMu.Unlock()
	m := readPrefs()
	if in.V == nil {
		delete(m, in.K)
	} else if len(*in.V) <= 20000 {
		m[in.K] = *in.V
	}
	b, _ := json.Marshal(m)
	os.WriteFile(prefsPath(), b, 0o644)
	jsonOut(w, map[string]bool{"ok": true})
}

// indexWithPrefs serves index.html with saved prefs written into localStorage before any other script runs.
func indexWithPrefs(raw []byte) []byte {
	prefsMu.Lock()
	m := readPrefs()
	prefsMu.Unlock()
	pj, _ := json.Marshal(m)
	pj = []byte(strings.ReplaceAll(string(pj), "<", "\\u003c"))
	shim := `<script>(function(){try{var P=` + string(pj) + `;for(var k in P){localStorage.setItem(k,P[k])}
var S=Storage.prototype,si=S.setItem,ri=S.removeItem;
function post(k,v){try{fetch("/api/prefs",{method:"POST",body:JSON.stringify({k:k,v:v})})}catch(e){}}
S.setItem=function(k,v){si.call(this,k,v);if(this===localStorage&&String(k).indexOf("kc")===0)post(String(k),String(v))};
S.removeItem=function(k){ri.call(this,k);if(this===localStorage&&String(k).indexOf("kc")===0)post(String(k),null)}}catch(e){}})();</script>`
	s := string(raw)
	if i := strings.Index(s, "<head>"); i >= 0 {
		return []byte(s[:i+6] + shim + s[i+6:])
	}
	return append([]byte(shim), raw...)
}
