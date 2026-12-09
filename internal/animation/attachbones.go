package animation

import "strings"

// AttachBone is one entry of the static 10-entry attachment bone table at
// 0x9F7488 (loader 0x5BA570 "Loading bone_name_res"; docs/ghidra/g7-render.md
// Q2.17). item.res AttachBoneName resolves through it; the id is stored in the
// item record.
type AttachBone struct {
	ID   int
	Name string
}

// AttachBoneTable lists ids 1..10. Id 0 means "never attached" (e.g. "box04"
// has no entry).
var AttachBoneTable = [10]AttachBone{
	{1, "bip01 head"},
	{2, "bip01 R Hand"},
	{3, "bip01 L Hand"},
	{4, "bip01 Pelvis"},
	{5, "cannon"},
	{6, "box07"},
	{7, "cylinder01"},
	{8, "box01"},
	{9, "box05"},
	{10, "box07"},
}

// AttachBoneID resolves an AttachBoneName to its table id with a
// case-insensitive match (first entry wins, so "box07" is 6); 0 if absent.
func AttachBoneID(name string) int {
	for _, e := range AttachBoneTable {
		if strings.EqualFold(strings.TrimSpace(name), e.Name) {
			return e.ID
		}
	}
	return 0
}

// AttachBoneNameByID returns the table bone name for ids 1..10.
func AttachBoneNameByID(id int) (string, bool) {
	if id < 1 || id > len(AttachBoneTable) {
		return "", false
	}
	return AttachBoneTable[id-1].Name, true
}
