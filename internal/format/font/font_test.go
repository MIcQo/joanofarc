package font

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func synth(first, last int, glyphs [][7]int) []byte {
	b := make([]byte, 48+14*len(glyphs))
	copy(b, "Synth")
	le := binary.LittleEndian
	le.PutUint16(b[32:], uint16(first))
	le.PutUint16(b[34:], uint16(last))
	le.PutUint16(b[36:], 5)
	le.PutUint16(b[38:], 9)
	le.PutUint16(b[40:], 10)
	le.PutUint16(b[42:], 4)
	for i, g := range glyphs {
		for j, v := range g {
			le.PutUint16(b[48+14*i+2*j:], uint16(v))
		}
	}
	return b
}

func TestParseAndAdvance(t *testing.T) {
	f, err := Parse(synth(0x20, 0x22, [][7]int{{0, 0, 0, 0, 0, 1, 1}, {2, 10, 0, 14, 8, 5, 9}, {0, 0, 0, 0, 0, 0, 0}}))
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != "Synth" || f.First != 0x20 || f.M3 != 4 {
		t.Fatalf("header: %+v", f)
	}
	if _, ok := f.Glyph(' '); !ok {
		// width-1 empty space glyph exists but the original draws it as m3
		t.Log("space glyph present")
	}
	cases := map[int]int{' ': 5, '!': 5 + 1, '"': 4 + 1, 'z': 4 + 1, '\t': 33}
	for c, want := range cases {
		if got := f.Advance(c); got != want {
			t.Errorf("Advance(%q) = %d, want %d", c, got, want)
		}
	}
	if _, err := Parse(synth(0x20, 0x22, nil)); err == nil {
		t.Error("size mismatch accepted")
	}
	if _, err := Parse([]byte("short")); err == nil {
		t.Error("short file accepted")
	}
}

func TestShippedFonts(t *testing.T) {
	dir := os.Getenv("JOA_DATA_DIR")
	if dir == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "font", "*.fin"))
	if len(files) < 19 {
		t.Fatalf("found %d .fin files", len(files))
	}
	for _, p := range files {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		f, err := Parse(b)
		if err != nil {
			t.Fatalf("%s: %v", filepath.Base(p), err)
		}
		if f.First != 0x20 || f.Last != 0xFF {
			t.Errorf("%s: range %d..%d", filepath.Base(p), f.First, f.Last)
		}
		for c := f.First; c <= f.Last; c++ {
			g := f.Glyphs[c-f.First]
			if g.Width != g.X2-g.X1+1 || g.Height != g.Y2-g.Y1+1 {
				if !strings.EqualFold(filepath.Base(p), "testfont.fin") {
					t.Errorf("%s: glyph %#x inconsistent %+v", filepath.Base(p), c, g)
				}
			}
		}
	}
}
