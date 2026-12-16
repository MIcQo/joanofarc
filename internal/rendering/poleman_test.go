package rendering

import (
	"os"
	"testing"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
)

func TestTexturedActorLighting(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("requires game data")
	}
	fs, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	l := resources.NewTextureLoader(fs, 0)
	dev := platform.NewNullRenderDevice()
	scene := NewScene(dev)
	defer scene.Close()
	resolve := func(name string, dirs ...string) platform.TextureID {
		tex, _, err := l.Load(name, dirs...)
		if err != nil {
			t.Fatal(err)
		}
		id := UploadTexture(dev, tex, false, false)
		scene.TrackTexture(id)
		return id
	}
	check := func(n string, id platform.TextureID, d [4]float32) {
		if id == 0 || d != ([4]float32{1, 1, 1, 1}) {
			t.Errorf("%s texture %v modulated by %v before lighting", n, id, d)
		}
	}
	for _, n := range []string{"french_poleman", "english_poleman", "mercenary_poleman", "french_archer"} {
		m, e := resources.LoadSkinnedModel(fs, n+".am1", "unit")
		if e != nil {
			t.Fatal(e)
		}
		if n == "english_poleman" && m.Mesh.Objects[0].Colors[1] != ([4]float32{1, 0, 0, 0}) {
			t.Fatal("expected opaque black export colour")
		}
		mesh := UploadSkinnedModel(dev, scene, m, resolve)
		if len(mesh.Parts) == 0 {
			t.Fatal(n)
		}
		for _, p := range mesh.Parts {
			check(n, p.Tex0, p.Diffuse)
		}
	}
	item, _, err := resources.LoadSMO(fs, "French_Sword.SMO", "item")
	if err != nil {
		t.Fatal(err)
	}
	rigid := UploadRigidModel(dev, scene, item, resolve)
	if len(rigid.planes) == 0 {
		t.Fatal("missing item")
	}
	for _, p := range rigid.planes {
		check("French_Sword", p.Tex0, p.Diffuse)
	}
}

func TestActorTexturePreservesOpacity(t *testing.T) {
	tint := [4]float32{0.25, 0.5, 0.75, 0.5}
	if got := actorDiffuse(tint, 1); got != ([4]float32{1, 1, 1, 0.5}) {
		t.Errorf("textured material = %v", got)
	}
	if got := actorDiffuse(tint, 0); got != tint {
		t.Errorf("untextured material = %v", got)
	}
}
