// Package font validates the .fin glyph-metric grammar (src/docs/04-file-formats.md §9).
package font

import (
	"encoding/binary"
	"fmt"
)

// Font: raw file (no record prefixes) read by en2d\font2d (0x624810):
// char name[32]; u16 first; u16 last; u16 m0, m1, m2, m3; u32 (ignored);
// glyph[last-first+1] { u16 v[7] }.   The glyph bitmap lives in a separate DDS atlas.
type Font struct {
	Name        string
	First, Last int
	Metrics     [4]int
	Glyphs      [][7]int
}

func Parse(b []byte) (*Font, error) {
	if len(b) < 48 {
		return nil, fmt.Errorf("short")
	}
	f := &Font{}
	nm := b[:32]
	for i, c := range nm {
		if c == 0 {
			nm = nm[:i]
			break
		}
	}
	f.Name = string(nm)
	u := func(p int) int { return int(binary.LittleEndian.Uint16(b[p:])) }
	f.First, f.Last = u(32), u(34)
	for i := 0; i < 4; i++ {
		f.Metrics[i] = u(36 + 2*i)
	}
	if f.Last < f.First {
		return nil, fmt.Errorf("last %d < first %d", f.Last, f.First)
	}
	n := f.Last - f.First + 1
	if 48+14*n != len(b) {
		return nil, fmt.Errorf("size %d, expected %d", len(b), 48+14*n)
	}
	for g := 0; g < n; g++ {
		var v [7]int
		for i := range v {
			v[i] = u(48 + 14*g + 2*i)
		}
		f.Glyphs = append(f.Glyphs, v)
	}
	return f, nil
}
