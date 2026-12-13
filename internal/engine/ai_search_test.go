package engine

import (
	"encoding/binary"
	"testing"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/entities"
	"joanofarc/internal/rules"
)

// SearchEx angle windows: ang1 rejects |trunc(heading - bearing)| > ang1,
// ang2 rejects |trunc(pitch)| > ang2; 0 disables (0x54B480, i30e #45).
func TestSearchExAngles(t *testing.T) {
	w, me := newPolicyWorld(t, []int{50, 50}, []float32{300, 100})
	rt := w.rt
	// The search writes and keeps +0x2D7 (i44 Q2); each call starts with no
	// target so only the scan's angle windows are under test.
	search := func(a1, a2 int) int {
		me.target = 0
		return rt.SearchEx(me.rec, "E", 1000, 0, 0, a1, a2)
	}
	me.act.heading = 0 // facing +x
	// 101 straight ahead at 100; 100 behind at (-300, 0).
	rt.ents[100].act.pos = [3]float32{-300, 0, 0}
	if got := search(90, 0); got != 101 {
		t.Fatalf("ahead within 90: %d", got)
	}
	rt.ents[101].act.pos = [3]float32{0, 100, 0} // 90 degrees to the side
	if got := search(90, 0); got != 101 {
		t.Fatalf("exactly 90 passes: %d", got)
	}
	if got := search(89, 0); got != 0 {
		t.Fatalf("outside 89: %d", got)
	}
	// Elevation: 101 at (100, 0, 300) is ~71.6 degrees up.
	rt.ents[101].act.pos = [3]float32{100, 0, 300}
	if got := search(0, 65); got != 0 && got != 100 {
		t.Fatalf("pitch 71 rejected by 65: %d", got)
	}
	rt.ents[100].act.pos = [3]float32{5000, 0, 0}
	if got := search(0, 65); got != 0 {
		t.Fatalf("pitch 71 rejected by 65: %d", got)
	}
	if got := search(0, 72); got != 101 {
		t.Fatalf("pitch 71 within 72: %d", got)
	}
	if got := search(0, 0); got != 101 {
		t.Fatalf("0 disables: %d", got)
	}
}

// SearchEx place letter (i44 section 6, TestSearchExPlaceNoDraw): the keep
// pre-pass draws the 96% roll (target alive, in range), then clears the
// target because place 7 does not exist; the scan applies the place test only
// when the place exists, so both units are accepted (NEAREST: 100 first, 101
// replaces with 51%), and the final 51% roll is always drawn: >= 2 draws and
// a non-zero result. The old expectation (0, no draw) was wrong.
func TestSearchExPlaceNoDraw(t *testing.T) {
	w, me := newPolicyWorld(t, []int{50, 50}, []float32{300, 100})
	me.target = 101
	before := *w.rt.rng
	got := w.rt.SearchEx(me.rec, "EP", 1000, 0, 7, 0, 0x41)
	if got != 100 && got != 101 {
		t.Fatalf("EP with a missing place must ignore the place: %d", got)
	}
	if n := rngDraws(before, *w.rt.rng); n < 2 || n > 3 {
		t.Fatalf("EP missing place drew %d times, want keep + final (+1 replace)", n)
	}
	if me.target != 0 && me.target != got {
		t.Fatalf("target %d after search returned %d", me.target, got)
	}
}

// An existing place that contains neither unit: the keep fails on the place
// (target cleared), the scan rejects both, the final roll writes 0 or leaves
// the cleared 0 (i44 section 6).
func TestSearchExPlaceExistingEmpty(t *testing.T) {
	w, me := newPolicyWorld(t, []int{50, 50}, []float32{300, 100})
	ents := w.rt.ps.mp.ents
	pid := ents.Places.Add(entities.Place{})
	p, ok := ents.Places.Get(pid)
	if !ok {
		t.Skip("no place record")
	}
	putPlaceBox(p.Raw[:], [3]float32{-90000, -90000, -90000}, [3]float32{-89000, -89000, -89000})
	if _, _, ok := w.rt.placeBox(int(pid)); !ok {
		t.Skip("place box not readable")
	}
	me.target = 101
	before := *w.rt.rng
	if got := w.rt.SearchEx(me.rec, "EP", 1000, 0, int(pid), 0, 0x41); got != 0 {
		t.Fatalf("EP with an empty place: %d", got)
	}
	if me.target != 0 {
		t.Fatalf("target %d", me.target)
	}
	if n := rngDraws(before, *w.rt.rng); n != 2 {
		t.Fatalf("drew %d, want keep + final", n)
	}
	// Both inside the place: found again.
	putPlaceBox(p.Raw[:], [3]float32{-1000, -1000, -1000}, [3]float32{1000, 1000, 1000})
	if got := w.rt.SearchEx(me.rec, "EP", 1000, 0, int(pid), 0, 0x41); got == 0 {
		t.Fatal("EP inside the place found nothing")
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
	if got := rt.Search(me.rec, "S", 1000); got != 0 {
		t.Fatalf("siege unit without TRIGGER_STONE_ATTACK: %d", got)
	}
	rt.ents[100].stoneTrig = true
	if got := rt.Search(me.rec, "S", 1000); got != 100 {
		t.Fatalf("siege unit: %d", got)
	}
	if got := rt.Search(me.rec, "E", 1000); got != 101 {
		t.Fatalf("E skips siege: %d", got)
	}
}

// Item searches (0x6519D0 -> 0x503680) run over the structures; a world
// without structures finds nothing (TestPlaySearchItemGatesAndWalls covers
// the live search).
func TestSearchItemEmpty(t *testing.T) {
	w, me := newPolicyWorld(t, []int{50}, []float32{100})
	for _, f := range []string{"EC", "EGC", "EK"} {
		if got := w.rt.SearchItem(me.rec, f, 3000); got != 0 {
			t.Fatalf("%s: %d", f, got)
		}
	}
}

// putPlaceBox writes a place's inclusive bounds at +0x3A.
func putPlaceBox(raw []byte, lo, hi [3]float32) {
	for i := 0; i < 3; i++ {
		wrF32(raw, 0x3A+4*i, lo[i])
		wrF32(raw, 0x3A+12+4*i, hi[i])
	}
}

// rngDraws counts the sim RNG steps between two states (at most 64).
func rngDraws(before, after rng.LCG) int {
	for n := 0; n <= 64; n++ {
		if before == after {
			return n
		}
		before.Step()
	}
	return -1
}

// i44 section 6 draw counts: a successful keep costs exactly one draw; a
// miss costs the keep roll, any replace rolls and the final 51% roll; with no
// target only the replace and final rolls are drawn.
func TestSearchDrawCounts(t *testing.T) {
	// One candidate only: no replace roll is possible.
	w, me := newPolicyWorld(t, []int{50}, []float32{100})
	rt := w.rt
	keeps, misses := 0, 0
	for i := 0; i < 400; i++ {
		me.target = 100
		before := *rt.rng
		got := rt.Search(me.rec, "E", 1000)
		n := rngDraws(before, *rt.rng)
		switch {
		case got == 100 && n == 1:
			keeps++
		case n == 2 && (me.target == 0 || me.target == 100):
			misses++
		default:
			t.Fatalf("got %d target %d after %d draws", got, me.target, n)
		}
	}
	if keeps < 360 || misses == 0 {
		t.Fatalf("keeps %d misses %d", keeps, misses)
	}
	me.target = 0
	before := *rt.rng
	if got := rt.Search(me.rec, "E", 1000); got != 100 || rngDraws(before, *rt.rng) != 1 {
		t.Fatalf("no target: got %d, %d draws (final roll only)", got, rngDraws(before, *rt.rng))
	}
	// Out of range target: cleared before the 96 roll, so no keep draw.
	me.target = 100
	before = *rt.rng
	if got := rt.Search(me.rec, "E", 50); got != 0 || me.target != 0 || rngDraws(before, *rt.rng) != 1 {
		t.Fatalf("out of range: got %d target %d draws %d", got, me.target, rngDraws(before, *rt.rng))
	}
	// "S" never draws without siege candidates and never writes.
	me.target = 100
	before = *rt.rng
	if got := rt.Search(me.rec, "S", 1000); got != 0 || me.target != 100 || rngDraws(before, *rt.rng) != 0 {
		t.Fatal("S drew or wrote")
	}
}

// The scan's distance gate shrinks in NEAREST (i44 Q2): with the nearer unit
// first in iteration order a farther one is skipped before counting toward
// the cap, so no replace roll is drawn; the cap counts accepted candidates in
// iteration order, not the nearest N.
func TestSearchShrinkingGateAndCap(t *testing.T) {
	w, me := newPolicyWorld(t, []int{50, 50}, []float32{100, 300})
	rt := w.rt
	for i := 0; i < 50; i++ {
		me.target = 0
		before := *rt.rng
		if got := rt.Search(me.rec, "E", 1000); got != 100 || rngDraws(before, *rt.rng) != 1 {
			t.Fatalf("nearer first: got %d", got)
		}
	}
	// r < 200: cap 2 -> 3 accepted. Five units ordered farthest first: the
	// gate never shrinks out the later nearer ones, so the scan stops after
	// the third accepted (recno 102) and 103/104 are never seen.
	w, me = newPolicyWorld(t, []int{50, 50, 50, 50, 50}, []float32{150, 140, 130, 120, 110})
	rt = w.rt
	for i := 0; i < 200; i++ {
		me.target = 0
		if got := rt.Search(me.rec, "E", 190); got > 102 {
			t.Fatalf("candidate %d beyond the cap was visited", got)
		}
	}
}

// 3-D distance: a unit 100 away on the ground but 200 below is out of a 150
// range.
func TestSearch3DDistance(t *testing.T) {
	w, me := newPolicyWorld(t, []int{50}, []float32{100})
	w.rt.ents[100].act.pos[2] = -200
	if got := w.rt.Search(me.rec, "E", 150); got != 0 {
		t.Fatalf("3-D distance ignored: %d", got)
	}
}

// Class-0 range reduction of 0x54B480 (i48 #2, dis 0x54C3CE..0x54C3E5): for a
// class-0 (citizen) candidate and r >= 400 the range becomes trunc(r/1.2)
// for that candidate's range gate and take test, and is restored after it.
func TestSearchCitizenRangeAtLeast400(t *testing.T) {
	// r 500 -> rc 416: a citizen at 410 is in, one at 420 is out, while a
	// class-1 unit at 420 is in (the full r).
	for _, c := range []struct {
		dist float32
		cls  int
		want int
	}{{410, rules.ClassCitizen, 100}, {420, rules.ClassCitizen, 0}, {420, 1, 100}} {
		w, me := newPolicyWorld(t, []int{50}, []float32{c.dist})
		w.cb.units[100].class, w.rt.ents[100].class = c.cls, c.cls
		if got := w.rt.Search(me.rec, "E", 500); got != c.want {
			t.Fatalf("class %d at %v, r 500: got %d want %d", c.cls, c.dist, got, c.want)
		}
	}
	// r exactly 400 -> rc 333: a citizen at 350 is out.
	w, me := newPolicyWorld(t, []int{50}, []float32{350})
	w.cb.units[100].class, w.rt.ents[100].class = rules.ClassCitizen, rules.ClassCitizen
	if got := w.rt.Search(me.rec, "E", 400); got != 0 {
		t.Fatalf("citizen at 350, r 400 (rc 333): got %d", got)
	}
	// Mode 1 take test (line 483) uses the reduced rc*rc: a class-1 unit at
	// 450 sets bestD 202500; a citizen at 300 then has rc*rc = 416^2 =
	// 173056 <= bestD and is taken without the 51% roll (unreduced 250000
	// would leave it to the roll). The restored r keeps later gates at 500.
	w, me = newPolicyWorld(t, []int{50, 50}, []float32{450, 300})
	w.cb.units[101].class, w.rt.ents[101].class = rules.ClassCitizen, rules.ClassCitizen
	for i := 0; i < 50; i++ {
		me.target = 0
		if got := w.rt.Search(me.rec, "E", 500); got != 101 {
			t.Fatalf("call %d: citizen at 300 not auto-taken: %d", i, got)
		}
	}
}

// r < 400: no reduction for a citizen (the gate is cmp r,0x190; jl).
func TestSearchCitizenRangeBelow400(t *testing.T) {
	w, me := newPolicyWorld(t, []int{50}, []float32{398})
	w.cb.units[100].class, w.rt.ents[100].class = rules.ClassCitizen, rules.ClassCitizen
	if got := w.rt.Search(me.rec, "E", 399); got != 100 {
		t.Fatalf("citizen at 398, r 399: got %d", got)
	}
	// Mode 1 with the full r: class-1 at 350 (bestD 122500), citizen at 300:
	// r*r = 159201 > bestD, so the citizen is only taken by the 51% roll and
	// some seeds keep 100.
	w, me = newPolicyWorld(t, []int{50, 50}, []float32{350, 300})
	w.cb.units[101].class, w.rt.ents[101].class = rules.ClassCitizen, rules.ClassCitizen
	kept := false
	for i := 0; i < 50 && !kept; i++ {
		me.target = 0
		kept = w.rt.Search(me.rec, "E", 399) == 100
	}
	if !kept {
		t.Fatal("citizen below 400 was always auto-taken")
	}
}

// TestAimDiffItem pins the 0x544690 aim arithmetic: the absolute bearing is
// truncated (0x653000), not the relative angle, and the heading is
// subtracted once.
func TestAimDiffItem(t *testing.T) {
	for _, c := range []struct {
		h, bearing float32
		want       int
	}{
		{10.2, 12.1, 2}, // a = 12, 12 - 10.2 = 1.8 -> 2 (the relative angle 1.9 truncates to 1)
		{10.0, 11.6, 1}, // a = 11
		{359.6, 0.5, 0}, // wraps: a = 360, d = 0.4
		{90, 80.5, 350}, // a = 80, -10 -> 350
	} {
		if got := aimDiff(c.h, wrap180(c.h-c.bearing)); got != c.want {
			t.Errorf("h %v bearing %v: diff %d want %d", c.h, c.bearing, got, c.want)
		}
	}
}

// TestSearchDeadHeroSkipped: 0x54B480 l.315 skips dead candidates before
// the hostility test 0x5094D0, so its main-character exemption never lets a
// dead hero through.
func TestSearchDeadHeroSkipped(t *testing.T) {
	w, me := newPolicyWorld(t, []int{50}, []float32{100})
	rt := w.rt
	old := rt.hero
	rt.hero = 100
	defer func() { rt.hero = old }()
	if got := rt.Search(me.rec, "E", 1000); got != 100 {
		t.Fatalf("live candidate not found: %d", got)
	}
	me.target = 0
	rt.ents[100].dead = true
	if got := rt.Search(me.rec, "E", 1000); got != 0 {
		t.Fatalf("dead main character picked: %d", got)
	}
}

// PlaceReached is is_unit_inside_place (0x653F30): valid place, inclusive box [C i59].
func TestPlaceReachedI59(t *testing.T) {
	w, me := newPolicyWorld(t, []int{50}, []float32{300})
	ents := w.rt.ps.mp.ents
	pid := ents.Places.Add(entities.Place{})
	p, ok := ents.Places.Get(pid)
	if !ok {
		t.Skip("no place record")
	}
	putPlaceBox(p.Raw[:], [3]float32{-90000, -90000, -90000}, [3]float32{-89000, -89000, -89000})
	if w.rt.PlaceReached(int(pid), me.rec) {
		t.Fatal("outside the box")
	}
	putPlaceBox(p.Raw[:], [3]float32{-1000, -1000, -1000}, [3]float32{1000, 1000, 1000})
	if !w.rt.PlaceReached(int(pid), me.rec) {
		t.Fatal("inside the box")
	}
	if w.rt.PlaceReached(int(pid)+50, me.rec) {
		t.Fatal("invalid place")
	}
}
