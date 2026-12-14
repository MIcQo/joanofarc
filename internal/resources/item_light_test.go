package resources

import (
	"os"
	"sort"
	"testing"

	"joanofarc/internal/format/text"
	"joanofarc/internal/resources/vfs"
)

const torchLight = "HasLight\t\t: 1\r\nlight_type:3;\r\nRed:255;\r\nGreen:0;\r\nBlue:0;\r\nAlpha:0;\r\nHD:0.000000;\r\nV:0.000000;\r\n" +
	"X:0.0;\r\nY:0.0;\r\nZ:0.0;\r\nATT0:0.000000;\r\nATT1:0.003000;\r\nATT2:0.000005;\r\nRadius:500.000000;\r\nModifyEffect:RANDOM_ATTENUATION;\r\nEND"

var torchWant = ItemLight{Has: true, Type: 3, Colour: [4]uint8{255, 0, 0, 0},
	Att: [3]float32{0, 0.003, 0.000005}, Radius: 500, Mode: 1}

// 0x4A0160 HasLight branch: values by position after HasLight, the
// ModifyEffect line minus its last character, HD / VD labels in degrees.
func TestParseItemLight(t *testing.T) {
	doc, err := text.ParseKeyValue([]byte(torchLight))
	if err != nil {
		t.Fatal(err)
	}
	if got := parseItemLight(doc); got != torchWant {
		t.Fatalf("%+v", got)
	}
	doc, _ = text.ParseKeyValue([]byte("HasLight : 1\r\nT : 2;\r\nR : 1\r\nG : 2\r\nB : 3\r\nA : 4\r\nHD : 90\r\nVD : 180\r\n" +
		"X : 1\r\nY : 2\r\nZ : 3\r\nA0 : 1\r\nA1 : 0\r\nA2 : 0\r\nR : 50\r\nM : none;\r\n"))
	got := parseItemLight(doc)
	if got.Type != 2 || got.Colour != [4]uint8{1, 2, 3, 4} || got.X != 1 || got.Z != 3 || got.Radius != 50 || got.Mode != 0 ||
		got.H != float32(90*float64(float32(0.017453292))) || got.V != float32(180*float64(float32(0.017453292))) {
		t.Fatalf("%+v", got)
	}
	doc, _ = text.ParseKeyValue([]byte("HD : 90\r\n"))
	if got := parseItemLight(doc); got.Has {
		t.Fatal("no HasLight key")
	}
	if cAtofPrefix("0.003000;") != 0.003 || cAtofPrefix("-1e2x") != -100 || cAtofPrefix(";") != 0 {
		t.Fatal("cAtofPrefix")
	}
}

// Shipped data: torch01 and footstep carry the same HasLight block.
func TestShippedItemLights(t *testing.T) {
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
	var with []string
	for _, ty := range ot.Types {
		if ty.Light.Has {
			with = append(with, ty.Code)
			if ty.Light != torchWant {
				t.Errorf("%s: %+v", ty.Code, ty.Light)
			}
		}
	}
	sort.Strings(with)
	if len(with) != 2 || with[0] != `object\models_items\accessories\footstep\footstep` || with[1] != `object\models_items\accessories\torch\torch01` {
		t.Fatalf("HasLight types %v", with)
	}
}
