// Package font decodes the original proportional bitmap-font metrics
// (FONT\<name>.fin) read by en2d\font2d.cpp 0x624810 [C: docs/ghidra/g8-ui.md
// sec 7, docs/ghidra/h5-ui.md]. The glyph bitmaps live in a separate atlas
// (int8x6\<name>.dds); this package only holds the metrics.
//
// File layout (little-endian, no record prefixes):
//
//	char name[32]; u16 first, last; u16 m0, m1, m2, m3; u32 ignored;
//	glyph[last-first+1] { u16 yOffset, x1, y1, x2, y2, width, height }
//
// Loader fields (font object): +0x2e m0 (max glyph width), +0x30 m1 (max
// glyph height), +0x32 m2 (line extent), +0x34 = m1 (line height), +0x36 m3
// (space advance), +0x38 extra inter-character spacing (argument of the
// constructor: 1 for every registered .fin font), +0x3a (always 0).
package font

import (
	"encoding/binary"
	"fmt"
	"strings"
)

// Glyph is one 14-byte record. The rectangle is in atlas pixels.
type Glyph struct {
	YOffset        int
	X1, Y1, X2, Y2 int
	Width, Height  int
}

// Font holds the decoded metrics of one font.
type Font struct {
	Name        string
	First, Last int
	// M0..M3 are the four header metrics (see package comment).
	M0, M1, M2, M3 int
	// Spacing is the per-glyph extra advance (font +0x38).
	Spacing int
	Glyphs  []Glyph
}

// DefaultSpacing is the spacing argument of every registered .fin font
// (0x4D6FE0 calls 0x624810(name, 1, 0)).
const DefaultSpacing = 1

// Parse decodes a .fin file.
func Parse(b []byte) (*Font, error) {
	if len(b) < 48 {
		return nil, fmt.Errorf("font: short file (%d bytes)", len(b))
	}
	name := b[:32]
	if i := strings.IndexByte(string(name), 0); i >= 0 {
		name = name[:i]
	}
	u := func(p int) int { return int(binary.LittleEndian.Uint16(b[p:])) }
	f := &Font{Name: string(name), First: u(32), Last: u(34), M0: u(36), M1: u(38), M2: u(40), M3: u(42), Spacing: DefaultSpacing}
	if f.Last < f.First {
		return nil, fmt.Errorf("font: last %d < first %d", f.Last, f.First)
	}
	n := f.Last - f.First + 1
	if 48+14*n != len(b) {
		return nil, fmt.Errorf("font: size %d, expected %d", len(b), 48+14*n)
	}
	f.Glyphs = make([]Glyph, n)
	for i := range f.Glyphs {
		p := 48 + 14*i
		f.Glyphs[i] = Glyph{YOffset: u(p), X1: u(p + 2), Y1: u(p + 4), X2: u(p + 6), Y2: u(p + 8), Width: u(p + 10), Height: u(p + 12)}
	}
	return f, nil
}

// Glyph returns the record for a character code, or false when the code is
// outside [First, Last] or the glyph width is < 1 (0x627E80).
func (f *Font) Glyph(c int) (Glyph, bool) {
	if c < f.First || c > f.Last {
		return Glyph{}, false
	}
	g := f.Glyphs[c-f.First]
	if g.Width < 1 {
		return Glyph{}, false
	}
	return g, true
}

// SpaceAdvance is the width of a space (0x20): font +0x36 = m3.
func (f *Font) SpaceAdvance() int { return f.M3 }

// LineHeight is font +0x34 (= m1).
func (f *Font) LineHeight() int { return f.M1 }

// Advance is the pen advance of character c before scaling (0x6255D0): a
// space advances m3, a glyph advances its width, a missing glyph advances m3
// (a tab 8x that), and every character adds Spacing.
func (f *Font) Advance(c int) int {
	switch {
	case c == ' ':
		return f.M3 + f.Spacing
	case c == '\t':
		return 8*f.M3 + f.Spacing
	}
	if g, ok := f.Glyph(c); ok {
		return g.Width + f.Spacing
	}
	return f.M3 + f.Spacing
}
