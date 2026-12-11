package main

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
)

// cisoToISO unpacks a GameCube .ciso into a plain .iso without Dolphin's converter,
// which pops up warnings for trimmed files. A CISO is a 0x8000 header (magic, block
// size, one byte per block saying whether it is stored) followed by the stored blocks.
func cisoToISO(src, dst string) error {
	const gcSize = 1459978240
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	hdr := make([]byte, 0x8000)
	if _, err := io.ReadFull(in, hdr); err != nil || string(hdr[:4]) != "CISO" {
		return errors.New("This does not look like a valid .ciso file. Please pick a plain .iso of NBA Street Vol. 2.")
	}
	bs := int64(binary.LittleEndian.Uint32(hdr[4:8]))
	if bs < 0x8000 || bs > 64<<20 {
		return errors.New("This .ciso file has an unexpected layout. Please pick a plain .iso of NBA Street Vol. 2.")
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	buf := make([]byte, bs)
	for i := 0; i < len(hdr)-8; i++ {
		if hdr[8+i] == 0 {
			continue
		}
		off := int64(i) * bs
		if off >= gcSize {
			break
		}
		n, err := io.ReadFull(in, buf)
		if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
			return err
		}
		if n == 0 {
			break
		}
		if _, err := out.WriteAt(buf[:n], off); err != nil {
			return err
		}
	}
	return out.Truncate(gcSize)
}
