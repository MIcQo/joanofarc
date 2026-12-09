package level

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func syntheticPFD() *PFD {
	return &PFD{
		Models: []PFDModel{{Raw: append([]byte(`Object\Wall01`), 0, 0, 0)}},
		Points: [][3]int32{{0, 0, 0}, {100, 0, 0}, {100, 100, 0}, {0, 100, 0}, {200, 0, 50}, {200, 100, 50}},
		Polys: []PFDPoly{
			{Flag: 0, BBox: [6]int32{0, 0, 0, 100, 100, 0}, Verts: []int32{1, 2, 3, 4}},
			{Flag: 1, BBox: [6]int32{100, 0, 0, 200, 100, 50}, ModelRef: 1, Verts: []int32{2, 5, 6, 3}},
		},
		// Side 2 of polygon 1 (points 2→3) is side 4 of polygon 2 (points 3→2).
		Edges:    []PFDEdge{{PolyA: 1, SideA: 2, PolyB: 2, SideB: 4}},
		Grid:     &PFDGrid{Cols: 2, Rows: 2, CellW: 64, CellH: 64, Values: []int32{1, 2, 3, -4}},
		GridFlag: 1,
	}
}

func TestPFDRoundTrip(t *testing.T) {
	in := syntheticPFD()
	raw, err := MarshalPFD(in)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParsePFD(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.Models[0].Path() != `Object\Wall01` || len(got.Polys) != 2 || got.Polys[1].ModelRef != 1 ||
		got.Edges[0] != in.Edges[0] || got.Grid.At(1, 1) != -4 || got.Grid.At(1, 0) != 2 {
		t.Fatalf("round trip mismatch: %+v", got)
	}
	again, err := MarshalPFD(got)
	if err != nil || !bytes.Equal(again, raw) {
		t.Fatalf("re-marshal differs (%v)", err)
	}
	// No grid: a single zero flag ends the file.
	in.Grid, in.GridFlag = nil, 0
	raw, _ = MarshalPFD(in)
	if got, err = ParsePFD(raw); err != nil || got.Grid != nil {
		t.Fatalf("grid-less parse = %v, %v", got, err)
	}
	if _, err := ParsePFD(append(raw, 0)); err == nil {
		t.Fatal("trailing byte accepted")
	}
}

func FuzzParsePFD(f *testing.F) {
	raw, _ := MarshalPFD(syntheticPFD())
	f.Add(raw)
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := ParsePFD(data)
		if err != nil {
			return
		}
		out, err := MarshalPFD(p)
		if err != nil || !bytes.Equal(out, data) {
			t.Fatalf("accepted input does not round-trip (%v)", err)
		}
	})
}

// knownStaleHeightGrid lists stages whose .pfd height grid does not follow the
// shipped .gri (825 of 66,049 vertices differ in S7L1_3).
var knownStaleHeightGrid = map[string]bool{"S7L1_3.pfd": true}

// TestShippedPFD: every .pfd parses and re-marshals byte-exactly, and the
// structural facts the navigation code relies on hold (S07 §3.1).
func TestShippedPFD(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	files := globExt(t, root, ".pfd")
	if len(files) == 0 {
		t.Skip("no .pfd files")
	}
	polys, edges, gridChecked, sameDir := 0, 0, 0, 0
	for _, p := range files {
		name := filepath.Base(p)
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		f, err := ParsePFD(raw)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		out, err := MarshalPFD(f)
		if err != nil || !bytes.Equal(out, raw) {
			t.Errorf("%s: not byte-exact (%v)", name, err)
		}
		polys += len(f.Polys)
		edges += len(f.Edges)
		for i, poly := range f.Polys {
			var bb [6]int32
			for k, vi := range poly.Verts {
				if vi < 1 || int(vi) > len(f.Points) {
					t.Fatalf("%s polygon %d: vertex index %d out of range", name, i+1, vi)
				}
				pt := f.Points[vi-1]
				for a := 0; a < 3; a++ {
					if k == 0 || pt[a] < bb[a] {
						bb[a] = pt[a]
					}
					if k == 0 || pt[a] > bb[a+3] {
						bb[a+3] = pt[a]
					}
				}
			}
			if bb != poly.BBox {
				t.Errorf("%s polygon %d: bbox %v, vertices give %v", name, i+1, poly.BBox, bb)
			}
			if poly.ModelRef < 0 || int(poly.ModelRef) > len(f.Models) {
				t.Errorf("%s polygon %d: model ref %d", name, i+1, poly.ModelRef)
			}
		}
		side := func(poly int32, s int32) [2]int32 {
			v := f.Polys[poly-1].Verts
			return [2]int32{v[s-1], v[int(s)%len(v)]}
		}
		for _, e := range f.Edges {
			a, b := side(e.PolyA, e.SideA), side(e.PolyB, e.SideB)
			switch {
			case a[0] == b[1] && a[1] == b[0]:
			case a == b:
				sameDir++ // one portal in S7L1_2 (a clockwise neighbour)
			default:
				t.Errorf("%s: portal %+v sides %v / %v do not share points", name, e, a, b)
			}
		}
		if f.Grid == nil {
			t.Errorf("%s: no height grid", name)
			continue
		}
		gp := strings.TrimSuffix(p, filepath.Ext(p)) + ".gri"
		graw, err := os.ReadFile(gp)
		if err != nil {
			continue // world maps (…w.pfd) have no .gri
		}
		g, err := ParseGRI(graw)
		if err != nil {
			t.Fatal(err)
		}
		if int(f.Grid.Cols) != g.W+1 || int(f.Grid.Rows) != g.H+1 || f.Grid.CellW != GridCellSize {
			t.Errorf("%s: grid %dx%d cell %d vs .gri %dx%d", name, f.Grid.Cols, f.Grid.Rows, f.Grid.CellW, g.W+1, g.H+1)
			continue
		}
		bad := 0
		for x := 0; x <= g.W; x++ {
			for y := 0; y <= g.H; y++ {
				if f.Grid.At(x, y) != int32(g.Height(x, y)) {
					bad++
				}
			}
		}
		gridChecked++
		if bad > 0 && !knownStaleHeightGrid[name] {
			t.Errorf("%s: %d height-grid vertices differ from .gri", name, bad)
		}
	}
	t.Logf("%d .pfd files byte-exact: %d polygons, %d portals (%d with same-direction sides); %d height grids checked against .gri", len(files), polys, edges, sameDir, gridChecked)
	if sameDir > 1 {
		t.Errorf("%d same-direction portals, want at most 1", sameDir)
	}
}

// TestShippedPLN carries over the retired level spike's .PLN invariants: every
// cache parses, 354 sectors in all, every triangle index is below the
// sector's vertex count and every sector uses vertex format 2 (60 bytes).
func TestShippedPLN(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	files := globExt(t, root, ".pln")
	if len(files) == 0 {
		t.Skip("no .PLN files")
	}
	sectors := 0
	for _, p := range files {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		ss, err := ParsePLN(raw)
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(p), err)
			continue
		}
		for _, s := range ss {
			sectors++
			if s.BadTriIndex != 0 {
				t.Errorf("%s/%s: %d triangle indices out of range", filepath.Base(p), s.Name, s.BadTriIndex)
			}
			if s.Format != 2 || s.Stride != 60 {
				t.Errorf("%s/%s: vertex format %d stride %d", filepath.Base(p), s.Name, s.Format, s.Stride)
			}
		}
	}
	t.Logf("%d .PLN files, %d sectors", len(files), sectors)
	if sectors != 354 {
		t.Errorf("%d sectors, want 354", sectors)
	}
}
