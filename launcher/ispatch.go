package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type kcpEntry struct {
	path string
	off  uint64
	sha  [20]byte
	data []byte
}

func parseKCP(b []byte) ([]kcpEntry, error) {
	if len(b) < 8 || string(b[:4]) != "KCP1" {
		return nil, errors.New("bad patch file")
	}
	n := int(binary.BigEndian.Uint32(b[4:8]))
	p := 8
	type h struct {
		path string
		off  uint64
		ln   uint32
		sha  [20]byte
	}
	hs := make([]h, n)
	for i := 0; i < n; i++ {
		pl := int(binary.BigEndian.Uint16(b[p:]))
		p += 2
		hs[i].path = string(b[p : p+pl])
		p += pl
		hs[i].off = binary.BigEndian.Uint64(b[p:])
		hs[i].ln = binary.BigEndian.Uint32(b[p+8:])
		copy(hs[i].sha[:], b[p+12:p+32])
		p += 32
	}
	out := make([]kcpEntry, n)
	for i, x := range hs {
		out[i] = kcpEntry{x.path, x.off, x.sha, b[p : p+int(x.ln)]}
		p += int(x.ln)
	}
	return out, nil
}

type isoFile struct{ off, size int64 }

// readFST returns lower-case path -> location for every file on the disc image.
func readFST(f *os.File) (map[string]isoFile, error) {
	rd := func(off int64, n int) []byte {
		b := make([]byte, n)
		f.ReadAt(b, off)
		return b
	}
	fstOff := int64(binary.BigEndian.Uint32(rd(0x424, 4)))
	fstSize := int64(binary.BigEndian.Uint32(rd(0x428, 4)))
	if fstSize < 12 || fstSize > 16<<20 {
		return nil, errors.New("this does not look like a GameCube game image")
	}
	fst := rd(fstOff, int(fstSize))
	n := int(binary.BigEndian.Uint32(fst[8:12]))
	if n*12 > len(fst) {
		return nil, errors.New("damaged game image")
	}
	names := fst[n*12:]
	nm := func(i int) string {
		o := int(binary.BigEndian.Uint32(fst[i*12:])) & 0xFFFFFF
		e := o
		for e < len(names) && names[e] != 0 {
			e++
		}
		return string(names[o:e])
	}
	res := map[string]isoFile{}
	var walk func(i, end int, dir string)
	walk = func(i, end int, dir string) {
		for i < end {
			off := int64(binary.BigEndian.Uint32(fst[i*12+4:]))
			ln := int64(binary.BigEndian.Uint32(fst[i*12+8:]))
			if fst[i*12] == 1 {
				walk(i+1, int(ln), dir+strings.ToLower(nm(i))+"/")
				i = int(ln)
				continue
			}
			res[dir+strings.ToLower(nm(i))] = isoFile{off, ln}
			i++
		}
	}
	walk(1, n, "")
	return res, nil
}

// buildPatchedGame copies src to dst and applies the Kiing's Court art patch. The original is never changed.
func buildPatchedGame(src, dst string, kcp []byte, progress func(float64)) error {
	ents, err := parseKCP(kcp)
	if err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	fst, err := readFST(in)
	if err != nil {
		return err
	}
	type target struct {
		abs  int64
		data []byte
	}
	var ts []target
	for _, e := range ents {
		fl, ok := fst[strings.ToLower(e.path)]
		if !ok || int64(e.off)+int64(len(e.data)) > fl.size {
			return errors.New("This game file is not the expected NBA Street Vol. 2 (USA) for GameCube, or it was already modified. Please pick your original, unmodified game.")
		}
		cur := make([]byte, len(e.data))
		if _, err := in.ReadAt(cur, fl.off+int64(e.off)); err != nil {
			return err
		}
		if sha1.Sum(cur) != e.sha {
			return errors.New("This game file is not the original NBA Street Vol. 2 (USA) for GameCube, or it was already modified. Please pick your original, unmodified game.")
		}
		ts = append(ts, target{fl.off + int64(e.off), e.data})
	}
	tmp := dst + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	st, _ := in.Stat()
	total := st.Size()
	buf := make([]byte, 4<<20)
	var done int64
	for {
		n, rerr := in.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				out.Close()
				os.Remove(tmp)
				return fmt.Errorf("could not write the game copy (is the disk full?): %v", werr)
			}
			done += int64(n)
			if progress != nil {
				progress(float64(done) / float64(total))
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			out.Close()
			os.Remove(tmp)
			return rerr
		}
	}
	for _, t := range ts {
		if _, err := out.WriteAt(t.data, t.abs); err != nil {
			out.Close()
			os.Remove(tmp)
			return err
		}
	}
	if err := out.Close(); err != nil {
		return err
	}
	return replaceFile(tmp, dst)
}

// replaceFile moves a freshly written file over an old one. On Windows the old game file can be held open for a
// moment (Dolphin still shutting down, or antivirus scanning the new file), which made the final rename fail with
// "Access is denied". So: try again for up to 30 seconds, moving the old copy out of the way if it cannot be deleted.
func replaceFile(tmp, dst string) error {
	var err error
	for i := 0; i < 60; i++ {
		os.Remove(dst)
		if err = os.Rename(tmp, dst); err == nil {
			return nil
		}
		if _, serr := os.Stat(dst); serr == nil {
			aside := fmt.Sprintf("%s.old%d", dst, time.Now().UnixNano())
			if os.Rename(dst, aside) == nil {
				if err = os.Rename(tmp, dst); err == nil {
					os.Remove(aside)
					return nil
				}
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	os.Remove(tmp)
	return fmt.Errorf("could not finish the game copy (Windows still has the old file open; close Dolphin and any game window, then try again): %v", err)
}

var _ = bytes.Equal

// originalCheck says "" when the file is the untouched original game this patch fits, otherwise why not.
// Only plain .iso/.gcm files can be checked this way; other formats are let through as before.
func originalCheck(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".iso", ".gcm":
	default:
		return ""
	}
	ents, err := parseKCP(currentKCP(appRoot()))
	if err != nil {
		return ""
	}
	in, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer in.Close()
	fst, err := readFST(in)
	if err != nil {
		return ""
	}
	const modified = "This is an already-modified copy of the game (not your original). Pick your original, unmodified NBA Street Vol. 2 for GameCube."
	for _, e := range ents {
		fl, ok := fst[strings.ToLower(e.path)]
		if !ok || int64(e.off)+int64(len(e.data)) > fl.size {
			return modified
		}
		cur := make([]byte, len(e.data))
		if _, err := in.ReadAt(cur, fl.off+int64(e.off)); err != nil {
			return ""
		}
		if sha1.Sum(cur) != e.sha {
			return modified
		}
	}
	return ""
}
