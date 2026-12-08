package sav

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"

	"joaspikes/internal/testdata"
)

// Diagnostic (DIAG=1): diff the main character's unit record between two saves.
func TestDiffMainCharacter(t *testing.T) {
	if os.Getenv("DIAG") == "" {
		t.Skip("diagnostic; set DIAG=1")
	}
	root := testdata.Root(t)
	load := func(n string) (*UnitStats, int) {
		f, err := Parse(testdata.Read(t, filepath.Join(root, "SAVE", n)))
		if err != nil {
			t.Fatal(err)
		}
		st, err := ParseUnits(f.Sections[12].Raw)
		if err != nil {
			t.Fatal(err)
		}
		main := int(int16(binary.LittleEndian.Uint16(f.Sections[14].Recs[0])))
		return st, main
	}
	a, ma := load("Mission2-AutoSave.SAV")
	b, mb := load("joan0000.SAV")
	t.Logf("main character recno: %d / %d", ma, mb)
	find := func(st *UnitStats, recno int) []byte {
		for _, r := range st.Records {
			if int(int16(binary.LittleEndian.Uint16(r))) == recno {
				return r
			}
		}
		return nil
	}
	ra, rb := find(a, ma), find(b, mb)
	if ra == nil || rb == nil {
		t.Fatal("main character record not found")
	}
	t.Logf("code-ish strings: %q", printable(ra))
	for o := 0; o+12 <= len(ra); o++ {
		x := math.Float32frombits(binary.LittleEndian.Uint32(ra[o:]))
		y := math.Float32frombits(binary.LittleEndian.Uint32(ra[o+4:]))
		z := math.Float32frombits(binary.LittleEndian.Uint32(ra[o+8:]))
		if x > 100 && x < 17000 && y > 100 && y < 17000 && z > -2000 && z < 3000 && x != float32(int32(x)) {
			t.Logf("candidate xyz @+0x%03X: %.2f %.2f %.2f", o, x, y, z)
		}
	}
	for o := 0x02; o < 0x2E; o += 2 {
		t.Logf("lead +0x%02X  A: i16 %6d f32 %12.3f   B: i16 %6d f32 %12.3f", o, int16(binary.LittleEndian.Uint16(ra[o:])), math.Float32frombits(binary.LittleEndian.Uint32(ra[o:])), int16(binary.LittleEndian.Uint16(rb[o:])), math.Float32frombits(binary.LittleEndian.Uint32(rb[o:])))
	}
	for _, o := range []int{0x135, 0x139, 0x13D, 0x141, 0x145, 0x149, 0x14D, 0x15B, 0x15D, 0x15F, 0x161, 0x163, 0x165, 0x167} {
		t.Logf("+0x%03X i32 %d  i16 %d", o, int32(binary.LittleEndian.Uint32(ra[o:])), int16(binary.LittleEndian.Uint16(ra[o:])))
	}
	for o := 0; o+4 <= len(ra); o++ {
		if ra[o] != rb[o] {
			i1, i2 := int32(binary.LittleEndian.Uint32(ra[o:])), int32(binary.LittleEndian.Uint32(rb[o:]))
			f1, f2 := math.Float32frombits(uint32(i1)), math.Float32frombits(uint32(i2))
			s1, s2 := int16(binary.LittleEndian.Uint16(ra[o:])), int16(binary.LittleEndian.Uint16(rb[o:]))
			t.Logf("+0x%03X  i32 %d→%d  f32 %.3f→%.3f  i16 %d→%d", o, i1, i2, f1, f2, s1, s2)
		}
	}
}

func printable(b []byte) []string {
	var out []string
	cur := []byte{}
	for _, c := range b {
		if c >= 0x20 && c < 0x7f {
			cur = append(cur, c)
			continue
		}
		if len(cur) >= 4 {
			out = append(out, string(cur))
		}
		cur = cur[:0]
	}
	return out
}
