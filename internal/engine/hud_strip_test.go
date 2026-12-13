package engine

import (
	"encoding/binary"
	"testing"

	"joanofarc/internal/entities"
	"joanofarc/internal/resources"
)

func stripUnit(typeID, nation int, hp int32, tier uint32) entities.Unit {
	u := entities.Unit{NationID: int16(nation), HP: hp}
	binary.LittleEndian.PutUint16(u.Raw[entities.UnitOffType:], uint16(typeID))
	binary.LittleEndian.PutUint32(u.Raw[entities.UnitOffTier:], tier)
	return u
}

// The strip list 0x6FF950 is rebuilt each call (stateless, so frame length
// does not matter): dead heroes, other nations, low tier and a set +0x30 are
// excluded, the lowest recno wins per type, the order is the type table's, and
// the portrait follows the armour code [C i66 Q1].
func TestHeroStripRebuilt(t *testing.T) {
	mk := func(code, cf string) entities.UnitType {
		return entities.UnitType{Code: code, Def: resources.UnitDef{Code: code, Raw: map[string]string{"cfilename": cf, "earmorcode": "JOAN_ARMOR_LV1"}}}
	}
	l, j, s := mk("LAHIRE", "LAHIRE"), mk("JOAN_OF_ARC", "JOAN"), mk("SOLDIER", "SOLDIER")
	l.ID, j.ID, s.ID = 1, 2, 3
	types := &entities.UnitTypeTable{Types: []entities.UnitType{l, j, s}}
	ents := entities.NewWorldEntities()
	lah := ents.Units.Add(stripUnit(1, 1, 50, 4))
	joan := ents.Units.Add(stripUnit(2, 1, 80, 4))
	ents.Units.Add(stripUnit(2, 1, 80, 4)) // second Joan: the higher recno loses
	ents.Units.Add(stripUnit(3, 1, 80, 4)) // not in the table
	ents.Units.Add(stripUnit(1, 2, 50, 4)) // other nation
	armour := func(rec int32, t entities.UnitType) string {
		if rec == lah {
			return "LAHIRE_ARMOR_LV2"
		}
		return t.Def.Raw["earmorcode"]
	}
	got := heroStrip(ents, types, joan, armour)
	// Table order: JOAN_OF_ARC before LAHIRE.
	if len(got) != 2 || got[0].Portrait != "JOANC2" || !got[0].Controlled || got[1].Portrait != "LAHIREC2" || got[1].Controlled {
		t.Fatalf("strip %+v", got)
	}
	// A dead hero leaves the list on the next call.
	lu, _ := ents.Units.Get(lah)
	lu.HP = 0
	if got = heroStrip(ents, types, joan, armour); len(got) != 1 || got[0].Portrait != "JOANC2" {
		t.Fatalf("after death %+v", got)
	}
	// An armour change shows at once; no armour code draws no portrait.
	armour = func(int32, entities.UnitType) string { return "JOAN_ARMOR_LV2" }
	if got = heroStrip(ents, types, joan, armour); got[0].Portrait != "JOANC1" {
		t.Fatalf("LV2 %+v", got)
	}
	armour = func(int32, entities.UnitType) string { return "" }
	if got = heroStrip(ents, types, joan, armour); got[0].Portrait != "" || got[0].HP != 80 {
		t.Fatalf("no armour %+v", got)
	}
	// +0x30 set: the first Joan is skipped and the second takes the type.
	ju, _ := ents.Units.Get(joan)
	ju.Raw[unitOffStripGate] = 1
	if got = heroStrip(ents, types, joan, armour); len(got) != 1 || got[0].Controlled {
		t.Fatalf("gate %+v", got)
	}
}

// Share-mode path copy 0x6AC050 [C i66 Q2]: attach at the first segment whose
// line is within 3 units, nodes shifted by the unit's offset, truncation at a
// node the mesh rejects [H approximation of the polygon walk].
func TestCopyGuidePath(t *testing.T) {
	gp := [3]float32{0, 0, 5}
	nodes := [][3]float32{gp, {100, 0, 5}, {100, 100, 7}, {200, 100, 9}}
	u := [3]float32{0, 20, 5} // offset (0, 20): segment 1 line is y = 20, through the unit
	got := copyGuidePath(u, gp, nodes, nil)
	if len(got) != 4 || got[0] != u || got[1] != ([3]float32{100, 20, 5}) || got[3] != ([3]float32{200, 120, 9}) {
		t.Fatalf("copy %v", got)
	}
	// Segment 1 is skipped when the unit is 5 off its line (25 >= 9); the unit
	// is on segment 3's line (y = 100 + 20): attach there.
	if got = copyGuidePath([3]float32{50, 120, 5}, [3]float32{50, 100, 5}, [][3]float32{{0, 0, 5}, {100, 0, 5}, {100, 100, 5}, {200, 100, 5}}, nil); len(got) != 2 {
		t.Fatalf("late attach %v", got)
	}
	// Never within 3 of any line: nothing to copy.
	if got = copyGuidePath([3]float32{70, 5, 5}, [3]float32{20, 0, 5}, [][3]float32{{0, 50, 5}, {0, 150, 5}}, nil); got != nil {
		t.Fatalf("unattached %v", got)
	}
	// A zero-length segment never attaches.
	if got = copyGuidePath(u, gp, [][3]float32{gp, gp}, nil); got != nil {
		t.Fatalf("zero-length %v", got)
	}
	// Truncation at the first rejected node.
	rej := func(x, y, z float32) bool { return x < 150 }
	if got = copyGuidePath(u, gp, nodes, rej); len(got) != 3 {
		t.Fatalf("truncate %v", got)
	}
}
