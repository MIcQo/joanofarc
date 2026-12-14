package engine

import (
	"encoding/binary"
	"testing"

	"joanofarc/internal/entities"
	"joanofarc/internal/resources"
)

// A booted mission 1 seeds the hero's +0x15F from the type's EArmorCode
// (0x4F8550, i67 Q2): Joan starts in JOAN_ARMOR_LV1 [C i66 Q1].
func TestSpawnSeedsArmourID(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, true)
	ents, items := ps.mp.ents, ps.mp.script
	if items == nil || ents == nil {
		t.Skip("no script host")
	}
	u, ok := ents.Units.Get(ps.recno)
	if !ok {
		t.Fatal("no hero unit")
	}
	got := armourCode(ents, items.items)(ps.recno, entities.UnitType{})
	if got != "JOAN_ARMOR_LV1" {
		t.Fatalf("hero armour %q (+0x15F = %d)", got, binary.LittleEndian.Uint16(u.Raw[entities.UnitOffArmorID:]))
	}
	// +0x15D = type +0x16D = EArmorId (Joan: 1) [C i68 Q6].
	if lv := int16(binary.LittleEndian.Uint16(u.Raw[entities.UnitOffArmorLevel:])); lv != 1 || u.ArmorLevel != 1 {
		t.Fatalf("hero armour level raw %d field %d, want 1", lv, u.ArmorLevel)
	}
}

// The strip portrait reads the armour item id +0x15F (1-based, 0 none) through
// the item table [C i67 Q2].
func TestArmourCodeReadsItemID(t *testing.T) {
	items := &resources.ItemCatalogue{Items: []resources.ItemDef{{Code: "A_ONE"}, {Code: "B_TWO"}}}
	ents := entities.NewWorldEntities()
	rec := ents.Units.Add(stripUnit(1, 1, 50, 4))
	u, _ := ents.Units.Get(rec)
	f := armourCode(ents, items)
	if f(rec, entities.UnitType{}) != "" {
		t.Fatal("id 0 must give no armour")
	}
	binary.LittleEndian.PutUint16(u.Raw[entities.UnitOffArmorID:], 2)
	if got := f(rec, entities.UnitType{}); got != "B_TWO" {
		t.Fatalf("got %q", got)
	}
	binary.LittleEndian.PutUint16(u.Raw[entities.UnitOffArmorID:], 9)
	if f(rec, entities.UnitType{}) != "" {
		t.Fatal("unknown id must give no armour")
	}
}
