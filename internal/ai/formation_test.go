package ai

import (
	"math"
	"testing"
)

func TestByteAngle(t *testing.T) {
	for _, c := range []struct {
		rad  float64
		want uint8
	}{{0, 0}, {math.Pi / 2, 64}, {math.Pi, 128}, {2 * math.Pi, 0}, {-math.Pi / 2, 192}, {-0.01, 0}} {
		if got := ByteAngle(c.rad); got != c.want {
			t.Errorf("ByteAngle(%v) = %d want %d", c.rad, got, c.want)
		}
	}
	if math.Abs(float64(LutCos(64))) > 1e-6 || math.Abs(float64(LutSin(64))-1) > 1e-6 {
		t.Error("LUT quarter turn")
	}
}

func TestFormationGrid(t *testing.T) {
	for n, cols := range map[int]int{1: 1, 2: 2, 4: 2, 5: 3, 9: 3, 10: 4, 16: 4, 17: 5, 20: 5} {
		if FormationCols(n) != cols {
			t.Errorf("cols(%d) = %d", n, FormationCols(n))
		}
	}
	// Heading 0: the grid lies behind the anchor (-x), rows 100 apart,
	// columns spread across y centred on the anchor line.
	sl, depth := FormationSlots(5, 0) // 3 columns
	if depth != 200 || len(sl) != 5 {
		t.Fatalf("depth %v n %d", depth, len(sl))
	}
	want := [][2]float32{{-100, 100}, {-100, 0}, {-100, -100}, {-200, 100}, {-200, 0}}
	for i, w := range want {
		if sl[i].OffX != w[0] || sl[i].OffY != w[1] {
			t.Errorf("slot %d = (%v,%v) want %v", i, sl[i].OffX, sl[i].OffY, w)
		}
		if sl[i].Fwd != w[0] || sl[i].Lat != w[1] {
			t.Errorf("raw %d = (%v,%v)", i, sl[i].Fwd, sl[i].Lat)
		}
	}
	// A quarter turn (heading +y) rotates the grid: behind is -y.
	sl, _ = FormationSlots(1, math.Pi/2)
	if math.Abs(float64(sl[0].OffX)) > 1e-3 || math.Abs(float64(sl[0].OffY)+100) > 1e-3 {
		t.Errorf("rotated slot %+v", sl[0])
	}
	if BehindBack(1) != -100 || BehindBack(10) != -250 || BehindBack(20) != -300 {
		t.Errorf("behind %v %v %v", BehindBack(1), BehindBack(10), BehindBack(20))
	}
	for n, want := range map[int]int{1: 200, 2: 300, 5: 400, 10: 500, 17: 600} {
		if FollowRadius(true, n) != want {
			t.Errorf("FollowRadius(%d) = %d", n, FollowRadius(true, n))
		}
	}
	if FollowRadius(false, 10) != 200 {
		t.Error("non-leader follow radius")
	}
}

func TestMatchSlotsBucketsAndNearest(t *testing.T) {
	slots, _ := FormationSlots(3, 0)
	// Two infantry (class 1) and one archer (class 5): infantry take the
	// first two slots, the archer the last. Members start near slot 1.
	ms := []SlotMember{
		{Rec: 10, Class: 5, Alive: true, X: -300, Y: 0},
		{Rec: 11, Class: 1, Alive: true, X: -100, Y: 100},
		{Rec: 12, Class: 1, Alive: true, X: -100, Y: -100},
	}
	got := MatchSlots(ms, slots, [2]float32{}, [2]float32{}, [2]float32{})
	if len(got) != 3 {
		t.Fatalf("assignments %v", got)
	}
	byslot := map[int]int{}
	for _, a := range got {
		byslot[a.Slot] = a.Rec
	}
	// slot 0 = (-100, +100) -> 11, slot 1 = (-100, 0) -> remaining infantry 12,
	// slot 2 (bucket C) -> the archer.
	if byslot[0] != 11 || byslot[1] != 12 || byslot[2] != 10 {
		t.Errorf("slots %v", byslot)
	}
	// Dead members are skipped; a class with no slot (7) gets none.
	ms[1].Alive = false
	ms = append(ms, SlotMember{Rec: 13, Class: 7, Alive: true})
	got = MatchSlots(ms, slots, [2]float32{}, [2]float32{}, [2]float32{})
	for _, a := range got {
		if a.Rec == 11 || a.Rec == 13 {
			t.Errorf("unexpected assignment %v", a)
		}
	}
}

func TestMatchSlotsStickiness(t *testing.T) {
	slots, _ := FormationSlots(2, 0)
	// Member 21 holds slot 0's raw offsets and is 5 units farther than 22:
	// within the hysteresis of 10 it keeps the slot.
	ms := []SlotMember{
		{Rec: 21, Class: 1, Alive: true, X: -100 - 5, Y: 50, Fwd: slots[0].Fwd, Lat: slots[0].Lat, HasSlot: true},
		{Rec: 22, Class: 1, Alive: true, X: -100, Y: 50},
	}
	got := MatchSlots(ms, slots, [2]float32{}, [2]float32{1e6, 1e6}, [2]float32{})
	if got[0].Rec != 21 {
		t.Errorf("sticky member lost the slot: %v", got)
	}
	ms[0].X = -100 - 40 // too far for the hysteresis
	got = MatchSlots(ms, slots, [2]float32{}, [2]float32{1e6, 1e6}, [2]float32{})
	if got[0].Rec != 22 {
		t.Errorf("hysteresis too wide: %v", got)
	}
}

func TestPathStatusKeepShare(t *testing.T) {
	for s, want := range map[PathStatus]bool{PathPending: true, PathReady: false, PathNoRoute: false, PathFollowing: true} {
		if s.KeepShare() != want {
			t.Errorf("status %d keep %v", s, !want)
		}
	}
	if PlanStatus(3) != PathReady || PlanStatus(0) != PathNoRoute {
		t.Error("PlanStatus")
	}
}

// Crew slots are picked by the squared integer xy distance (not xz), with the
// slot and unit positions truncated first [C i23 section 6].
func TestPickSlotUsesTruncatedXY(t *testing.T) {
	slots := []Slot{
		{Kind: 1, X: 10, Y: 100, Z: 0},
		{Kind: 1, X: 40, Y: 0, Z: 900}, // far in z, near in xy
		{Kind: 3, X: 0, Y: 30, Z: 0},   // B: either role
	}
	if got := PickSlot(slots, 1, 0.9, 0.9); got != 2 {
		t.Errorf("nearest by xy among M|B: %d", got)
	}
	if got := PickSlot(slots, 2, 0, 0); got != 2 {
		t.Errorf("an F request matches a B slot: %d", got)
	}
	if got := PickSlot(slots[:2], 1, 38.9, 0.9); got != 1 {
		t.Errorf("z must not matter: %d", got)
	}
}
