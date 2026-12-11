package level

import (
	"encoding/binary"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGRIRoundTripAndSemantics(t *testing.T) {
	in := &GRI{
		W:           2,
		H:           2,
		Sectors:     1,
		SectorNames: []string{"sector_0"},
		Textures:    [][2]string{{"drygrass_L01", "none"}},
	}
	want := (in.W + 1) * (in.H + 1)
	for s := 0; s < 16; s++ {
		in.Planes[s] = make([]byte, want)
	}
	// Mark interior cells present (plane 0 = 1), border cells 0.
	for x := 0; x < in.W; x++ {
		for y := 0; y < in.H; y++ {
			in.Planes[0][in.Index(x, y)] = 1
		}
	}
	// Set height -256 at (1, 1): int16(-256) = 0xFF00 -> p7=0x00, p8=0xFF (exercises RLE 0xFF escape!).
	i11 := in.Index(1, 1)
	in.Planes[7][i11] = 0x00
	in.Planes[8][i11] = 0xFF
	// Set height +513 at (0, 2): 0x0201 -> p7=0x01, p8=0x02.
	i02 := in.Index(0, 2)
	in.Planes[7][i02] = 0x01
	in.Planes[8][i02] = 0x02
	// Set vertex RGB at (1, 1) = (200, 180, 160).
	in.Planes[1][i11] = 200
	in.Planes[2][i11] = 180
	in.Planes[3][i11] = 160
	in.Planes[4][i11] = 128

	raw, err := MarshalGRI(in)
	if err != nil {
		t.Fatalf("MarshalGRI: %v", err)
	}
	got, err := ParseGRI(raw)
	if err != nil {
		t.Fatalf("ParseGRI: %v", err)
	}
	if got.W != 2 || got.H != 2 || len(got.Textures) != 1 || got.Textures[0][0] != "drygrass_L01" {
		t.Fatalf("header mismatch: %+v", got)
	}
	if got.Height(1, 1) != -256 {
		t.Fatalf("Height(1,1) = %d, want -256", got.Height(1, 1))
	}
	if got.Height(0, 2) != 513 {
		t.Fatalf("Height(0,2) = %d, want 513", got.Height(0, 2))
	}
	if !got.CellPresent(0, 0) || got.CellPresent(2, 0) || got.CellPresent(0, 2) {
		t.Fatalf("CellPresent mismatch")
	}
	if rgb := got.VertexRGB(1, 1); rgb != [3]uint8{200, 180, 160} {
		t.Fatalf("VertexRGB(1,1) = %v", rgb)
	}
	if got.BlendWeight(1, 1) != 128 {
		t.Fatalf("BlendWeight(1,1) = %d", got.BlendWeight(1, 1))
	}
}

func TestParsePORSTGAndCM(t *testing.T) {
	porSrc := []byte(`Anti-Portal Number: 1
Anti-Portal { ((0,0,0),(100,0,0),(100,0,200),(0,0,200)) Pos1: (0,0,0) Pos2: (100,0,200) Center: (50,0,100) HDir: 1.57 VDir: 0.0 }
`)
	aps, err := ParsePOR(porSrc)
	if err != nil || len(aps) != 1 || aps[0].Center != [3]float32{50, 0, 100} || aps[0].HDir != float32(1.57) {
		t.Fatalf("ParsePOR = (%+v, %v)", aps, err)
	}

	stgSrc := []byte(`CreateGrid
{
	X:256;
	Y:256;
}
CreateSceneSector
{
	index_x:0;
	index_y:1;
	X1:0;
	X2:1024;
	Y1:1024;
	Y2:2048;
	Z1:-1000;
	Z2:2000;
}
CreateObject
{
	ObjectName:Tree01;
	ObjectFile:tree01.smo;
	Path:Object\;
	X:500;
	Y:1200;
	Z:32;
	HD:90;
	Scale:1.25;
}
`)
	st, err := ParseSTG(stgSrc)
	if err != nil {
		t.Fatalf("ParseSTG: %v", err)
	}
	if st.GridX != 256 || len(st.Sectors) != 1 || st.Sectors[0].Y2 != 2048 || len(st.Props) != 1 || st.Props[0].ObjectFile != "tree01.smo" || st.Props[0].Scale != 1.25 {
		t.Fatalf("ParseSTG mismatch: %+v", st)
	}

	cmSrc := []byte(`CreateCameraTrackArray { size:1; }
CreateCameraAnimatedTrack
{
	map_name:S2L1;
	track_name:joan_cut_scene_1;
	track_point_count:2;
	frame_time:0;
	x:100.5f;
	y:200.0f;
	z:50.0f;
	h_dir:45.0f;
	v_dir:20.0f;
	rot_a:0.0f;
	cam_dist:200.0f;
	frame_time:5000;
	x:150.0f;
	y:250.0f;
	z:60.0f;
	h_dir:405.0f;
	v_dir:25.0f;
	rot_a:0.0f;
	cam_dist:200.0f;
}
`)
	tracks, err := ParseCM(cmSrc)
	if err != nil || len(tracks) != 1 || tracks[0].TrackName != "joan_cut_scene_1" || len(tracks[0].Keyframes) != 2 || tracks[0].Keyframes[1].HDir != 405.0 {
		t.Fatalf("ParseCM = (%+v, %v)", tracks, err)
	}
}

func FuzzParseGRI(f *testing.F) {
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = ParseGRI(data)
		_, _ = ParsePLN(data)
	})
}

func globExt(t *testing.T, root, ext string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			n := strings.ToLower(d.Name())
			if p != root && (n == "src" || n == "re") && filepath.Dir(p) == root {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.EqualFold(filepath.Ext(p), ext) {
			out = append(out, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestGRIHeightMatchesPLN carries over the exact spike invariant: .gri height
// int16(p8<<8|p7) equals every grid-aligned .PLN vertex (except known Q3.18
// stale cache S3L1_2.PLN). Skips when JOA_DATA_DIR is unset.
func TestGRIHeightMatchesPLN(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set; skipping T1 GRI vs PLN test")
	}
	knownPLNMismatch := map[string]bool{"S3L1_2.PLN": true}
	for _, pp := range globExt(t, root, ".pln") {
		gp := strings.TrimSuffix(pp, filepath.Ext(pp)) + ".gri"
		gb, err := os.ReadFile(gp)
		if err != nil {
			continue
		}
		g, err := ParseGRI(gb)
		if err != nil {
			t.Fatalf("%s: %v", gp, err)
		}
		pb, err := os.ReadFile(pp)
		if err != nil {
			t.Fatal(err)
		}
		secs, err := ParsePLN(pb)
		if err != nil {
			t.Fatalf("%s: %v", pp, err)
		}
		f := func(o int) float64 { return float64(math.Float32frombits(binary.LittleEndian.Uint32(pb[o:]))) }
		checked, bad := 0, 0
		for _, s := range secs {
			for v := 0; v < s.Verts; v++ {
				o := s.VtxOff + v*s.Stride
				gx, gy := f(o)/GridCellSize, f(o+4)/GridCellSize
				if gx != math.Trunc(gx) || gy != math.Trunc(gy) || gx < 0 || gy < 0 || int(gx) > g.W || int(gy) > g.H {
					continue
				}
				checked++
				if float64(g.Height(int(gx), int(gy))) != f(o+8) {
					bad++
				}
			}
		}
		if knownPLNMismatch[filepath.Base(pp)] {
			continue
		}
		if checked == 0 || bad > 0 {
			t.Errorf("%s: height mismatch %d/%d", filepath.Base(pp), bad, checked)
		}
	}
}

func TestGRIPlane0BorderShipped(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set; skipping T1 GRI border test")
	}
	for _, p := range globExt(t, root, ".gri") {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		g, err := ParseGRI(b)
		if err != nil {
			t.Fatalf("%s: %v", filepath.Base(p), err)
		}
		for x := 0; x <= g.W; x++ {
			for y := 0; y <= g.H; y++ {
				if (x == g.W || y == g.H) && g.Planes[0][g.Index(x, y)] != 0 {
					t.Fatalf("%s: plane 0 at border (%d,%d) = %d", filepath.Base(p), x, y, g.Planes[0][g.Index(x, y)])
				}
			}
		}
	}
}

func TestUsePLN(t *testing.T) {
	now := time.Now()
	old := now.Add(-time.Hour)
	cases := []struct {
		gri, plnEx, ok bool
		pln, griM      time.Time
		want           bool
	}{
		{true, true, true, now, old, true},
		{true, true, true, old, now, false},
		{true, true, true, now, now, false},
		{true, true, false, now, old, false},
		{true, false, true, now, old, false},
		{false, true, true, now, old, false},
	}
	for i, c := range cases {
		if got := UsePLN(c.gri, c.pln, c.griM, c.plnEx, c.ok); got != c.want {
			t.Errorf("case %d: got %v", i, got)
		}
	}
}

func TestParseSTGWaterRegions(t *testing.T) {
	st, err := ParseSTG([]byte("CreateWater\n{\n\tWaterName:Water 6;\n\tWaterSoundCode:none;\n\tX:100.0;\n\tY:200.0;\n\tZ:8.0;\n\tWIDTH:40.0;\n\tLENGTH:20.0;\n}\n"))
	if err != nil || st.Waters != 1 || len(st.WaterRegions) != 1 {
		t.Fatalf("%v %+v", err, st)
	}
	w := st.WaterRegions[0]
	x0, y0, x1, y1 := w.Bounds()
	if w.SoundCode != "" || w.Z != 8 || x0 != 80 || x1 != 120 || y0 != 190 || y1 != 210 {
		t.Fatalf("%+v", w)
	}
}
