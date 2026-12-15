package resources

import (
	"os"
	"testing"

	"joanofarc/internal/resources/vfs"
)

func TestParseStageObjects(t *testing.T) {
	b := []byte("CreateObject\n{\n\tObjectName:Castle Bridge;\n\tObjectFile:Bridge;\n\tPath:Object\\Models_Unique\\Scenario3\\OrleansWalls\\;\n\tX:8449.000000;\n\tY:11889.000000;\n\tZ:5.999996;\n\tHD:179.999985;\n\tKingdom:french;\n\tTreasure:none;\n\tTreasureLevel:-1;\n\tScale:1.00;\n\tInitState:0;\n}\nCreateTrigger\n{\n\tx:1;\n}\n")
	objs, err := ParseStageObjects(b)
	if err != nil || len(objs) != 1 {
		t.Fatalf("%v %d", err, len(objs))
	}
	o := objs[0]
	if o.ObjectName != "Castle Bridge" || o.ObjectFile != "Bridge" || o.HD != 179.999985 || o.Kingdom != "french" || o.TreasureLevel != -1 || o.Treasure != "none" {
		t.Errorf("%+v", o)
	}
}

// TestObjectTypeIDs: the object table numbering reproduces the type ids of the
// retail Mission2-AutoSave (13 of 13).
func TestObjectTypeIDs(t *testing.T) {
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
		path, file, class string
		id                int
	}{
		{`Object\Models_Items\Accessories\CylinderBoxDestructable\`, "Cylinder", "BOX", 261},
		{`Object\Models_Items\Accessories\SquareBox\`, "SQUBOX", "BOX", 283},
		{`Object\Models_Items\Accessories\Treasurebox\`, "goldTreasurebox", "BOX", 289},
		{`Object\Models_Items\Accessories\Treasurebox\`, "Treasurebox", "BOX", 292},
		{`Object\Models_Items\Accessories\Wall\`, "invisible_wall", "OBSTACLE", 295},
		{`Object\Models_Items\Accessories\WoodFence\`, "inv_woodfence01", "PTERRAIN", 300},
		{`Object\Models_Items\Accessories\WoodFence\`, "inv_woodfence02", "PTERRAIN", 301},
		{`Object\Models_Items\Buildings\Houses\`, "house01", "HOUSE", 379},
		{`Object\Models_Items\Buildings\Houses\`, "house05", "HOUSE", 383},
		{`Object\Models_Items\Buildings\Houses\`, "house06", "HOUSE", 384},
		{`Object\Models_Items\Flags\FrenchFlag\`, "french_flag", "MISC", 475},
		{`Object\Models_Unique\Scenario3\OrleansWalls\`, "Bridge", "GATE", 731},
		{`Object\Models_Unique\Scenario3\OrleansWalls\`, "Door", "GATE", 747},
	} {
		ty, ok := ot.Lookup(c.path, c.file)
		if !ok || ty.ID != c.id || ty.ItemClass != c.class {
			t.Errorf("%s%s: %+v ok=%v, want id %d class %s", c.path, c.file, ty, ok, c.id, c.class)
		}
	}
}

// TestStageObjectInitStatePresence: HasInitState / HasScale follow the keys.
func TestStageObjectInitStatePresence(t *testing.T) {
	objs, err := ParseStageObjects([]byte("CreateObject\n{\n\tObjectName:a;\n\tInitState:0;\n\tScale:2.0;\n}\nCreateObject\n{\n\tObjectName:b;\n}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(objs) != 2 || !objs[0].HasInitState || !objs[0].HasScale || objs[1].HasInitState || objs[1].HasScale {
		t.Fatalf("%+v", objs)
	}
}
