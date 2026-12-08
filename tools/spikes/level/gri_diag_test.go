package level

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"joaspikes/internal/testdata"
)

func TestGRIPlaneDiag(t *testing.T) {
	if os.Getenv("DIAG") == "" {
		t.Skip("diagnostic; set DIAG=1")
	}
	for _, p := range testdata.Glob(t, ".gri") {
		g, err := ParseGRI(testdata.Read(t, p))
		if err != nil {
			t.Fatal(err)
		}
		line := fmt.Sprintf("%-14s nTex=%2d sec=%d |", filepath.Base(p), len(g.Textures), g.Sectors)
		for k, pl := range g.Planes {
			nz, mx := 0, 0
			for _, v := range pl {
				if v != 0 {
					nz++
				}
				if int(v) > mx {
					mx = int(v)
				}
			}
			line += fmt.Sprintf(" %d:%d%%/%d", k, nz*100/len(pl), mx)
		}
		t.Log(line)
	}
}

func TestGRIRelations(t *testing.T) {
	if os.Getenv("DIAG") == "" {
		t.Skip("diagnostic; set DIAG=1")
	}
	for _, name := range []string{"scenario1/S1L1.gri", "scenario6/S6L1_3.gri", "scenario5/S5L1_1.gri"} {
		g, err := ParseGRI(testdata.Read(t, filepath.Join(testdata.Root(t), "map", name)))
		if err != nil {
			t.Fatal(err)
		}
		W := g.W + 1
		P := g.Planes
		rough := func(f func(i int) int) float64 {
			s := 0.0
			n := 0
			for y := 0; y < g.H+1; y++ {
				for x := 0; x+1 < W; x++ {
					d := f(y*W+x) - f(y*W+x+1)
					if d < 0 {
						d = -d
					}
					s += float64(d)
					n++
				}
			}
			return s / float64(n)
		}
		t.Logf("%s roughness: p4 %.2f p7 %.2f p8 %.2f | p7:p4 %.1f p4:p7 %.1f | p1 %.2f",
			name, rough(func(i int) int { return int(P[4][i]) }), rough(func(i int) int { return int(P[7][i]) }),
			rough(func(i int) int { return int(P[8][i]) }),
			rough(func(i int) int { return int(P[7][i])<<8 | int(P[4][i]) }), rough(func(i int) int { return int(P[4][i])<<8 | int(P[7][i]) }),
			rough(func(i int) int { return int(P[1][i]) }))
		// co-occurrence
		var a8not13, a13not8, both, eq123, p0zero, idx13gt11 int
		for i := range P[0] {
			z8, z13 := P[8][i] != 0, P[13][i] != 0
			switch {
			case z8 && !z13:
				a8not13++
			case z13 && !z8:
				a13not8++
			case z8 && z13:
				both++
			}
			if P[1][i] == P[2][i] && P[2][i] == P[3][i] {
				eq123++
			}
			if P[0][i] == 0 {
				p0zero++
			}
			if z13 && int(P[13][i]) > int(P[11][i]) {
				idx13gt11++
			}
		}
		t.Logf("  p8≠0&p13=0 %d, p13≠0&p8=0 %d, both %d; p1=p2=p3 %d of %d; p0=0 at %d; p13>p11 %d", a8not13, a13not8, both, eq123, len(P[0]), p0zero, idx13gt11)
		// where is p0 zero? print coords sample
		c := 0
		for i := range P[0] {
			if P[0][i] == 0 && c < 6 {
				t.Logf("  p0=0 at (%d,%d) p4=%d p7=%d", i%W, i/W, P[4][i], P[7][i])
				c++
			}
		}
	}
}

func TestGRIBlock(t *testing.T) {
	if os.Getenv("DIAG") == "" {
		t.Skip("diagnostic; set DIAG=1")
	}
	g, _ := ParseGRI(testdata.Read(t, filepath.Join(testdata.Root(t), "map", "scenario1", "S1L1.gri")))
	W := g.W + 1
	for _, k := range []int{4, 7, 8, 1, 11, 13, 9} {
		t.Logf("plane %d:", k)
		for y := 128; y < 136; y++ {
			s := ""
			for x := 100; x < 112; x++ {
				s += fmt.Sprintf("%4d", g.Planes[k][y*W+x])
			}
			t.Log(s)
		}
	}
}

func TestGRIHeightVsPLN(t *testing.T) {
	if os.Getenv("DIAG") == "" {
		t.Skip("diagnostic; set DIAG=1")
	}
	root := testdata.Root(t)
	g, _ := ParseGRI(testdata.Read(t, filepath.Join(root, "map", "scenario1", "S1L1.gri")))
	pb := testdata.Read(t, filepath.Join(root, "map", "scenario1", "S1L1.PLN"))
	secs, err := ParsePLN(pb)
	if err != nil {
		t.Fatal(err)
	}
	W := g.W + 1
	f := func(o int) float64 { return float64(math.Float32frombits(binary.LittleEndian.Uint32(pb[o:]))) }
	n := 0
	for _, s := range secs[:3] {
		for v := 0; v < s.Verts && n < 12; v += 37 {
			o := s.VtxOff + v*s.Stride
			x, y, z := f(o), f(o+4), f(o+8)
			gx, gy := x/64, y/64
			if gx != math.Trunc(gx) || gy != math.Trunc(gy) || gx < 0 || gy < 0 || int(gx) > g.W || int(gy) > g.H {
				continue
			}
			i := int(gy)*W + int(gx)
			h := int(g.Planes[8][i])<<8 | int(g.Planes[7][i])
			t.Logf("%s v%d pos (%.1f, %.1f, %.2f)  u16=%d i16=%d  ratio %.4f", s.Name, v, x, y, z, h, int16(h), z/float64(h))
			n++
		}
	}
}

func TestGRIHeightFit(t *testing.T) {
	if os.Getenv("DIAG") == "" {
		t.Skip("diagnostic; set DIAG=1")
	}
	root := testdata.Root(t)
	g, _ := ParseGRI(testdata.Read(t, filepath.Join(root, "map", "scenario1", "S1L1.gri")))
	pb := testdata.Read(t, filepath.Join(root, "map", "scenario1", "S1L1.PLN"))
	secs, _ := ParsePLN(pb)
	W := g.W + 1
	f := func(o int) float64 { return float64(math.Float32frombits(binary.LittleEndian.Uint32(pb[o:]))) }
	type cand struct {
		name string
		h    func(gx, gy int) float64
	}
	pl := g.Planes
	cands := []cand{
		{"p8:p7 [y][x]", func(x, y int) float64 { i := y*W + x; return float64(int(pl[8][i])<<8 | int(pl[7][i])) }},
		{"p8:p7 [x][y]", func(x, y int) float64 { i := x*W + y; return float64(int(pl[8][i])<<8 | int(pl[7][i])) }},
		{"i16 p8:p7 [x][y]", func(x, y int) float64 { i := x*W + y; return float64(int16(int(pl[8][i])<<8 | int(pl[7][i]))) }},
		{"p7:p4 [x][y]", func(x, y int) float64 { i := x*W + y; return float64(int(pl[7][i])<<8 | int(pl[4][i])) }},
		{"p4 [x][y]", func(x, y int) float64 { return float64(pl[4][x*W+y]) }},
	}
	for _, c := range cands {
		var sx, sy, sxx, sxy, syy float64
		n := 0.0
		for _, s := range secs {
			for v := 0; v < s.Verts; v += 3 {
				o := s.VtxOff + v*s.Stride
				x, y, z := f(o), f(o+4), f(o+8)
				gx, gy := x/64, y/64
				if gx != math.Trunc(gx) || gy != math.Trunc(gy) || gx < 0 || gy < 0 || int(gx) > g.W || int(gy) > g.H {
					continue
				}
				h := c.h(int(gx), int(gy))
				sx += h
				sy += z
				sxx += h * h
				sxy += h * z
				syy += z * z
				n++
			}
		}
		cov := sxy/n - sx/n*sy/n
		vh := sxx/n - sx/n*sx/n
		vz := syy/n - sy/n*sy/n
		a := cov / vh
		t.Logf("%-18s n=%.0f r=%.4f  z ≈ %.5f·h + %.2f", c.name, n, cov/math.Sqrt(vh*vz), a, sy/n-a*sx/n)
	}
}

func TestGRIS3Diag(t *testing.T) {
	if os.Getenv("DIAG") == "" {
		t.Skip("diagnostic; set DIAG=1")
	}
	for _, p := range testdata.Glob(t, ".gri") {
		g, _ := ParseGRI(testdata.Read(t, p))
		holes := 0
		for x := 0; x < g.W; x++ {
			for y := 0; y < g.H; y++ {
				if g.Planes[0][g.Index(x, y)] == 0 {
					holes++
				}
			}
		}
		if holes > 0 {
			t.Logf("%s interior zeros in plane 0: %d", filepath.Base(p), holes)
		}
	}
	pb := testdata.Read(t, filepath.Join(testdata.Root(t), "map", "scenario3", "S3L1_1.PLN"))
	secs, _ := ParsePLN(pb)
	xs := map[float32]bool{}
	for _, s := range secs {
		for v := 0; v < s.Verts; v++ {
			xs[math.Float32frombits(binary.LittleEndian.Uint32(pb[s.VtxOff+v*s.Stride:]))] = true
		}
	}
	var list []float64
	for x := range xs {
		list = append(list, float64(x))
	}
	sort.Float64s(list)
	t.Logf("S3L1_1.PLN distinct x: %d, first %v, last %v", len(list), list[:8], list[len(list)-3:])
}
