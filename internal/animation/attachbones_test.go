package animation

import "testing"

func TestAttachBoneTable(t *testing.T) {
	if AttachBoneID("Bip01 R Hand") != 2 || AttachBoneID("bip01 l hand") != 3 || AttachBoneID("bip01 head") != 1 || AttachBoneID("Bip01 Pelvis") != 4 {
		t.Fatal("humanoid ids")
	}
	if AttachBoneID("Cannon") != 5 || AttachBoneID("box07") != 6 || AttachBoneID("Box05") != 9 || AttachBoneID("box04") != 0 {
		t.Fatal("siege ids")
	}
	if n, ok := AttachBoneNameByID(10); !ok || n != "box07" {
		t.Fatal("id 10")
	}
	if _, ok := AttachBoneNameByID(0); ok {
		t.Fatal("id 0")
	}
}
