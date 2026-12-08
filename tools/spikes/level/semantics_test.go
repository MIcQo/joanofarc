package level

import (
	"encoding/binary"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"joaspikes/internal/testdata"
)

// S3L1_2.PLN: 227 grid-aligned vertices only, none matches S3L1_2.gri (open question Q3.18).
var knownPLNMismatch = map[string]bool{"S3L1_2.PLN": true}

// .gri height = int16(p8:p7), column-major, checked against every grid-aligned .PLN vertex.
func TestGRIHeightMatchesPLN(t *testing.T) {
	plns := testdata.Glob(t, ".pln")
	if len(plns) == 0 {
		t.Skip("no .PLN files")
	}
	for _, pp := range plns {
		gp := strings.TrimSuffix(pp, filepath.Ext(pp)) + ".gri"
		g, err := ParseGRI(testdata.Read(t, gp))
		if err != nil {
			t.Logf("%s: no matching .gri (%v)", filepath.Base(pp), err)
			continue
		}
		pb := testdata.Read(t, pp)
		secs, err := ParsePLN(pb)
		if err != nil {
			t.Fatal(err)
		}
		f := func(o int) float64 { return float64(math.Float32frombits(binary.LittleEndian.Uint32(pb[o:]))) }
		cell := 64.0 // grid spacing is 64 units on every stage (S1: 256 cells, S3/S5: 220 cells)
		checked, bad := 0, 0
		for _, s := range secs {
			for v := 0; v < s.Verts; v++ {
				o := s.VtxOff + v*s.Stride
				gx, gy := f(o)/cell, f(o+4)/cell
				if gx != math.Trunc(gx) || gy != math.Trunc(gy) || gx < 0 || gy < 0 || int(gx) > g.W || int(gy) > g.H {
					continue
				}
				checked++
				if float64(g.Height(int(gx), int(gy))) != f(o+8) {
					if bad < 4 {
						t.Logf("  %s %s (%.0f,%.0f) z=%.1f height=%d", filepath.Base(pp), s.Name, f(o), f(o+4), f(o+8), g.Height(int(gx), int(gy)))
					}
					bad++
				}
			}
		}
		t.Logf("%s: %d grid-aligned vertices, %d mismatches", filepath.Base(pp), checked, bad)
		if knownPLNMismatch[filepath.Base(pp)] {
			t.Logf("  known exception (Q3.18): mostly non-grid mesh, heights do not follow its .gri")
			continue
		}
		if checked == 0 || bad > 0 {
			t.Errorf("%s: height rule failed (%d/%d)", filepath.Base(pp), bad, checked)
		}
	}
}

// Plane 0 = "cell present" flag of the cell whose min corner is this vertex: always 0 on the
// last row/column (no cell); interior zeros are terrain holes (3 each in S3L1_2 and S5L1_2).
func TestGRIPlane0Border(t *testing.T) {
	for _, p := range testdata.Glob(t, ".gri") {
		g, err := ParseGRI(testdata.Read(t, p))
		if err != nil {
			t.Fatal(err)
		}
		for x := 0; x <= g.W; x++ {
			for y := 0; y <= g.H; y++ {
				border := x == g.W || y == g.H
				if border && g.Planes[0][g.Index(x, y)] != 0 {
					t.Fatalf("%s: plane 0 at (%d,%d) = %d", filepath.Base(p), x, y, g.Planes[0][g.Index(x, y)])
				}
			}
		}
	}
}
