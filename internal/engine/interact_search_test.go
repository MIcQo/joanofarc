package engine

import "testing"

// Hero at the origin facing +x (heading 0).
var testHero = interactHero{Recno: 1, Controlled: 1, Nation: 1}

func TestNearestInFrontRadiusAndFacing(t *testing.T) {
	all := func(*interactUnit) bool { return true }
	cands := []interactUnit{
		{Recno: 1, Pos: [3]float32{10, 0, 0}},               // the hero itself
		{Recno: 2, Pos: [3]float32{-50, 0, 0}},              // behind
		{Recno: 3, Pos: [3]float32{100, 0, 0}},              // exactly on the radius
		{Recno: 4, Pos: [3]float32{0, 60, 0}},               // 90 degrees to the side: in
		{Recno: 5, Pos: [3]float32{30, 0, 0}, Hidden: true}, // hidden
		{Recno: 6, Pos: [3]float32{0, -60, 0}},              // equal distance, later: replaces 4
		{Recno: 7, Pos: [3]float32{100.5, 0, 0}},            // outside
	}
	if got := nearestInFront(testHero, cands, 100, all); got != 6 {
		t.Fatalf("nearest = %d, want 6 (later equal distance wins)", got)
	}
	if got := nearestInFront(testHero, cands[:4], 100, all); got != 4 {
		t.Fatalf("nearest = %d, want 4", got)
	}
	if got := nearestInFront(testHero, cands[:3], 100, all); got != 3 {
		t.Fatalf("radius is inclusive: got %d", got)
	}
	if got := nearestInFront(testHero, cands[:2], 100, all); got != 0 {
		t.Fatalf("behind / self: got %d", got)
	}
}

func TestInteractPredicates(t *testing.T) {
	cands := []interactUnit{
		{Recno: 2, Pos: [3]float32{50, 0, 0}, Talk: 1},                                // no type bit
		{Recno: 3, Pos: [3]float32{80, 0, 0}, Talk: 1, TypeMask: 0x200},               // talkable
		{Recno: 4, Pos: [3]float32{150, 0, 0}, Hire: 1, Hostile: true},                // hire
		{Recno: 5, Pos: [3]float32{120, 0, 150}, Hire: 1, Hostile: true},              // hire, |dz| > 100
		{Recno: 6, Pos: [3]float32{90, 0, 0}, Prisoner: true},                         // prisoner
		{Recno: 7, Pos: [3]float32{40, 0, 0}, Prisoner: true, Talk: 1},                // talkable prisoner: no
		{Recno: 8, Pos: [3]float32{20, 0, 0}, Prisoner: true, Hostile: true, Talk: 0}, // hostile
	}
	if got := talkTarget(testHero, cands); got != 3 {
		t.Fatalf("talk = %d", got)
	}
	if got := hireTarget(testHero, cands); got != 4 {
		t.Fatalf("hire = %d", got)
	}
	if got := prisonerTarget(testHero, cands); got != 6 {
		t.Fatalf("prisoner = %d", got)
	}
}

func TestAcceptTalk(t *testing.T) {
	if !acceptTalk(testHero, true, [3]float32{100, 0, 0}) {
		t.Fatal("100 units ahead must be accepted")
	}
	if acceptTalk(testHero, true, [3]float32{100, 1, 0}) {
		t.Fatal("beyond 100 units")
	}
	if acceptTalk(testHero, false, [3]float32{50, 0, 0}) {
		t.Fatal("flag +0x2ED clear")
	}
	if acceptTalk(interactHero{Recno: 2, Controlled: 1}, true, [3]float32{50, 0, 0}) {
		t.Fatal("source not the controlled hero")
	}
	if acceptTalk(testHero, true, [3]float32{-50, 0, 0}) {
		t.Fatal("behind")
	}
}

func TestInteractItemTarget(t *testing.T) {
	fwd := [3]float32{1, 0, 0}
	items := []interactItem{
		{Recno: 1, Pos: [3]float32{50, 0, 0}, Kind7E: 0x200},
		{Recno: 2, Pos: [3]float32{40, 0, 50}, Kind7E: 0x200},           // |dz| 50 > 100/3
		{Recno: 3, Pos: [3]float32{30, 0, 0}, Kind7E: 0x200, Nation: 2}, // foreign, not a gate
		{Recno: 4, Pos: [3]float32{20, 0, 0}},                           // not interactable
	}
	if got := interactItemTarget(testHero, fwd, items, 100); got != 1 {
		t.Fatalf("item = %d", got)
	}
	// Gates: state < 2, and < 1 when type +0x66 is set.
	gate := interactItem{Recno: 9, Pos: [3]float32{10, 0, 0}, Kind7E: 0x200, Class: 1, State: 1}
	if got := interactItemTarget(testHero, fwd, []interactItem{gate}, 100); got != 9 {
		t.Fatalf("gate state 1 = %d", got)
	}
	gate.Type66 = 1
	if got := interactItemTarget(testHero, fwd, []interactItem{gate}, 100); got != 0 {
		t.Fatalf("gate state 1 with +0x66 = %d", got)
	}
	// A foreign gate passes only from behind (gate faces -x away from the hero), standing, type kind != 5.
	fg := interactItem{Recno: 10, Pos: [3]float32{10, 0, 0}, Kind7E: 0x200, Class: 1, Nation: 2, HP: 5, YawDeg: 0}
	if got := interactItemTarget(testHero, fwd, []interactItem{fg}, 100); got != 10 {
		t.Fatalf("foreign gate seen from behind = %d", got)
	}
	fg.YawDeg = 180
	if got := interactItemTarget(testHero, fwd, []interactItem{fg}, 100); got != 0 {
		t.Fatalf("foreign gate from the front = %d", got)
	}
	fg.YawDeg, fg.HP = 0, 0
	if got := interactItemTarget(testHero, fwd, []interactItem{fg}, 100); got != 0 {
		t.Fatalf("broken foreign gate = %d", got)
	}
}

func TestInteractLadderFacing(t *testing.T) {
	// Ladder at x=50 with axis -x (pointing back at the hero), top 200 up.
	lad := interactItem{Recno: 5, Pos: [3]float32{50, 0, 0}, Class: 0xB, Axis: [3]float32{-1, 0, 0}, TopZ: 200}
	// Bottom: hero - item = (-50,0,0), dot(L, rel) = 50 >= 0, dot(L, fwd +x) = -1 <= 0.
	if got := interactItemTarget(testHero, [3]float32{1, 0, 0}, []interactItem{lad}, 100); got != 5 {
		t.Fatalf("ladder bottom = %d", got)
	}
	// Facing away from the ladder: no bottom entry.
	if got := interactItemTarget(testHero, [3]float32{-1, 0, 0}, []interactItem{lad}, 100); got != 0 {
		t.Fatalf("ladder facing away = %d", got)
	}
	lad.Busy = true
	if got := interactItemTarget(testHero, [3]float32{1, 0, 0}, []interactItem{lad}, 100); got != 0 {
		t.Fatalf("busy ladder = %d", got)
	}
	// Top: hero standing at the top on the far side, facing along the axis.
	top := interactItem{Recno: 6, Pos: [3]float32{-50, 0, -200}, Class: 0xB, Axis: [3]float32{-1, 0, 0}, TopZ: 200}
	if got := interactItemTarget(testHero, [3]float32{-1, 0, 0}, []interactItem{top}, 100); got != 6 {
		t.Fatalf("ladder top = %d", got)
	}
}
