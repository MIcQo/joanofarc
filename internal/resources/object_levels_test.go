package resources

import (
	"os"
	"testing"

	"joanofarc/internal/format/text"
	"joanofarc/internal/resources/vfs"
)

func TestParseObjectProtoSynthetic(t *testing.T) {
	doc, err := text.ParseKeyValue([]byte("ItemClass : Gate\nItemType : Castle Gate\nModel : base.am1\nStructionType : WoodDoor\n" +
		"HP : 1500\nnotBlock : 1\nNeedKey : 1\nModelLevel : 2\nLevelMargin : 0\nModelName : a.am1\nAnimName : default\n" +
		"LevelMargin : 700\nAnimName : crack\nWidth : 10\nHeight : 240\nEND\n"))
	if err != nil {
		t.Fatal(err)
	}
	p := ParseObjectProto(doc, "Gate")
	if p.HP != 1500 || p.NotBlock != 1 || p.NeedKey != 1 || len(p.Levels) != 2 || p.Width != 10 || p.Height != 240 {
		t.Fatalf("%+v", p)
	}
	if l := p.Levels[0]; l.Margin != 0 || l.Kind != 2 || l.Model != "a.am1" || l.Anim != "default" {
		t.Errorf("level 1: %+v", l)
	}
	if l := p.Levels[1]; l.Margin != 700 || l.Kind != 0 || l.Anim != "crack" {
		t.Errorf("level 2: %+v", l)
	}
}

// TestParseObjectProtoShipped pins the level blocks of the shipped .pro files
// i31 1.2 cites.
func TestParseObjectProtoShipped(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	ot, err := LoadObjectTypes(fsys)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		path, file string
		hp         int
		levels     []ObjectLevel
	}{
		{`Object\Models_Items\Buildings\Door\`, "WoodGate", 1500, []ObjectLevel{{0, 2, "wood_door.am1", "default"}}},
		{`Object\Models_Unique\Scenario4\abtower\`, "abtower_ext", 1000, []ObjectLevel{{0, 1, "abtower_ext.SMO", ""}}},
		{`Object\Models_Items\Buildings\Houses\`, "house01", 10, []ObjectLevel{{-1, 1, "exp_burninghouse01.SMO", ""}, {0, 1, "house01.smo", ""}}},
		{`Object\Models_Items\Accessories\keg\`, "exp_keg", 0, []ObjectLevel{{0, 0, "", "break"}}},
		{`Object\Models_Items\Accessories\CylinderBoxDestructable\`, "Cylinder", 0, []ObjectLevel{{0, 0, "", "break"}}},
		{`Object\Models_Items\Vegetation\Trees\HighPolyTrees\`, "TreeTrunk01", 10, []ObjectLevel{{-1, 0, "", "f_broken"}}},
	} {
		ty, ok := ot.Lookup(c.path, c.file)
		if !ok {
			t.Errorf("%s: not found", c.file)
			continue
		}
		p := ty.Proto
		if p.HP != c.hp || len(p.Levels) != len(c.levels) {
			t.Errorf("%s: hp %d levels %+v", c.file, p.HP, p.Levels)
			continue
		}
		for i, l := range c.levels {
			if p.Levels[i] != l {
				t.Errorf("%s level %d: %+v, want %+v", c.file, i+1, p.Levels[i], l)
			}
		}
	}
	if ty, ok := ot.Lookup(`Object\Models_Items\Buildings\Door\`, "WoodGate"); ok {
		if p := ty.Proto; p.StructionType != "WoodDoor" || p.Sound3 != "BREAKDOOR" || len(p.Emitters) != 4 || p.Emitters[3].Name != "hitdoor" || p.Emitters[3].X != 60 {
			t.Errorf("WoodGate extras: %+v", p)
		}
	}
}
