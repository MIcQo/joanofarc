package engine

import (
	"os"
	"path"
	"strings"
	"testing"

	"joanofarc/internal/format/mesh"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
)

// TestMorphFlagRows: the STD.SET MORPH rows of the stage flags point at an
// .MDA and an .MA beside the flag model, the .MA tracks name MDA frames, and
// the MDA base vertices index the SMO object's vertices (0x4B18D0,
// 0x4B0F40, 0x42F210).
func TestMorphFlagRows(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fs, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{FS: fs}
	rows := e.morphRows()
	for _, model := range []string{"english_flag", "french_flag"} {
		row, ok := rows[model]
		if !ok {
			t.Fatalf("no MORPH row for %s", model)
		}
		dir := "item/Object/Models_Items/Flags/EnglishFlag"
		if strings.HasPrefix(model, "french") {
			dir = "item/Object/Models_Items/Flags/FrenchFlag"
		}
		smo, smoPath, err := resources.LoadSMO(fs, model+".SMO", dir)
		if err != nil {
			t.Fatal(err)
		}
		mb, err := fs.ReadFile(path.Join(path.Dir(smoPath), row.MorphFile+".MDA"))
		if err != nil {
			t.Fatal(err)
		}
		mda, err := mesh.ParseMDA(mb)
		if err != nil {
			t.Fatal(err)
		}
		ab, err := fs.ReadFile(path.Join(path.Dir(smoPath), "anim", row.MorphAnim+".MA"))
		if err != nil {
			t.Fatal(err)
		}
		ma, err := mesh.ParseMA(ab, mda)
		if err != nil {
			t.Fatal(err)
		}
		anim := decorMorphAnim(mda, ma)
		keys := 0
		for _, tr := range anim.Tracks {
			keys += len(tr)
		}
		morphed := 0
		for oi, obj := range smo.Objects {
			if oi >= len(mda.Objects) || len(mda.Objects[oi].Base) == 0 {
				continue
			}
			_, vmap := decorObjectMorph(mda, oi, len(obj.Vertices))
			for _, v := range vmap {
				if v < 0 {
					t.Fatalf("%s object %d: MDA vertex outside the SMO object", model, oi)
				}
			}
			morphed += len(vmap)
		}
		if keys == 0 || morphed == 0 || anim.Duration <= 0 {
			t.Fatalf("%s: %d keys, %d morphed vertices, %v ms", model, keys, morphed, anim.Duration)
		}
		t.Logf("%s: %d SMO objects, %d morphed vertices, %d frames, %d keys, %.0f ms", model, len(smo.Objects), morphed, len(mda.Frames), keys, anim.Duration)
	}
}
