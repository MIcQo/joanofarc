package rules

import "testing"

func TestFindAimTargetConeAndNearest(t *testing.T) {
	c := AimConsts{R: 25, MaxDist: 2500, HalfAngle: 60}
	v := AimView{FPS: true} // looking along +X from the origin
	// Perpendicular offset 24 at distance 100 is inside (25 + 1); 27 is not.
	near := AimCandidate{ID: 1, Pos: [3]float32{100, 24, 0}}
	far := AimCandidate{ID: 2, Pos: [3]float32{1000, 0, 0}}
	out := AimCandidate{ID: 3, Pos: [3]float32{100, 27, 0}}
	if got := c.FindAimTarget(v, []AimCandidate{far, near, out}); got != 1 {
		t.Fatalf("nearest in cone: %d", got)
	}
	if got := c.FindAimTarget(v, []AimCandidate{out}); got != 0 {
		t.Fatalf("outside the cone: %d", got)
	}
	// The cone widens with range: 1000 away accepts 25+10 = 35.
	wide := AimCandidate{ID: 4, Pos: [3]float32{1000, 34, 0}}
	if got := c.FindAimTarget(v, []AimCandidate{wide}); got != 4 {
		t.Fatalf("widening cone: %d", got)
	}
	// Beyond MaxDist: nothing.
	if got := c.FindAimTarget(v, []AimCandidate{{ID: 5, Pos: [3]float32{2600, 0, 0}}}); got != 0 {
		t.Fatalf("range cap: %d", got)
	}
}

func TestAimGateHeadingOnlyOutsideFPS(t *testing.T) {
	c := AimConsts{R: 25, MaxDist: 2500, HalfAngle: 60}
	v := AimView{H: 100, AimH: 0}
	if c.AimGate(v) {
		t.Fatal("K/J scheme: 100 deg off is outside the 60 deg gate")
	}
	v.FPS = true
	if !c.AimGate(v) {
		t.Fatal("FPS has no heading limit")
	}
	v.V = 61
	if c.AimGate(v) {
		t.Fatal("pitch is always limited")
	}
	if !(AimConsts{HalfAngle: 60}).AimGate(AimView{H: 350, AimH: 5}) {
		t.Fatal("heading wraps")
	}
}

// Equal distances: the first candidate in scan order (the higher recno, the
// scan being descending) keeps the pick through the strict compare.
func TestFindAimTargetTieKeepsFirstScanned(t *testing.T) {
	c := AimConsts{R: 25, MaxDist: 2500, HalfAngle: 60}
	v := AimView{H: 0, V: 0}
	hi := AimCandidate{ID: 9, Pos: [3]float32{500, 10, 0}}
	lo := AimCandidate{ID: 3, Pos: [3]float32{500, -10, 0}}
	if got := c.FindAimTarget(v, []AimCandidate{hi, lo}); got != 9 {
		t.Fatalf("tie picked %d, want 9", got)
	}
}
