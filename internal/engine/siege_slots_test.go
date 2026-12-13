package engine

import (
	"encoding/binary"
	"math"
	"testing"

	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/resources"
)

// TestHasSlot follows 0x656BB0: -1 for a gone engine, 0 without +0x38C, 1
// when every slot of the kind is crewed, 0 (and the slot cleared) when an
// occupant crews another engine or its record is gone, and 1 for a kind
// that matches no slot.
func TestHasSlot(t *testing.T) {
	cb, eng, crew, er := crewFixture(t, "CANNON", "M", "F", "F")
	rt := &aiRuntime{ps: cb.ps, cb: cb}
	if got := rt.HasSlot(eng.rec, "M"); got != 0 {
		t.Fatalf("no +0x38C: %d, want 0", got)
	}
	binary.LittleEndian.PutUint16(er.Raw[unitOffAttCan:], 1)
	if rt.HasSlot(eng.rec, "M") != 1 || rt.HasSlot(eng.rec, "F") != 1 || rt.HasSlot(eng.rec, "X") != 1 {
		t.Fatal("fully crewed engine must give 1")
	}
	// The second operator crews another engine: cleared, 0; the pusher test
	// is unaffected.
	r2, _ := cb.ps.mp.ents.Units.Get(int32(crew[2].rec))
	wrI32(r2.Raw[:], unitOffAttEngine, 999)
	if got := rt.HasSlot(eng.rec, "F"); got != 0 {
		t.Fatalf("foreign occupant: %d, want 0", got)
	}
	arr := cb.ps.mp.script.Side().Attach[eng.rec]
	if arr.Occ[2] != 0 || arr.Res[2] != 0 {
		t.Fatal("stale slot not cleared")
	}
	if rt.HasSlot(eng.rec, "F") != 0 || rt.HasSlot(eng.rec, "M") != 1 {
		t.Fatal("empty F slot must give 0, M stays 1")
	}
	// The pusher's record goes: cleared, 0.
	cb.ps.mp.ents.Units.Delete(int32(crew[0].rec))
	if rt.HasSlot(eng.rec, "M") != 0 || arr.Occ[0] != 0 {
		t.Fatal("gone occupant must clear the slot and give 0")
	}
	if rt.HasSlot(9999, "M") != -1 {
		t.Fatal("gone engine must give -1")
	}
}

// TestItemSize is short(item type +0x24): the structure's .pro Width.
func TestItemSize(t *testing.T) {
	set := structure.NewSet()
	p := structure.NewProto(resources.ObjectType{ID: 5}, structure.ClassGate)
	p.Width = 640
	set.Add(structure.New(3, p, [3]float32{}, float32(math.Pi), 0))
	rt := &aiRuntime{cb: &combatSim{structs: set}}
	if got := rt.ItemSize(3); got != 640 {
		t.Fatalf("ItemSize %d, want 640", got)
	}
	if rt.ItemSize(4) != 0 {
		t.Fatal("unknown item must give 0")
	}
}
