package resources

import (
	"os"
	"testing"

	"joanofarc/internal/resources/vfs"
)

func TestItemEffectGroups(t *testing.T) {
	d, err := ParseItemDef("x", []byte("VERSION 1.0\nMinLevel : 2\nAdditionalEffectType : STRENGTH\nAdditionalEffectValue : 5\nAdditionalEffectIncValue : 3\nAdditionalEffectType : MORALE_BASE\nAdditionalEffectValue : 10\nAdditionalEffectIncValue : 0\nEffectiveRequirementType : MAX_HIT_POINT\nEffectiveRequirementValue : 50\nEffectiveRequirementIncValue : 0\nEffectiveWhen : OVER\nEND\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Effects) != 3 || len(d.Requirements) != 1 || !d.Requirements[0].Over || d.Requirements[0].Type != 1 {
		t.Fatalf("%+v %+v", d.Effects, d.Requirements)
	}
	if v, ok := d.EffectValue(3, 4); !ok || v != 11 {
		t.Errorf("value %d %v", v, ok)
	}
	if _, ok := d.EffectValue(4, 4); ok {
		t.Error("absent effect")
	}
}

func TestRealItemEffects(t *testing.T) {
	dir := os.Getenv("JOA_DATA_DIR")
	if dir == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(dir)
	if err != nil {
		t.Skip(err)
	}
	cat, err := LoadItems(fsys)
	if err != nil {
		t.Fatal(err)
	}
	pa, ok := cat.ByCode("pa_gryphons")
	if !ok || len(pa.Effects) != 5 {
		t.Fatalf("pa_gryphons effects %d", len(pa.Effects))
	}
	g, ok := cat.ByCode("Gryphon")
	if !ok || len(g.Requirements) != 2 || !g.Requirements[0].Over || !g.Requirements[1].Over {
		t.Fatalf("Gryphon requirements %+v", g.Requirements)
	}
	if g.Requirements[0].Type != 1 || g.Requirements[1].Type != 2 {
		t.Errorf("types %+v", g.Requirements)
	}
}

func TestItemProFlagsAndWeaponClass(t *testing.T) {
	def, err := ParseItemDef("X", []byte("ItemUsage : MAIN\r\nNeedCollision : 1\r\nSkipIntersectWithItem : 1\r\nCanTransparent : 1\r\nModifyCamera : 0\r\nEnlargeSceneSector : 1\r\nHasPath : 2\r\nHasEmitter : 1\r\nBlurVertexCtr : 2\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	if def.ItemUsage != ItemUsageMain || !def.NeedCollision || !def.SkipIntersectWithItem || !def.CanTransparent ||
		def.ModifyCamera || !def.EnlargeSceneSector || def.HasPath != 2 || !def.HasEmitter || def.BlurVertexCtr != 2 {
		t.Errorf("flags = %+v", def)
	}
	if d2, _ := ParseItemDef("Y", []byte("ItemUsage : AI\r\n")); d2.ItemUsage != ItemUsageAI {
		t.Error("AI usage")
	}
	if d3, _ := ParseItemDef("Z", []byte("Price : 1\r\n")); d3.ItemUsage != ItemUsageBoth {
		t.Error("default BOTH")
	}
	if WeaponClassID("2hammer") != 3 || WeaponClassID("SHIELD") != 9 || WeaponClassID("DEFAULT") != 0 || WeaponClassID("AXE") != -1 {
		t.Error("weapon classes")
	}
}
