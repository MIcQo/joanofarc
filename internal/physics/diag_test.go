package physics

import (
	"math"
	"testing"

	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

// Diagonal tasks 0x11-0x14 use the ShiftLeft speed, not the run speed
// [C: 0x4F0B50], and the dex bonus scales them but not the pure shifts.
func TestDriveDiagonalUsesShiftLeftSpeed(t *testing.T) {
	def := resources.UnitDef{RunSpeed: 5, WalkSpeed: 3, ShiftLeftSpeed: 2, ShiftRightSpeed: 2, ShiftBackSpeed: 1.5}
	run := func(in DriveInput, dt int) DriveResult {
		return DriveDT(nil, def, [3]float32{}, 0, in, worldCyl(), nil, dt)
	}
	d := run(DriveInput{Forward: 1, Strafe: -1}, 33)
	if d.Gait != Diagonal {
		t.Fatalf("gait %v", d.Gait)
	}
	want := float64(Speed(def, ShiftLeft))
	if got := math.Hypot(float64(d.Pos[0]), float64(d.Pos[1])); math.Abs(got-want) > 1e-3 {
		t.Fatalf("diagonal step %v want %v", got, want)
	}
	// 45 degrees off the heading (left of forward = +y at heading 0).
	if math.Abs(float64(d.Pos[0]-d.Pos[1])) > 1e-3 || d.Pos[1] <= 0 {
		t.Fatalf("diagonal direction %v", d.Pos)
	}
	dx := run(DriveInput{Forward: 1, Strafe: -1, DexFactor: 1.5}, 33)
	if math.Abs(float64(dx.Pos[0])/float64(d.Pos[0])-1.5) > 1e-3 {
		t.Fatalf("dex on diagonal %v vs %v", dx.Pos, d.Pos)
	}
	s := run(DriveInput{Strafe: -1, DexFactor: 1.5}, 33)
	s0 := run(DriveInput{Strafe: -1}, 33)
	if s.Pos != s0.Pos {
		t.Fatalf("dex must not scale a pure strafe: %v vs %v", s.Pos, s0.Pos)
	}
	// 2 ms vs 33 ms: same travel over 1980 ms.
	for _, in := range []DriveInput{{Forward: 1, Strafe: 1}, {Forward: -1, Strafe: -1}} {
		a, b := [3]float32{}, [3]float32{}
		for e := 0; e < 1980; e += 33 {
			a = DriveDT(nil, def, a, 0, in, worldCyl(), nil, 33).Pos
		}
		for e := 0; e < 1980; e += 2 {
			b = DriveDT(nil, def, b, 0, in, worldCyl(), nil, 2).Pos
		}
		if math.Abs(float64(a[0]-b[0])) > 0.05 || math.Abs(float64(a[1]-b[1])) > 0.05 {
			t.Fatalf("33 ms %v vs 2 ms %v", a, b)
		}
	}
}

func worldCyl() world.Cylinder { return world.Cylinder{Radius: 15, Height: 78} }

// A body with a wall clearance (types 9/0xA/0xB/0xE/0xF/0x11, i58 Q5) is
// blocked by walls within it, and one already inside the band can still move
// away [C: 0x6718C0 radius clearance; H: fallback].
func TestDisplaceWallClearance(t *testing.T) {
	w := oneStage() // walkable x 1000…1400, y 0…200
	self := world.Cylinder{Radius: 15, Height: 78, WallRadius: 15}
	// Straight into the band: the edge slide has |cos| = 0, so the fan turns
	// the step until it stays out of the band: +1.21 rad is the first walkable
	// angle (-0.01, +0.21, -0.21, ..., +1.01, -1.01 all end within 15 units).
	r := Displace(w, [3]float32{1100, 180, 7}, [2]float32{0, 10}, self, nil)
	if !r.Blocked || r.SlideTurn || r.Pos[1] >= 185 || !near(float64(r.Pos[0]), 1100-10*math.Sin(1.21), 1e-3) {
		t.Fatalf("into the wall band: %+v", r)
	}
	r = Displace(w, [3]float32{1100, 180, 7}, [2]float32{5, 0}, self, nil)
	if r.Blocked || r.Pos[0] != 1105 {
		t.Fatalf("along the wall: %+v", r)
	}
	r = Displace(w, [3]float32{1100, 195, 7}, [2]float32{0, -5}, self, nil)
	if r.Pos[1] != 190 {
		t.Fatalf("leaving the band: %+v", r)
	}
}

// On-foot units (hero type 0, AI type 1) move with wall radius 0: the centre
// may go right up to the wall whatever the cylinder radius [C i58 Q5,
// CORRECTS i25 sec 3].
func TestDisplaceUnitRadiusZero(t *testing.T) {
	w := oneStage() // walkable x 1000…1400, y 0…200
	r := Displace(w, [3]float32{1100, 180, 7}, [2]float32{0, 10}, world.Cylinder{Radius: 15, Height: 78}, nil)
	if r.Blocked || r.Pos[1] != 190 {
		t.Fatalf("radius 0 into the old band: %+v", r)
	}
	r = Displace(w, [3]float32{1100, 195, 7}, [2]float32{0, 10}, world.Cylinder{Radius: 15, Height: 78}, nil)
	if !r.Blocked || r.Pos[1] > 200 {
		t.Fatalf("radius 0 still stops at the wall: %+v", r)
	}
	if world.MoveRadius(0, 30, 40) != 0 || world.MoveRadius(1, 30, 40) != 0 || world.MoveRadius(9, 30, 40) != 40 || world.MoveRadius(6, 30, 45) != 15 {
		t.Fatal("MoveRadius table")
	}
}
