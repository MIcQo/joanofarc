package mesh

import (
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSMORoundTripAndStripExpansion(t *testing.T) {
	// Quad strip: 0,1,2,3 -> tris (0,1,2) and (1,3,2), plus degenerate 3,3 skipped.
	strip := []uint16{0, 1, 2, 3, 3}
	tris := StripToTriangles(strip)
	wantTris := []uint16{0, 1, 2, 1, 3, 2}
	if !reflect.DeepEqual(tris, wantTris) {
		t.Fatalf("StripToTriangles = %v, want %v", tris, wantTris)
	}

	in := &SMO{
		Sphere: [4]float32{0, 0, 0, 10},
		Objects: []SMOObject{
			{
				Colors: [4][4]float32{
					{1, 1, 1, 1}, {1, 1, 1, 1}, {0, 0, 0, 1}, {0, 0, 0, 1},
				},
				Sphere:       [4]float32{0, 0, 0, 10},
				TextureIndex: 0,
				Strip:        []uint16{0, 1, 2, 3},
				Vertices: []SMOVertex{
					{Normal: [3]float32{0, 0, 1}, Position: [3]float32{0, 0, 0}, UV: [2]float32{0, 0}},
					{Normal: [3]float32{0, 0, 1}, Position: [3]float32{1, 0, 0}, UV: [2]float32{1, 0}},
					{Normal: [3]float32{0, 0, 1}, Position: [3]float32{0, 1, 0}, UV: [2]float32{0, 1}},
					{Normal: [3]float32{0, 0, 1}, Position: [3]float32{1, 1, 0}, UV: [2]float32{1, 1}},
				},
			},
		},
		Textures: []SMOTexture{{Name: "EnglishCamp3Wall01.b"}},
	}

	raw, err := MarshalSMO(in)
	if err != nil {
		t.Fatalf("MarshalSMO: %v", err)
	}
	got, err := ParseSMO(raw)
	if err != nil {
		t.Fatalf("ParseSMO: %v", err)
	}
	if got.Trailing != 0 || len(got.Objects) != 1 || len(got.Objects[0].Triangles) != 6 || got.Textures[0].Name != "EnglishCamp3Wall01.b" {
		t.Fatalf("unexpected SMO: %+v", got)
	}
}

func FuzzParseSMO(f *testing.F) {
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = ParseSMO(data)
	})
}

// TestAllShippedSMOs carries over the T1 .SMO invariants from the mesh spike
// (1,228 files; 1 stray byte in grass03.SMO). Skips when JOA_DATA_DIR is unset.
func TestAllShippedSMOs(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set; skipping T1 SMO test")
	}
	count := 0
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
		if !strings.EqualFold(filepath.Ext(p), ".smo") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		smo, err := ParseSMO(b)
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(p), err)
			return nil
		}
		count++
		if smo.Trailing != 0 && !strings.EqualFold(filepath.Base(p), "grass03.smo") {
			t.Errorf("%s: unexpected %d trailing bytes", filepath.Base(p), smo.Trailing)
		}
		for _, obj := range smo.Objects {
			for _, v := range obj.Vertices {
				l := math.Sqrt(float64(v.Normal[0]*v.Normal[0] + v.Normal[1]*v.Normal[1] + v.Normal[2]*v.Normal[2]))
				if l != 0 && (l < 0.9 || l > 1.1) {
					t.Errorf("%s: non-unit normal len %.3f", filepath.Base(p), l)
					return nil
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("parsed %d .SMO files", count)
}
