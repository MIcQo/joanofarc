package engine

import (
	"testing"

	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
)

func bareUnitsHost(t *testing.T) *unitsHost {
	t.Helper()
	h := &unitsHost{ents: entities.NewWorldEntities(), utypes: entities.BuildUnitTypeTable(nil, nil)}
	h.seedNations()
	return h
}

func addTestUnit(h *unitsHost, nation int16, x, y float32, hp int32) int {
	rec := h.ents.Units.Add(entities.Unit{NationID: nation, X: x, Y: y, HP: hp, BaseMaxHP: 100})
	u, _ := h.ents.Units.Get(rec)
	u.Recno = int16(rec)
	u.SyncToRaw()
	return int(rec)
}

// specialKind follows the 0x525080 enum (h3 section 1, i24 6).
func TestSpecialKindEnum(t *testing.T) {
	want := map[string]int{"NORMAL": 0, "HORSE": 2, "ELEPHANT": 3, "CANNON": 4, "FAUCONNEAU": 5, "CROSSBOW": 6,
		"ANIMAL": 7, "SEIGE_TOWER": 8, "BOMBARD": 9, "TREBUCHET": 10, "BATTERING_RAM": 11, "AUTOBOW": 12, "CART": 13}
	for k, v := range want {
		if got := specialKind(k); got != v {
			t.Errorf("%s = %d, want %d", k, got, v)
		}
	}
}

func TestUnitsHostWorldInfoAndSearch(t *testing.T) {
	h := bareUnitsHost(t)
	a := addTestUnit(h, 1, 0, 0, 100)
	c := addTestUnit(h, 1, 50, 0, 100)
	b := addTestUnit(h, 2, 100, 0, 100)
	d := addTestUnit(h, 2, 20, 0, 0) // dead
	var _ gscript.WorldUnitInfo = h
	if x, y, _, ok := h.WorldUnitPos(b); !ok || x != 100 || y != 0 {
		t.Fatalf("pos %v %v %v", x, y, ok)
	}
	if !h.WorldUnitDead(d) || h.WorldUnitDead(a) {
		t.Fatal("dead flag")
	}
	if got := h.SearchForUnitEx(a, "E", 1000, 0, 0, 0, 0); got != b {
		t.Fatalf("enemy search = %d, want %d", got, b)
	}
	if got := h.SearchForUnitEx(a, "F", 1000, 0, 0, 0, 0); got != c {
		t.Fatalf("friend search = %d, want %d", got, c)
	}
	up, _ := h.ents.Units.Get(int32(c))
	up.HP = 10
	if !h.WorldUnitDanger(c) || h.WorldUnitDanger(a) {
		t.Fatal("danger = hp/baseMaxHP < INDANGER")
	}
}

// set_unit_dir writes the radians to +0x1A and the degrees to +0x1E.
func TestSetUnitDirWritesBothFields(t *testing.T) {
	h := bareUnitsHost(t)
	u := addTestUnit(h, 1, 0, 0, 100)
	h.SetUnitDir(u, 90)
	up, _ := h.ents.Units.Get(int32(u))
	if r := rdF32(up.Raw[:], entities.UnitOffAnimPhase); r < 1.5707 || r > 1.5709 {
		t.Fatalf("+0x1A = %v", r)
	}
	if d := rdF32(up.Raw[:], entities.UnitOffHeading); d != 90 {
		t.Fatalf("+0x1E = %v", d)
	}
	if got := h.UnitDir(u); got < 1.5707 || got > 1.5709 {
		t.Fatalf("UnitDir = %v", got)
	}
}

// add_unit with an unknown code makes no unit.
func TestAddUnitUnknownCodeReturnsZero(t *testing.T) {
	h := bareUnitsHost(t)
	if got := h.AddUnit("NO_SUCH_TYPE", "english"); got != 0 || h.ents.Units.Slots() != 0 {
		t.Fatalf("AddUnit = %d slots %d", got, h.ents.Units.Slots())
	}
}
