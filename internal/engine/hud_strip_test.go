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
	got := heroStrip(ents, types, joan, armour, nil)
	// Table order: JOAN_OF_ARC before LAHIRE.
	if len(got) != 2 || got[0].Portrait != "JOANC2" || !got[0].Controlled || got[1].Portrait != "LAHIREC2" || got[1].Controlled {
		t.Fatalf("strip %+v", got)
	}
	// A dead hero leaves the list on the next call.
	lu, _ := ents.Units.Get(lah)
	lu.HP = 0
	if got = heroStrip(ents, types, joan, armour, nil); len(got) != 1 || got[0].Portrait != "JOANC2" {
		t.Fatalf("after death %+v", got)
	}
	// An armour change shows at once; no armour code draws no portrait.
	armour = func(int32, entities.UnitType) string { return "JOAN_ARMOR_LV2" }
	if got = heroStrip(ents, types, joan, armour, nil); got[0].Portrait != "JOANC1" {
		t.Fatalf("LV2 %+v", got)
	}
	armour = func(int32, entities.UnitType) string { return "" }
	if got = heroStrip(ents, types, joan, armour, nil); got[0].Portrait != "" || got[0].HP != 80 {
		t.Fatalf("no armour %+v", got)
	}
	// A unit outside the minimap window (0x717A90) is tinted inactive.
	if got = heroStrip(ents, types, joan, armour, func(int32) bool { return false }); got[0].Active {
		t.Fatalf("off-map unit active %+v", got)
	}
	// +0x30 set: the first Joan is skipped and the second takes the type.
	ju, _ := ents.Units.Get(joan)
	ju.Raw[unitOffStripGate] = 1
	if got = heroStrip(ents, types, joan, armour, nil); len(got) != 1 || got[0].Controlled {
		t.Fatalf("gate %+v", got)
	}
}

// Share-mode path copy 0x6AC050 [C i66 Q2]: attach at the first segment whose
// line is within 3 units, nodes shifted by the unit's offset, the polygon walk (see TestCopyGuidePathWalk), here without a mesh.
func TestCopyGuidePath(t *testing.T) {
	gp := [3]float32{0, 0, 5}
	nodes := [][3]float32{gp, {100, 0, 5}, {100, 100, 7}, {200, 100, 9}}
	u := [3]float32{0, 20, 5} // offset (0, 20): segment 1 line is y = 20, through the unit
	got := copyGuidePath(nil, nil, u, gp, nodes)
	if len(got) != 4 || got[0] != u || got[1] != ([3]float32{100, 20, 5}) || got[3] != ([3]float32{200, 120, 9}) {
		t.Fatalf("copy %v", got)
	}
	// Segment 1 is skipped when the unit is 5 off its line (25 >= 9); the unit
	// is on segment 3's line (y = 100 + 20): attach there.
	if got = copyGuidePath(nil, nil, [3]float32{50, 120, 5}, [3]float32{50, 100, 5}, [][3]float32{{0, 0, 5}, {100, 0, 5}, {100, 100, 5}, {200, 100, 5}}); len(got) != 2 {
		t.Fatalf("late attach %v", got)
	}
	// Never within 3 of any line: nothing to copy.
	if got = copyGuidePath(nil, nil, [3]float32{70, 5, 5}, [3]float32{20, 0, 5}, [][3]float32{{0, 50, 5}, {0, 150, 5}}); got != nil {
		t.Fatalf("unattached %v", got)
	}
	// A zero-length segment never attaches.
	if got = copyGuidePath(nil, nil, u, gp, [][3]float32{gp, gp}); got != nil {
		t.Fatalf("zero-length %v", got)
	}
}

// Majority class 0x6FFC40: member type class buckets, best moved only on a
// strict increase right after each increment (a tie stays with the class that
// reached the count first), invalid members skipped, the leader not counted,
// 0 for no team, an empty team or a negative count. heroStrip carries it on
// HeroSlot.SquadClass.
func TestSquadMajorityClass(t *testing.T) {
	mk := func(id int, code, class string) entities.UnitType {
		ut := entities.UnitType{Code: code, Def: resources.UnitDef{Code: code, Raw: map[string]string{"unitclass": class, "cfilename": code}}}
		ut.ID = id
		return ut
	}
	types := &entities.UnitTypeTable{Types: []entities.UnitType{
		mk(1, "JOAN_OF_ARC", "CAVALRY"), mk(2, "ARCHERS", "ARCHER"), mk(3, "XBOW", "CROSSBOW_MAN"), mk(4, "PIKE", "POLEMAN"),
	}}
	ents := entities.NewWorldEntities()
	joan := ents.Units.Add(stripUnit(1, 1, 80, 4))
	add := func(typeID int) int32 { return ents.Units.Add(stripUnit(typeID, 1, 10, 0)) }
	ju, _ := ents.Units.Get(joan)
	setTeam := func(count int8, recs ...int32) {
		ju.Sub33 = &[0x58]byte{}
		ju.Sub33[teamOffCount] = byte(count)
		for i, r := range recs {
			binary.LittleEndian.PutUint16(ju.Sub33[3+2*i:], uint16(r))
		}
	}
	none := func(int32, entities.UnitType) string { return "" }
	if got := squadMajorityClass(ents, types, ju); got != 0 {
		t.Fatalf("no team: %d", got)
	}
	setTeam(0)
	if got := squadMajorityClass(ents, types, ju); got != 0 {
		t.Fatalf("empty team: %d", got)
	}
	a1, a2, x1, x2, p1 := add(2), add(2), add(3), add(3), add(4)
	setTeam(-1, a1)
	if got := squadMajorityClass(ents, types, ju); got != 0 {
		t.Fatalf("negative count: %d", got)
	}
	// [archer, crossbow]: 1-1 tie, archer reached 1 first.
	setTeam(2, a1, x1)
	if got := squadMajorityClass(ents, types, ju); got != 5 {
		t.Fatalf("tie [5,6]: %d", got)
	}
	// [archer, crossbow, crossbow, archer]: crossbow reached 2 first.
	setTeam(4, a1, x1, x2, a2)
	if got := squadMajorityClass(ents, types, ju); got != 6 {
		t.Fatalf("tie [5,6,6,5]: %d", got)
	}
	// Invalid recnos (0, no record) are skipped; the cavalry leader is not a member.
	setTeam(4, 0, 999, p1, a1)
	if got := squadMajorityClass(ents, types, ju); got != 3 {
		t.Fatalf("invalid members: %d", got)
	}
	setTeam(3, a1, a2, x1)
	if got := heroStrip(ents, types, joan, none, nil); got[0].SquadClass != 5 || got[0].Squad != 3 {
		t.Fatalf("strip slot %+v", got[0])
	}
}
