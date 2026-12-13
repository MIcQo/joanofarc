package engine

import (
	"testing"

	"joanofarc/internal/resources"
)

// TestItemAttachBoneTable: the live weapon / ammo attach paths resolve
// AttachBoneName through the 10-entry bone table (0x9F7488): a name outside
// it ("box04", NONE) is never attached, and the draw uses the table spelling.
func TestItemAttachBoneTable(t *testing.T) {
	it := resources.ItemDef{AttachBoneName: "Box05", Raw: map[string]string{"model": "x.smo"}}
	if b, m, ok := attachedModel(it); !ok || b != "box05" || m != "x.smo" {
		t.Fatalf("Box05: %q %q %v", b, m, ok)
	}
	it.AttachBoneName = "box04"
	if _, _, ok := attachedModel(it); ok {
		t.Fatal("box04 is not in the table: never attached")
	}
	it.AttachBoneName = "NONE"
	if _, _, ok := shotHandModel(it, false); ok {
		t.Fatal("NONE is not attached")
	}
	it.AttachBoneName = "BIP01 r hand"
	if _, b, ok := shotHandModel(it, false); !ok || b != "bip01 R Hand" {
		t.Fatalf("hand bone %q %v", b, ok)
	}
}
