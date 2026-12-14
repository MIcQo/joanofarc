package engine

import (
	"math"
	"testing"

	"joanofarc/internal/entities"
)

// TestLevelUpQuietOnlyForSetLevel: 0x523190 pushes the quiet byte 1 into
// 0x5229A0 -> 0x522C40(param_1), every other award pushes 0; the quiet byte
// only gates the flash.txt emitter.
func TestLevelUpQuietOnlyForSetLevel(t *testing.T) {
	h := newTestUnitsHost(t)
	j := h.AddUnit("JOAN_OF_ARC", "FRENCH")
	var quiet []bool
	h.OnLevelUp = func(u, g int) { quiet = append(quiet, h.LevelUpQuiet) }
	if !h.SetLevel(j, 3) {
		t.Fatal("SetLevel refused")
	}
	if len(quiet) != 1 || !quiet[0] || h.LevelUpQuiet {
		t.Fatalf("SetLevel level-up quiet %v, after %v", quiet, h.LevelUpQuiet)
	}
	r, _ := h.levelTable().Rec(4)
	u, _ := h.ents.Units.Get(int32(j))
	h.AddExperience(j, r.Experience-int(u.XP))
	if len(quiet) != 2 || quiet[1] {
		t.Fatalf("an XP award must not be quiet: %v", quiet)
	}
}

// TestPlaceUniqueDrop: 0x50AFE0 puts the item at the unit position, z =
// body floor + 0.2 (double 0x9CF9F0) when the body has a polygon, heading
// +0x62 = unit heading in radians, and hides the model for +0x114 1 / -2.
func TestPlaceUniqueDrop(t *testing.T) {
	h := uniqueHost()
	m := &missionScript{unitsHost: h}
	rec := h.ents.Units.Add(entities.Unit{NationID: 2})
	floorOK := false
	m.bodyFloor = func(r int32) (float32, bool) { return 40, floorOK && r == rec }

	it := m.placeUniqueDrop(int(rec), 1, 2, [3]float32{10, 20, 55}, 90, 2, 0, 0)
	ir, ok := h.ents.Items.Get(int32(it))
	if !ok {
		t.Fatal("no item")
	}
	if p := itemPos(ir); p != [3]float32{10, 20, 55} {
		t.Fatalf("no polygon: pos %v, want the unit position", p)
	}
	if y := rdF32(ir.Raw[:], itemOffYaw); math.Abs(float64(y)-math.Pi/2) > 1e-6 {
		t.Fatalf("heading %v, want pi/2", y)
	}
	if m.floor[int32(it)].hidden {
		t.Fatal("+0x114 == 0 must not hide the model")
	}
	if a := m.floorPose(int32(it), itemPos(ir)).angles; a[0] != rdF32(ir.Raw[:], itemOffYaw) {
		t.Fatalf("floor pose yaw %v", a)
	}

	floorOK = true
	for _, u114 := range []int32{1, -2, -1} {
		it = m.placeUniqueDrop(int(rec), 1, 2, [3]float32{10, 20, 55}, 0, 2, 0, u114)
		ir, _ = h.ents.Items.Get(int32(it))
		if z := itemPos(ir)[2]; z != float32(40.0+0.2) {
			t.Fatalf("z %v, want floor + 0.2", z)
		}
		if got, want := m.floor[int32(it)].hidden, u114 != -1; got != want {
			t.Fatalf("+0x114 %d hidden %v", u114, got)
		}
	}

	// A load rebuilds the item models visible (0x481ED0 zeroes +0x86, actor
	// ctor 0x5AAB20 sets +0x10A = 1): no floor record stays hidden, and a
	// record whose item the load did not bring back is dropped.
	m.floor[9999] = floorItem{hidden: true}
	m.floorAfterLoad()
	if _, ok := m.floor[9999]; ok {
		t.Fatal("record of a missing item kept")
	}
	if fl, ok := m.floor[int32(it)]; !ok || fl.hidden || fl.level != 2 {
		t.Fatalf("after load %+v %v", fl, ok)
	}
}
