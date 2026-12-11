package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// updateURL is where the version file lives (for example a GitHub release asset).
// Empty means updates are off. Set it only when Javon picks the hosting and approves a release.
const updateURL = ""

// patchVersion is the version of the art/changes baked into this installer.
const patchVersion = 1

type manifest struct {
	Version int    `json:"version"`
	URL     string `json:"url"`
	SHA256  string `json:"sha256"`
	Notes   string `json:"notes"`
}

func patchFile(root string) string { return filepath.Join(root, "patch.kcp") }
func patchVerFile(root string) string { return filepath.Join(root, "patch_version.txt") }

func installedPatchVersion(root string) int {
	b, err := os.ReadFile(patchVerFile(root))
	if err != nil {
		return patchVersion
	}
	n := 0
	for _, c := range string(b) {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	if n < patchVersion {
		return patchVersion
	}
	return n
}

// currentKCP returns the newest patch data: a downloaded update if there is one, else the built-in one.
func currentKCP(root string) []byte {
	if b, err := os.ReadFile(patchFile(root)); err == nil && installedPatchVersion(root) > patchVersion {
		if _, perr := parseKCP(b); perr == nil {
			return b
		}
	}
	b, _ := assetFS.ReadFile("assets/courts.kcp")
	return b
}

// checkUpdate asks the manifest URL for a newer patch. It never changes anything unless the download
// is complete and its checksum matches. Returns the new version, notes, and whether an update was installed.
func checkUpdate(manifestURL, root string) (int, string, bool, error) {
	if manifestURL == "" {
		return 0, "", false, nil
	}
	cl := &http.Client{Timeout: 8 * time.Second}
	r, err := cl.Get(manifestURL)
	if err != nil {
		return 0, "", false, err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return 0, "", false, errors.New("update server said " + r.Status)
	}
	var m manifest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&m); err != nil {
		return 0, "", false, err
	}
	if m.Version <= installedPatchVersion(root) {
		return m.Version, "", false, nil
	}
	cl2 := &http.Client{Timeout: 60 * time.Second}
	d, err := cl2.Get(m.URL)
	if err != nil {
		return 0, "", false, err
	}
	defer d.Body.Close()
	data, err := io.ReadAll(io.LimitReader(d.Body, 200<<20))
	if err != nil {
		return 0, "", false, err
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != m.SHA256 {
		return 0, "", false, errors.New("the update did not download correctly, so it was not used")
	}
	if _, err := parseKCP(data); err != nil {
		return 0, "", false, err
	}
	if err := os.WriteFile(patchFile(root)+".new", data, 0o644); err != nil {
		return 0, "", false, err
	}
	if err := os.Rename(patchFile(root)+".new", patchFile(root)); err != nil {
		return 0, "", false, err
	}
	os.WriteFile(patchVerFile(root), []byte(itoa(m.Version)), 0o644)
	return m.Version, m.Notes, true, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}
