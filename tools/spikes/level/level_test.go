package level

import (
	"testing"

	"joaspikes/internal/testdata"
)

func TestPLN(t *testing.T) {
	files := testdata.Glob(t, ".pln")
	sectors, badIdx, formats := 0, 0, map[int]int{}
	for _, p := range files {
		ss, err := ParsePLN(testdata.Read(t, p))
		if err != nil {
			t.Errorf("%s: %v", p, err)
			continue
		}
		for _, s := range ss {
			sectors++
			badIdx += s.BadTriIndex
			formats[s.Format]++
		}
	}
	t.Logf("%d .PLN files, %d sectors, vertex formats %v", len(files), sectors, formats)
	if badIdx != 0 {
		t.Errorf("%d triangle indices out of range", badIdx)
	}
}

func TestPFD(t *testing.T) {
	files := testdata.Glob(t, ".pfd")
	grids := map[[4]int]int{}
	for _, p := range files {
		f, err := ParsePFD(testdata.Read(t, p))
		if err != nil {
			t.Errorf("%s: %v", p, err)
			continue
		}
		grids[[4]int{f.GridW, f.GridH, f.CellW, f.CellH}]++
	}
	t.Logf("%d .pfd files; grids (W+1,H+1,cellW,cellH)→count: %v", len(files), grids)
}

func TestGRI(t *testing.T) {
	files := testdata.Glob(t, ".gri")
	for _, p := range files {
		if _, err := ParseGRI(testdata.Read(t, p)); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
	t.Logf("%d .gri files: 16 RLE planes of (W+1)(H+1) bytes each, exact", len(files))
}
