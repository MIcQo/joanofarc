package engine

import (
	"os"
	"path/filepath"
	"sort"
	"testing"

	"joanofarc/internal/entities"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/savecompat"
)

// TestUnitSkillTableCodec: the per-unit skill table (+0x1AA) round-trips
// through the saved SubPtr4 list, and an empty table leaves a unit without a
// list untouched.
func TestUnitSkillTableCodec(t *testing.T) {
	var u entities.Unit
	storeUnitSkills(&u, &entities.SkillTable{})
	if u.SubPtr4 != [4]byte{} || u.SubPtr4Arr != nil {
		t.Fatal("an empty table must not create a list")
	}
	want := []entities.SkillEntry{{Item: 39, Slots: 1, Taken: 1, Learned: 1}, {Item: 63, Slots: 2, Taken: 0, Learned: 3}}
	storeUnitSkills(&u, &entities.SkillTable{Entries: want})
	if u.SubPtr4 == [4]byte{} || len(u.SubPtr4Arr) != 2 || u.SubPtr4Arr[1] != [8]byte{63, 0, 2, 0, 0, 0, 3, 0} {
		t.Fatalf("encoded %v %v", u.SubPtr4, u.SubPtr4Arr)
	}
	got := unitSkills(&u).Entries
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("decoded %+v", got)
	}
}

// TestUnitSkillsPerUnitLive: every unit type with an UPGRADE list fills its
// own table at creation (0x4F8550 -> 0x523240(0) + 0x531520), JOAN's matches
// the creation entries of the retail mission 1 autosave (i46 3), a level-up
// of one unit leaves the others alone, and the table is saved with the unit
// (entity snapshot export/import).
func TestUnitSkillsPerUnitLive(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	h, err := newUnitsHost(fsys, entities.NewWorldEntities())
	if err != nil {
		t.Fatal(err)
	}
	joan := h.AddUnit("JOAN_OF_ARC", "french")
	jean := h.AddUnit("JEAN_DE_METZ", "french")
	js := h.skillsOf(joan)
	if len(js.Entries) == 0 {
		t.Fatal("JOAN has no skill table")
	}
	for _, e := range js.Entries {
		if e.Taken != e.Slots || e.Learned != 1 {
			t.Fatalf("creation entry not taken: %+v", e)
		}
	}
	// Retail M1 autosave: JOAN's entries that are taken are the creation set.
	raw, err := os.ReadFile(filepath.Join(root, "SAVE", "Mission1-AutoSave.SAV"))
	if err != nil {
		t.Skip("no retail mission 1 autosave")
	}
	sf, err := savecompat.ParseSAV(raw, savecompat.ParseOptions{})
	if err != nil || sf.Sections[12].Units == nil {
		t.Skipf("autosave units: %v", err)
	}
	joanType := unitTypeIDByCode(h, "JOAN_OF_ARC")
	var retail []int
	for _, sl := range sf.Sections[12].Units.Slots {
		if !sl.Live || int(int16(uint16(sl.Unit.Raw[entities.UnitOffType])|uint16(sl.Unit.Raw[entities.UnitOffType+1])<<8)) != joanType {
			continue
		}
		u := entities.Unit{SubPtr4: sl.Unit.SubPtr4, SubPtr4Arr: sl.Unit.SubPtr4Arr}
		for _, e := range unitSkills(&u).Entries {
			if e.Taken > 0 {
				retail = append(retail, e.Item)
			}
		}
		break
	}
	if retail == nil {
		t.Skip("no JOAN in the autosave")
	}
	var mine []int
	for _, e := range js.Entries {
		mine = append(mine, e.Item)
	}
	sort.Ints(retail)
	sort.Ints(mine)
	if len(mine) != len(retail) {
		t.Fatalf("JOAN creation skills %v, retail taken %v", mine, retail)
	}
	for i := range mine {
		if mine[i] != retail[i] {
			t.Fatalf("JOAN creation skills %v, retail taken %v", mine, retail)
		}
	}
	// A level-up on JOAN unlocks on JOAN only.
	before := len(h.skillsOf(jean).Entries)
	jt := h.skillsOf(joan)
	jt.Unlock(3, h.upRows("JOAN_OF_ARC"))
	h.putSkills(joan, jt)
	if len(h.skillsOf(jean).Entries) != before {
		t.Fatal("JOAN's unlock reached JEAN")
	}
	// Saved with the unit.
	w := ImportEntitySnapshots(ExportEntitySnapshots(h.ents))
	up, _ := w.Units.Get(int32(joan))
	if got := unitSkills(up).Entries; len(got) != len(jt.Entries) {
		t.Fatalf("saved table %+v, want %+v", got, jt.Entries)
	}
}

func unitTypeIDByCode(h *unitsHost, code string) int {
	ut, ok := h.utypes.ByCode(code)
	if !ok {
		return -1
	}
	return ut.ID
}
