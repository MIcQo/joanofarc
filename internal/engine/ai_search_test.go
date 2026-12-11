package engine

import (
	"encoding/binary"
	"testing"

	"joanofarc/internal/entities"
	"joanofarc/internal/rules"
)

// SearchEx angle windows: ang1 rejects |trunc(heading - bearing)| > ang1,
// ang2 rejects |trunc(pitch)| > ang2; 0 disables (0x54B480, i30e #45).
func TestSearchExAngles(t *testing.T) {
	w, me := newPolicyWorld(t, []int{50, 50}, []float32{300, 100})
	rt := w.rt
	me.act.heading = 0 // facing +x
	// 101 straight ahead at 100; 100 behind at (-300, 0).
	rt.ents[100].act.pos = [3]float32{-300, 0, 0}
	if got := rt.SearchEx(me.rec, "E", 1000, 0, 0, 90, 0); got != 101 {
		t.Fatalf("ahead within 90: %d", got)
	}
	rt.ents[101].act.pos = [3]float32{0, 100, 0} // 90 degrees to the side
	if got := rt.SearchEx(me.rec, "E", 1000, 0, 0, 90, 0); got != 101 {
		t.Fatalf("exactly 90 passes: %d", got)
	}
	if got := rt.SearchEx(me.rec, "E", 1000, 0, 0, 89, 0); got != 0 {
		t.Fatalf("outside 89: %d", got)
	}
	// Elevation: 101 at (100, 0, 300) is ~71.6 degrees up.
	rt.ents[101].act.pos = [3]float32{100, 0, 300}
	if got := rt.SearchEx(me.rec, "E", 1000, 0, 0, 0, 65); got != 0 && got != 100 {
		t.Fatalf("pitch 71 rejected by 65: %d", got)
	}
	rt.ents[100].act.pos = [3]float32{5000, 0, 0}
	if got := rt.SearchEx(me.rec, "E", 1000, 0, 0, 0, 65); got != 0 {
		t.Fatalf("pitch 71 rejected by 65: %d", got)
	}
	if got := rt.SearchEx(me.rec, "E", 1000, 0, 0, 0, 72); got != 101 {
		t.Fatalf("pitch 71 within 72: %d", got)
	}
	if got := rt.SearchEx(me.rec, "E", 1000, 0, 0, 0, 0); got != 101 {
		t.Fatalf("0 disables: %d", got)
	}
}

// SearchEx place letter: "EP" finds only units inside the place; without
// places (PlaceReached false) nothing and no RNG draw.
func TestSearchExPlaceNoDraw(t *testing.T) {
	w, me := newPolicyWorld(t, []int{50, 50}, []float32{300, 100})
	me.target = 101
	before := *w.rt.rng
	if got := w.rt.SearchEx(me.rec, "EP", 1000, 0, 7, 0, 0x41); got != 0 {
		t.Fatalf("EP without places: %d", got)
	}
	if *w.rt.rng != before {
		t.Fatal("EP with no candidate drew from the sim RNG")
	}
}

// SearchEx fromLeader: the range is measured from the leader.
func TestSearchExFromLeader(t *testing.T) {
	w, me := newPolicyWorld(t, []int{50}, []float32{900})
	rt := w.rt
	ents := rt.ps.mp.ents
	lead := ents.Units.Add(entities.Unit{NationID: 1})
	r, ok := ents.Units.Get(int32(me.rec))
	if !ok {
		t.Skip("synthetic unit has no record")
	}
	binary.LittleEndian.PutUint16(r.Raw[entities.UnitOffLeader:], uint16(lead))
	rt.ents[int(lead)] = &aiEnt{rec: int(lead), act: &missionActor{recno: lead, pos: [3]float32{800, 0, 0}}, nation: 1}
	if rt.Leader(me.rec) != int(lead) {
		t.Skip("leader link not readable in the synthetic world")
	}
	if got := rt.SearchEx(me.rec, "E", 200, 0, 0, 0, 0); got != 0 {
		t.Fatalf("own centre: 900 away is outside 200: %d", got)
	}
	if got := rt.SearchEx(me.rec, "E", 200, 1, 0, 0, 0); got != 100 {
		t.Fatalf("leader centre: 100 away is inside 200: %d", got)
	}
}

// "S" finds hostile siege units only; "E" never does.
func TestSearchSiegeLetter(t *testing.T) {
	w, me := newPolicyWorld(t, []int{50, 50}, []float32{300, 100})
	rt := w.rt
	if got := rt.Search(me.rec, "S", 1000); got != 0 {
		t.Fatalf("no siege units: %d", got)
	}
	rt.ents[100].class = rules.ClassSiege
	w.cb.units[100].class = rules.ClassSiege
	if got := rt.Search(me.rec, "S", 1000); got != 100 {
		t.Fatalf("siege unit: %d", got)
	}
	if got := rt.Search(me.rec, "E", 1000); got != 101 {
		t.Fatalf("E skips siege: %d", got)
	}
}

// Item searches (0x6519D0) find nothing in the AI runtime [H].
func TestSearchItemEmpty(t *testing.T) {
	w, me := newPolicyWorld(t, []int{50}, []float32{100})
	for _, f := range []string{"EC", "EGC", "EK"} {
		if got := w.rt.SearchItem(me.rec, f, 3000); got != 0 {
			t.Fatalf("%s: %d", f, got)
		}
	}
}
