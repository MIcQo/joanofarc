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
// skinned weapon models, every bow-only unit (archer) draws its bow while a
// unit with a melee primary and a bow (ORLEAN, ENGLISH_LIGHT_INFANTRY) does
// not, and prewarmWeaponModels fills the cache.
func TestSkinnedWeaponsDrawn(t *testing.T) {
	t.Parallel()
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
	bows, meleeBows := 0, 0
	for _, u := range units.Units {
		it, ok := items.ByCode(u.Raw["prangeweaponid"])
		if !ok {
			continue
		}
		bone, name, ok := attachedModel(it)
		if !ok || !strings.EqualFold(bone, "bip01 L Hand") || !strings.HasSuffix(strings.ToLower(name), ".am1") {
			continue
		}
		// 0x52B970 by equipment mode (0x4F8550): a melee primary makes
		// mode 1, which draws the primary and secondary only, so a sword
		// unit's carried bow is not shown; a bow alone (mode 2) is drawn in
		// the second model slot.
		ws := loadUnitWeapons(eng, ss, items, u)
		hasBow := false
		for _, w := range ws {
			hasBow = hasBow || w.mesh == cache.load(name)
		}
		if _, melee := items.ByCode(u.Raw["pweaponid"]); melee {
			if hasBow {
				t.Fatalf("mode-1 unit %s draws its bow", u.Code)
			}
			meleeBows++
			continue
		}
		if !hasBow || ws[len(ws)-1].mesh.skinned == nil {
			t.Fatalf("bow unit %s has no attached bow", u.Code)
		}
		bows++
	}
	if bows == 0 || meleeBows == 0 {
		t.Fatalf("bow-only units %d, sword+bow units %d", bows, meleeBows)
	}
	n := len(cache.m)
	if err := eng.prewarmWeaponModels(); err != nil || len(eng.weapons.m) < n {
		t.Fatalf("prewarm: %v", err)
	}
}
