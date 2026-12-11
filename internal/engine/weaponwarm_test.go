package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/resources"
)

// TestSkinnedWeaponsDrawn: bows (.AM1, bip01 L Hand) and AM1 swords load as
// skinned weapon models, every unit with such a primary weapon gets an
// attached weapon, and prewarmWeaponModels fills the cache.
func TestSkinnedWeaponsDrawn(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	eng, err := Boot(BootOptions{ConfigPath: filepath.Join(t.TempDir(), "joa.toml"), DataDir: root, Headless: true,
		Width: 640, Height: 480, Mission: 1, Play: true, Actor: "JOAN_OF_ARC", Scheme: "K", NoAI: true,
		SimSeed: 7, CosmeticSeed: 7, Pose: "8200,4950,0,0,25,0,500"})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	ss := eng.preview.stage
	cache := eng.weaponsFor(ss)
	for _, n := range []string{"f_bmlb.am1", "bur_longbow.am1", "itm_Warbrand.am1"} {
		w := cache.load(n)
		if w == nil || w.skinned == nil || len(w.palette) == 0 {
			t.Fatalf("%s not loaded as a skinned weapon", n)
		}
		if p := w.planes("weapon", mgl32.Ident4()); len(p) == 0 || len(p[0].Bones) != len(w.palette) {
			t.Fatalf("%s: planes %d", n, len(p))
		}
	}
	items, err := resources.LoadItems(eng.FS)
	if err != nil {
		t.Fatal(err)
	}
	units, err := resources.LoadUnits(eng.FS)
	if err != nil {
		t.Fatal(err)
	}
	bows := 0
	for _, u := range units.Units {
		it, ok := items.ByCode(u.Raw["prangeweaponid"])
		if !ok {
			continue
		}
		bone, name, ok := attachedModel(it)
		if !ok || !strings.EqualFold(bone, "bip01 L Hand") || !strings.HasSuffix(strings.ToLower(name), ".am1") {
			continue
		}
		if ws := loadUnitWeapons(eng, ss, items, u); len(ws) == 0 || ws[len(ws)-1].mesh.skinned == nil {
			t.Fatalf("bow unit %s has no attached weapon", u.Code)
		}
		bows++
	}
	if bows == 0 {
		t.Fatal("no bow unit found")
	}
	n := len(cache.m)
	if err := eng.prewarmWeaponModels(); err != nil || len(eng.weapons.m) < n {
		t.Fatalf("prewarm: %v", err)
	}
}
