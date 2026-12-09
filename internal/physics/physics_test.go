package physics

import (
	"math"
	"os"
	"testing"

	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/world"
)

// Shipped GAMEPLAY.RES {THROWI} values (S07 §4.1).
var (
	can = resources.ProjectileParams{TL: 8000, DL: 4000, M: 1, MXD: 4000, MND: 500, FC: 120000, TR: 150, AV: 3000, GL: 1, ZE: 20}
	stm = resources.ProjectileParams{TL: 8000, DL: 4000, M: 1, MXD: 200, MND: 20, FC: 15000, TR: 100, AV: 750, GL: 3, ZE: 20}
	arw = resources.ProjectileParams{TL: 7000, DL: 3000, M: 1, FC: 200, ZE: 20}
)

func near(a, b, eps float64) bool { return math.Abs(a-b) <= eps }

// flyFor integrates pr for exactly seconds of flight in ≤ 10 ms steps.
func flyFor(pr *Projectile, seconds float32) {
	rest := int32(math.Round(float64(seconds) * 1e6)) // µs
	for rest > 0 {
		step := min(rest, 10000)
		pr.stepMicro(step)
		rest -= step
	}
}

func TestSolveLaunchUnclamped(t *testing.T) {
	// 600 units at close range: the floor is −1.5 + 1.5·600/800 = −0.375, so
	// the direct solution stands: t = 600/3000 = 0.2 s.
	// The flight time uses the 3D distance.
	l := SolveLaunch(can, 0.25, [3]float32{0, 0, 0}, [3]float32{600, 0, 46.1})
	tt := math.Hypot(600, 46.1) / 3000
	if l.Lobbed || !near(float64(l.FlightTime), tt, 1e-6) {
		t.Fatalf("launch = %+v, want t = %v", l, tt)
	}
	wantX := 600 / 46.1 / tt
	wantZ := (1*9.81*tt*tt/2 + 46.1/46.1) / tt
	if !near(float64(l.Velocity[0]), wantX, 1e-3) || !near(float64(l.Velocity[2]), wantZ, 1e-3) || l.Velocity[1] != 0 {
		t.Fatalf("velocity = %v, want (%.4f, 0, %.4f)", l.Velocity, wantX, wantZ)
	}
	if !near(float64(l.Impulse[0]), wantX*1000, 1) {
		t.Fatalf("impulse = %v", l.Impulse)
	}
}

func TestSolveLaunchLobsAndLands(t *testing.T) {
	from := [3]float32{100, 200, 50}
	to := [3]float32{3100, 200, 50}
	l := SolveLaunch(can, 0.25, from, to)
	// Direct: t = 1 s, v = (65.08, 0, 4.905), vertical share 0.075 < 0.25 → lob.
	if !l.Lobbed {
		t.Fatalf("expected a lob: %+v", l)
	}
	// Independent search: t = 0.1 + 0.2k until vz/|v| ≥ 0.25.
	var want float64
	for k := 1; ; k++ {
		tt := 0.1 + 0.2*float64(k)
		vx := 3000 / 46.1 / tt
		vz := 9.81 * tt / 2
		if vz/math.Hypot(vx, vz) >= 0.25 {
			want = tt
			break
		}
	}
	if !near(float64(l.FlightTime), want, 1e-4) {
		t.Fatalf("flight time %v, want %v", l.FlightTime, want)
	}
	// Integrating the solved flight time follows the solver's parabola to the target.
	pr := NewProjectile("CAN", can, from, l)
	flyFor(pr, l.FlightTime)
	if !near(float64(pr.Pos[0]), 3100, 0.5) || !near(float64(pr.Pos[2]), 50, 0.5) {
		t.Fatalf("at t the shot is at %v, want (3100, 200, 50)", pr.Pos)
	}
	// With a ground function the shot stops on the ground.
	pr = NewProjectile("CAN", can, from, l)
	for i := 0; i < 1000 && !pr.Landed; i++ {
		pr.Step(33, func(x, y float32) (float32, bool) { return 50, true })
	}
	if !pr.Landed || pr.Pos[2] != 50 || !near(float64(pr.Pos[0]), 3100, 60) {
		t.Fatalf("ground landing at %v", pr.Pos)
	}
}

func TestSolveLaunchClampsToMaxRange(t *testing.T) {
	l := SolveLaunch(stm, 0.25, [3]float32{0, 0, 0}, [3]float32{0, 500, 0})
	if l.Target != [3]float32{0, 200, 0} {
		t.Fatalf("target = %v, want clamped to (0, 200, 0)", l.Target)
	}
	// 200 units: floor −1.125, so no lob; t = 200/750.
	if l.Lobbed || !near(float64(l.FlightTime), 200.0/750, 1e-6) {
		t.Fatalf("launch = %+v", l)
	}
}

func TestStraightFlight(t *testing.T) {
	l := Solve("ARW", arw, [3]float32{0, 0, 20}, [3]float32{0, 922, 20})
	if l.Velocity[0] != 0 || !near(float64(l.Velocity[1]), 200, 1e-4) || l.Velocity[2] != 0 {
		t.Fatalf("arrow velocity = %v", l.Velocity)
	}
	pr := NewProjectile("ARW", arw, [3]float32{0, 0, 20}, l)
	pr.Step(100, nil) // 0.1 s × 200 m/s × 46.1 = 922 units
	if !near(float64(pr.Pos[1]), 922, 0.01) || pr.Pos[2] != 20 {
		t.Fatalf("arrow after 0.1 s at %v", pr.Pos)
	}
	for i := 0; i < 100; i++ {
		pr.Step(100, nil)
	}
	if !pr.Landed {
		t.Fatal("arrow outlived TL")
	}
	if p := LaunchPoint(arw, [3]float32{1, 2, 3}); p != [3]float32{1, 2, 23} {
		t.Fatalf("launch point = %v", p)
	}
}

func TestMoverAndTurning(t *testing.T) {
	m := &Mover{Pos: [3]float32{0, 0, 0}, Speed: 5}
	m.Follow([][3]float32{{0, 0, 0}, {10, 0, 0}, {10, 7, 0}})
	if m.Step(nil) || m.Pos != [3]float32{5, 0, 0} || m.Heading != 0 {
		t.Fatalf("tick 1: %+v", m)
	}
	if m.Step(nil) || m.Pos != [3]float32{10, 0, 0} {
		t.Fatalf("tick 2: %+v", m)
	}
	if m.Step(func(x, y, z float32) (float32, bool) { return 3, true }) || m.Pos != [3]float32{10, 5, 3} || m.Heading != 90 {
		t.Fatalf("tick 3: %+v", m)
	}
	if !m.Step(nil) || !m.Arrived() || m.Pos[1] != 7 {
		t.Fatalf("tick 4: %+v", m)
	}
	if got := TurnToward(350, 10, 6); got != 356 {
		t.Fatalf("turn across 0 = %v", got)
	}
	if got := TurnToward(10, 350, 0); got != 350 {
		t.Fatalf("instant turn = %v", got)
	}
	if HeadingTo([3]float32{}, [3]float32{-1, 0, 0}) != 180 || HeadingTo([3]float32{}, [3]float32{0, -1, 0}) != 270 {
		t.Fatal("HeadingTo")
	}
	if ChooseGait(499, 50) != Walk || ChooseGait(500, 50) != Run {
		t.Fatal("ChooseGait")
	}
	def := resources.UnitDef{WalkSpeed: 3, RunSpeed: 5, ShiftBackSpeed: 1}
	if Speed(def, Run) != 5 || Speed(def, Walk) != 3 || Speed(def, ShiftBack) != 1 {
		t.Fatal("Speed")
	}
	if PathLength([][3]float32{{0, 0, 0}, {3, 4, 9}, {3, 0, 0}}) != 9 {
		t.Fatal("PathLength")
	}
}

// oneStage wraps a 2×1 strip of 200-unit cells in a world.
func oneStage() *world.World {
	f := &resources.PFD{
		Points: [][3]int32{{0, 0, 0}, {200, 0, 0}, {400, 0, 0}, {0, 200, 0}, {200, 200, 0}, {400, 200, 0}},
		Polys: []resources.PFDPoly{
			{BBox: [6]int32{0, 0, 0, 200, 200, 0}, Verts: []int32{1, 2, 5, 4}},
			{BBox: [6]int32{200, 0, 0, 400, 200, 0}, Verts: []int32{2, 3, 6, 5}},
		},
		Edges: []resources.PFDEdge{{PolyA: 1, SideA: 2, PolyB: 2, SideB: 4}},
		Grid:  &resources.PFDGrid{Cols: 2, Rows: 2, CellW: 400, CellH: 400, Values: []int32{7, 7, 7, 7}},
	}
	st := &world.Stage{Origin: [2]float32{1000, 0}, Size: [2]float32{400, 400}, Nav: world.NewNavMesh(f)}
	return &world.World{Stages: []*world.Stage{st}}
}

func TestKnockBackStopsAtWalls(t *testing.T) {
	w := oneStage()
	got := KnockBack(w, [3]float32{1100, 100, 7}, [3]float32{1000, 100, 7}, 150)
	if got != [3]float32{1250, 100, 7} {
		t.Fatalf("free knock-back = %v", got)
	}
	// 400 units towards +x would leave the strip at x = 1400: stop on the last walkable sample.
	got = KnockBack(w, [3]float32{1300, 100, 7}, [3]float32{1200, 100, 7}, 400)
	if got[0] > 1400 || got[0] < 1350 {
		t.Fatalf("wall knock-back = %v", got)
	}
	if got := KnockBack(w, [3]float32{1100, 100, 7}, [3]float32{1100, 100, 7}, 50); got != [3]float32{1100, 100, 7} {
		t.Fatal("coincident source must not move")
	}

	// Movers follow world routes and the world's ground.
	r, err := w.FindPath([3]float32{1050, 100, 7}, [3]float32{1350, 150, 7}, world.DefaultSearch)
	if err != nil || !r.Reached {
		t.Fatalf("route: %v %+v", err, r)
	}
	m := &Mover{Pos: [3]float32{1050, 100, 0}, Speed: 50}
	m.FollowRoute(r)
	for i := 0; i < 20 && !m.Step(WorldGround(w)); i++ {
	}
	if !m.Arrived() || m.Pos[0] != 1350 || m.Pos[1] != 150 || m.Pos[2] != 7 {
		t.Fatalf("mover ended at %v", m.Pos)
	}
}

// TestShippedProjectileFamilies solves a shot for every shipped family at
// three ranges and checks each lands on its (clamped) target (T1).
func TestShippedProjectileFamilies(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := resources.LoadGameplay(fsys, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, fam := range []string{"ARW", "PROJ", "EXPL", "STM", "STC", "CAN"} {
		p, ok := cfg.Projectiles[fam]
		if !ok {
			t.Fatalf("family %s missing", fam)
		}
		for _, dist := range []float32{150, 700, 2500} {
			from := LaunchPoint(p, [3]float32{0, 0, 0})
			to := [3]float32{dist, 0, 0}
			l := Solve(fam, p, from, to)
			if fam == "ARW" {
				continue // straight flight: see TestStraightFlight
			}
			// After the solved flight time the shot is at its (clamped, 3D) target.
			pr := NewProjectile(fam, p, from, l)
			flyFor(pr, l.FlightTime)
			for k := 0; k < 3; k++ {
				if !near(float64(pr.Pos[k]), float64(l.Target[k]), 0.5) {
					t.Errorf("%s at %.0f: at t=%.2f s the shot is at %v, target %v (lobbed %v)", fam, dist, l.FlightTime, pr.Pos, l.Target, l.Lobbed)
					break
				}
			}
		}
	}
}

func TestDriveSlidesAndCollides(t *testing.T) {
	w := oneStage() // walkable x 1000…1400, y 0…200, ground 7
	def := resources.UnitDef{WalkSpeed: 3, RunSpeed: 5, ShiftBackSpeed: 1, ShiftLeftSpeed: 1, ShiftRightSpeed: 2}
	self := world.Cylinder{Radius: 15, Height: 78}
	r := Drive(w, def, [3]float32{1100, 100, 0}, 0, DriveInput{Forward: 1}, self, nil)
	if r.Pos != [3]float32{1105, 100, 7} || r.Gait != Run || !r.Moving {
		t.Fatalf("run = %+v", r)
	}
	r = Drive(w, def, r.Pos, 0, DriveInput{Forward: 1, Walk: true}, self, nil)
	if r.Pos[0] != 1108 || r.Gait != Walk {
		t.Fatalf("walk = %+v", r)
	}
	r = Drive(w, def, r.Pos, 0, DriveInput{Forward: -1}, self, nil)
	if r.Pos[0] != 1107 || r.Gait != ShiftBack {
		t.Fatalf("back = %+v", r)
	}
	// Heading 0 (+X): strafe right is −Y.
	r = Drive(w, def, r.Pos, 0, DriveInput{Strafe: 1}, self, nil)
	if r.Pos[1] != 98 || r.Gait != ShiftRight {
		t.Fatalf("strafe = %+v", r)
	}
	r = Drive(w, def, r.Pos, 0, DriveInput{TurnDeg: -10}, self, nil)
	if r.Heading != 350 || r.Moving {
		t.Fatalf("turn = %+v", r)
	}
	// Running diagonally into the y = 200 wall slides along x.
	r = Drive(w, def, [3]float32{1100, 198, 7}, 45, DriveInput{Forward: 1}, self, nil)
	if !r.Blocked || r.Pos[1] != 198 || r.Pos[0] <= 1100 {
		t.Fatalf("slide = %+v", r)
	}
	// Straight into the x = 1400 end: blocked, stays.
	r = Drive(w, def, [3]float32{1398, 100, 7}, 0, DriveInput{Forward: 1}, self, nil)
	if !r.Blocked || r.Pos != [3]float32{1398, 100, 7} || r.Moving {
		t.Fatalf("wall = %+v", r)
	}
	// Another unit right ahead pushes back out of its cylinder.
	other := world.Cylinder{X: 1130, Y: 100, Z: 7, Radius: 15, Height: 78}
	r = Drive(w, def, [3]float32{1100, 100, 7}, 0, DriveInput{Forward: 1}, self, []world.Cylinder{other})
	if r.Pos[0] != 1100 {
		t.Fatalf("collision push = %+v", r)
	}
}
