package engine

import (
	"encoding/binary"
	"fmt"
	"testing"

	"joanofarc/internal/entities"
)

// The label object +0x31D is made by the unit show (0x442820 -> 0x52B970)
// for every unit with +0x102 set and for the main character, so the kill
// interface's citizen loop (0x6DFE10 / 0x6DFF10) and
// set_unit_hide_hit_point_bar_flag (0x652DE0) find it; the bar update
// 0x4FB320 hides the bar only for a class 0 type with the byte +0x52 == 1,
// and the death routines delete the object.
func TestLabelObjectAndCitizenBarLive(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, true)
	runTicks(ps, 2)
	cb, sc := ps.cb, ps.mp.script
	h := sc.unitsHost
	label := func(rec int) uint32 {
		r, ok := ps.mp.ents.Units.Get(int32(rec))
		if !ok {
			t.Fatalf("no record %d", rec)
		}
		return binary.LittleEndian.Uint32(r.Raw[unitOffLabel:])
	}
	citizen, soldier := 0, 0
	for _, rec := range cb.order {
		u := cb.units[rec]
		if u == nil || !u.hero && u.act == nil {
			continue
		}
		if label(rec) == 0 {
			t.Fatalf("unit %d has no label object after its show", rec)
		}
		if u.hero || !cb.alive(u) {
			continue
		}
		r := cb.record(u)
		if h.UnitTypeInfo(rdI16(r.Raw[:], entities.UnitOffType)).Class == 0 {
			citizen = rec
		} else {
			soldier = rec
		}
	}
	if soldier == 0 {
		t.Fatal("mission 1 has no soldier")
	}
	if citizen == 0 {
		// No class 0 unit placed: the type word of a second soldier's record
		// is pointed at a class 0 type.
		for id := 1; id < len(h.typeInfo) && citizen == 0; id++ {
			if h.typeInfo[id].Class == 0 {
				for _, rec := range cb.order {
					if u := cb.units[rec]; u != nil && !u.hero && u.act != nil && rec != soldier && cb.alive(u) {
						binary.LittleEndian.PutUint16(cb.record(u).Raw[entities.UnitOffType:], uint16(id))
						citizen = rec
						break
					}
				}
			}
		}
	}
	if citizen == 0 {
		t.Fatal("no class 0 unit type")
	}
	hidden := func(rec int) bool { return cb.citizenBarHidden(cb.units[rec]) }
	if hidden(citizen) || hidden(soldier) {
		t.Fatal("a fresh label hides the bar")
	}
	// The kill interface close sets the byte of every citizen; the bar draw
	// reads it for class 0 only.
	liveVM(t, sc, `{ INT r r = FUNC("start_kill_interface", 0) r = FUNC("end_kill_interface") }`)
	if !hidden(citizen) || hidden(soldier) {
		t.Fatalf("after end_kill_interface: citizen hidden %v, soldier hidden %v", hidden(citizen), hidden(soldier))
	}
	// Counter types 0, 1 and 4 clear it on open (0x6DFE10).
	liveVM(t, sc, `{ INT r r = FUNC("start_kill_interface", 1) }`)
	if hidden(citizen) {
		t.Fatal("start_kill_interface(1) left the citizen bar hidden")
	}
	// 0x652DE0 writes the byte of any unit with a label; only class 0 reads it.
	vm := liveVM(t, sc, fmt.Sprintf(`{ INT a INT b a = FUNC("set_unit_hide_hit_point_bar_flag", %d, 1) b = FUNC("set_unit_hide_hit_point_bar_flag", %d, 1) }`, citizen, soldier))
	if vmInt(t, vm, "a") != 1 || vmInt(t, vm, "b") != 1 || !hidden(citizen) || hidden(soldier) {
		t.Fatalf("set_unit_hide_hit_point_bar_flag: %d %d, hidden %v %v", vmInt(t, vm, "a"), vmInt(t, vm, "b"), hidden(citizen), hidden(soldier))
	}
	// set_unit_dead deletes the object (0x656410); the built-in then refuses.
	if !cb.setUnitDead(citizen) || label(citizen) != 0 || hidden(citizen) {
		t.Fatal("set_unit_dead kept the label object")
	}
	vm = liveVM(t, sc, fmt.Sprintf(`{ INT a a = FUNC("set_unit_hide_hit_point_bar_flag", %d, 1) }`, citizen))
	if vmInt(t, vm, "a") != 0 {
		t.Fatal("the flag was set on a unit without a label object")
	}
	runTicks(ps, 2)
	if label(citizen) != 0 {
		t.Fatal("the label object came back after the death")
	}
}
