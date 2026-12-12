package resources

import (
	"os"
	"testing"

	"joanofarc/internal/format/text"
	"joanofarc/internal/resources/vfs"
)

// 0x4A0160: the four values after HasLight2d are read by position.
func TestParseLight2dPositional(t *testing.T) {
	doc, err := text.ParseKeyValue([]byte("HasLight2d : 1\r\nLight2dRange : 300\r\nX : 0\r\nY : -15\r\nZ : 4\r\nHasEmitter : 1\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := parseLight2d(doc); got != (Light2d{Has: true, Range: 300, X: 0, Y: -15, Z: 4}) {
		t.Fatalf("%+v", got)
	}
	doc, _ = text.ParseKeyValue([]byte("HasLight2d : 1\r\nFoo : 120\r\nA : 1.5\r\nB : 2\r\nC : 3\r\n"))
	if got := parseLight2d(doc); got != (Light2d{Has: true, Range: 120, X: 1.5, Y: 2, Z: 3}) {
		t.Fatalf("labels are not compared: %+v", got)
	}
}

// Only lantern01 ships a HasLight2d block (i50 2(b)).
func TestShippedLight2dIsLantern01(t *testing.T) {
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
		if ty.Light2d.Has {
			with = append(with, ty.Code)
			if ty.Light2d != (Light2d{Has: true, Range: 300, X: 0, Y: -15, Z: 4}) {
				t.Errorf("%s: %+v", ty.Code, ty.Light2d)
			}
		}
	}
	if len(with) != 1 || with[0] != `object\models_items\buildings\houses\lantern01` {
		t.Fatalf("HasLight2d types %v", with)
	}
}
