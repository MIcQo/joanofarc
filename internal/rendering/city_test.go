package rendering

import (
	"os"
	"testing"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
)

func cityFS(t *testing.T) *vfs.FS {
	t.Helper()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("requires shipped city data")
	}
	fs, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	return fs
}

func TestCityHousePortalSweep(t *testing.T) {
	fs := cityFS(t)
	aps, err := resources.LoadPOR(fs, "map/scenario3/S3L1_1.por")
	if err != nil || len(aps) == 0 {
		t.Fatal("city portals", err)
	}
	// House02 at (3142,10074) is west of the first portal's entire
	// horizontal span. The camera stays west of it throughout the pan.
	sec := &Sector{Name: "house02", Min: [3]float32{2932, 9864, 0}, Max: [3]float32{3352, 10284, 440}}
	scene := Scene{Sectors: []*Sector{sec}, AntiPortals: aps[:1]}
	for x := float32(1030); x <= 1060; x++ {
		cam := NewCamera(Pose{PivotX: x, PivotY: 11774, PivotZ: 300, HDirDeg: -39}, 800, 600)
		if len(scene.cullAndSortSectors(cam, &FrameStats{})) != 1 {
			t.Fatalf("house disappeared at %v", cam.EyePosition())
		}
	}
}

func TestCityTreeFenceMaterials(t *testing.T) {
	fs := cityFS(t)
	dev := platform.NewNullRenderDevice()
	scene := NewScene(dev)
	defer scene.Close()
	for _, tc := range []struct {
		file  string
		alpha []bool
	}{
		{"Vegetation/Trees/HighPolyTrees/joantree05.SMO", []bool{true, false}},
		{"Accessories/WoodFence/woodfence02.SMO", []bool{false}},
	} {
		m, _, err := resources.LoadSMO(fs, "item/Object/Models_Items/"+tc.file)
		if err != nil {
			t.Fatal(err)
		}
		planes := uploadSMOPlanes(dev, scene, m, mgl32.Ident4(), PlaneOther, func(name string, dirs ...string) platform.TextureID {
			if _, ok := resources.NewTextureLoader(fs, resources.QualityHigh).ResolvePath(name, dirs...); !ok {
				t.Error("missing", name)
			}
			return 1
		})
		if len(planes) != len(tc.alpha) {
			t.Fatal(tc.file, len(planes))
		}
		for i, p := range planes {
			alpha := tc.alpha[i]
			if p.Tex0 == 0 || p.AlphaTest != alpha || p.Transparent != alpha || p.AlphaDepth != alpha || p.DoubleSided != alpha {
				t.Errorf("%s part %d texture %d alpha test/blend/depth/two sided %v/%v/%v/%v", tc.file, i, p.Tex0, p.AlphaTest, p.Transparent, p.AlphaDepth, p.DoubleSided)
			}
		}
	}
}
