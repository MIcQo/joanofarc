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
	if l.Velocity[0] != 0 || !near(float64(l.Velocity[1]), 20, 1e-4) || l.Velocity[2] != 0 {
		t.Fatalf("arrow velocity = %v", l.Velocity)
	}
	pr := NewProjectile("ARW", arw, [3]float32{0, 0, 20}, l)
	pr.Step(100, nil) // FC 200 for 100 ms = 20 m/s; 0.1 s × 20 × 46.1 = 92.2 units
	if !near(float64(pr.Pos[1]), 92.2, 0.01) || pr.Pos[2] != 20 {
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
	// Heading error 90 > 3 degrees: snap and stall (no movement) [C: 0x52DAA0].
	if m.Step(nil) || m.Pos != [3]float32{10, 0, 0} || m.Heading != 90 || !m.Stalled {
		t.Fatalf("tick 3 (snap): %+v", m)
	}
	if m.Step(func(x, y, z float32) (float32, bool) { return 3, true }) || m.Pos != [3]float32{10, 5, 3} || m.Stalled {
		t.Fatalf("tick 3b: %+v", m)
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
	// [C] 0x52DAA0: walk when the path length <= WK_DIST (50, no scale).
	if ChooseGait(50, 50) != Walk || ChooseGait(50.01, 50) != Run || ChooseGait(499, 50) != Run {
		t.Fatal("ChooseGait")
	}
	if l := PathLength3D([][3]float32{{0, 0, 0}, {3, 4, 0}, {3, 4, 12}}); l != 17 {
		t.Fatalf("PathLength3D = %v, want 17 (3-D sum)", l)
	}
	def := resources.UnitDef{WalkSpeed: 3, RunSpeed: 5, ShiftBackSpeed: 1}
	// [C] 0x52DAA0: walk 3 → 3.9 m/s = 179.8 u/s ≈ 5.93 u per 33 ms tick;
	// run 5 → 6.5 m/s = 299.7 u/s ≈ 9.89 u per 33 ms tick.
	if !near(float64(SpeedMS(def, Walk, 1, 1)), 3.9, 1e-5) || !near(float64(SpeedMS(def, Run, 1, 1)), 6.5, 1e-5) {
		t.Fatal("SpeedMS")
	}
	if !near(float64(Speed(def, Walk)), 3.9*46.1*0.033, 1e-4) || !near(float64(Speed(def, Run)), 6.5*46.1*0.033, 1e-4) {
		t.Fatalf("Speed = %v %v", Speed(def, Walk), Speed(def, Run))
	}
	if !near(float64(UnitsPerTick(3.9, 33.333)), 5.994, 0.01) {
		t.Fatal("UnitsPerTick")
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
	run, walk, back := float64(Speed(def, Run)), float64(Speed(def, Walk)), float64(Speed(def, ShiftBack))
	if !near(float64(r.Pos[0]), 1100+run, 1e-3) || r.Pos[1] != 100 || r.Pos[2] != 7 || r.Gait != Run || !r.Moving {
		t.Fatalf("run = %+v", r)
	}
	r = Drive(w, def, r.Pos, 0, DriveInput{Forward: 1, Walk: true}, self, nil)
	if !near(float64(r.Pos[0]), 1100+run+walk, 1e-3) || r.Gait != Walk {
		t.Fatalf("walk = %+v", r)
	}
	r = Drive(w, def, r.Pos, 0, DriveInput{Forward: -1}, self, nil)
	if !near(float64(r.Pos[0]), 1100+run+walk-back, 1e-3) || r.Gait != ShiftBack {
		t.Fatalf("back = %+v", r)
	}
	// Heading 0 (+X): strafe right is −Y.
	r = Drive(w, def, r.Pos, 0, DriveInput{Strafe: 1}, self, nil)
	if !near(float64(r.Pos[1]), 100-float64(Speed(def, ShiftRight)), 1e-3) || r.Gait != ShiftRight {
		t.Fatalf("strafe = %+v", r)
	}
	r = Drive(w, def, r.Pos, 0, DriveInput{TurnDeg: -10}, self, nil)
	if r.Heading != 350 || r.Moving {
		t.Fatalf("turn = %+v", r)
	}
	// Running diagonally into the y = 200 wall slides along the edge at
	// speed*|cos 45| and turns the unit (|cos| > 0.707) [C: 0x6A9570 step 3].
	r = Drive(w, def, [3]float32{1100, 198, 7}, 45, DriveInput{Forward: 1}, self, nil)
	if !r.Blocked || r.Pos[1] != 198 || !near(float64(r.Pos[0]), 1100+run*math.Sqrt(0.5), 1e-3) || !r.SlideTurn || r.SlideHeading != 0 {
		t.Fatalf("slide = %+v", r)
	}
	// Straight into the x = 1400 end: |cos| = 0, so the fan (0.2 rad steps up
	// to 90 degrees) finds +1.41 rad, mostly along the wall [C: step 4].
	r = Drive(w, def, [3]float32{1398, 100, 7}, 0, DriveInput{Forward: 1}, self, nil)
	if !r.Blocked || r.SlideTurn || r.Pos[0] > 1400 || !near(float64(r.Pos[1]), 100+run*math.Sin(1.41), 1e-3) {
		t.Fatalf("wall = %+v", r)
	}
	// Another unit right ahead pushes back out of its cylinder.
	other := world.Cylinder{X: 1130, Y: 100, Z: 7, Radius: 15, Height: 78}
	r = Drive(w, def, [3]float32{1100, 100, 7}, 0, DriveInput{Forward: 1}, self, []world.Cylinder{other})
	if r.Pos[0] != 1100 {
		t.Fatalf("collision push = %+v", r)
	}
}

func TestDexFactorAndAIMove(t *testing.T) {
	// MINDEXS 30, MAXDEXS 200 (shipped): 1 + (min(dex,200) − 30)/170.
	if DexSpeedFactor(30, 30, 200) != 1 || DexSpeedFactor(10, 30, 200) != 1 {
		t.Fatal("no bonus at or below MINDEXS")
	}
	if !near(float64(DexSpeedFactor(115, 30, 200)), 1.5, 1e-6) || DexSpeedFactor(999, 30, 200) != 2 {
		t.Fatal("dex factor")
	}
	def := resources.UnitDef{WalkSpeed: 3, ShiftLeftSpeed: 2}
	// walk 3 × dex 1.5 × AI_MOVE 1.2 × 1.3
	if got := SpeedMS(def, Walk, 1.5, 1.2); !near(float64(got), 3*1.5*1.2*1.3, 1e-5) {
		t.Fatalf("SpeedMS = %v", got)
	}
	// shift gaits skip the dexterity bonus.
	if got := SpeedMS(def, ShiftLeft, 1.5, 1); !near(float64(got), 2*1.3, 1e-5) {
		t.Fatalf("shift SpeedMS = %v", got)
	}
}

func TestArrivalClamp(t *testing.T) {
	// 3.9 m/s over a 33 ms tick covers 0.1287 m = 5.93 u. A waypoint 4 u away
	// is reached in one tick at a lowered speed; 50 u away keeps full speed.
	if got := ArrivalSpeed(3.9, 4, 33); !near(float64(got), 4/46.1*1000/33, 1e-5) {
		t.Fatalf("clamped = %v", got)
	}
	if got := ArrivalSpeed(3.9, 50, 33); got != 3.9 {
		t.Fatalf("unclamped = %v", got)
	}
	// Mover: lands exactly on a waypoint within one tick and does not chain.
	m := &Mover{Speed: 6}
	m.Follow([][3]float32{{0, 0, 0}, {4, 0, 0}, {4, 100, 0}})
	if m.Step(nil) || m.Pos != [3]float32{4, 0, 0} {
		t.Fatalf("tick 1 = %+v", m)
	}
	if m.Step(nil) || m.Pos != [3]float32{4, 0, 0} || !m.Stalled {
		t.Fatalf("tick 2 (turn snap) = %+v", m)
	}
	if m.Step(nil) || m.Pos != [3]float32{4, 6, 0} {
		t.Fatalf("tick 3 = %+v", m)
	}
}

func TestElevationFloorsAndTimers(t *testing.T) {
	want := map[string]float32{"ARW": 0, "PROJ": 0.25, "EXPL": 0.25, "STM": 0.1, "STC": 0.1, "CAN": 0.1}
	for k, v := range want {
		if ElevationFloor[k] != v {
			t.Errorf("floor %s = %v, want %v", k, ElevationFloor[k], v)
		}
	}
	// JUMPMAXD 100: tap 5000, half hold 7500, ≥ max 10000.
	if JumpImpulse(0, 100) != 5000 || JumpImpulse(50, 100) != 7500 || JumpImpulse(500, 100) != 10000 {
		t.Fatal("JumpImpulse")
	}
	// CLB_IDLE 20 ms.
	if ClbIdleReady(119, 100, 20) || !ClbIdleReady(120, 100, 20) || ClbIdleExpired(120, 100, 20) || !ClbIdleExpired(121, 100, 20) {
		t.Fatal("CLB_IDLE window")
	}
	// LD_FM_DT 160000 is squared: 400 units apart is the boundary.
	if !WithinFormation(300, 100, 160000) || WithinFormation(400, 0, 160000) {
		t.Fatal("LD_FM_DT squared")
	}
	if FellTimerMs(2500, func(int) int { return 0 }) != 500 || FellTimerMs(2500, func(n int) int { return n - 1 }) != 2999 {
		t.Fatal("FELL_DUR/5 + rand(FELL_DUR)")
	}
}

func TestGroundAndKnockSlot(t *testing.T) {
	if GroundEpsilon != 0.0015 || GravityAccel != -9.81 {
		t.Fatal("constants")
	}
	if n := GroundNormal([3]float32{0.7, 0, 0.7}); n != [3]float32{0, 0, 1} {
		t.Fatalf("normal %v", n)
	}
	if n := GroundNormal([3]float32{0, 0, -1}); n != [3]float32{0, 0, -1} {
		t.Fatalf("down normal %v", n)
	}
	z, vz, on := GroundSnap(1, -5, 2)
	if z != 2 || vz != 0 || !on {
		t.Fatal("hard snap up")
	}
	if _, _, on := GroundSnap(2.001, 0, 2); !on {
		t.Fatal("within 0.0015")
	}
	if _, _, on := GroundSnap(2.002, 0, 2); on {
		t.Fatal("airborne")
	}
	b := Body{Z: 5}
	b.Step(0, 1, 0.1)
	if b.OnGround || !near(float64(b.VZ), -0.981, 1e-5) {
		t.Fatalf("fall %+v", b)
	}
	for i := 0; i < 200 && !b.OnGround; i++ {
		b.Step(0, 1, 0.1)
	}
	if !b.OnGround || b.Z != 0 || b.VZ != 0 {
		t.Fatalf("land %+v", b)
	}
	k := NewKnockSlot([2]float32{3, 0}, 100)
	if v := k.Step([2]float32{}, 60); v != [2]float32{3, 0} || !k.Active() {
		t.Fatal("knock")
	}
	k.Step([2]float32{}, 60)
	if k.Active() || k.Step([2]float32{1, 1}, 33) != [2]float32{1, 1} {
		t.Fatal("knock expiry")
	}
	if h, s := SnapTurn(10, 12.9); s || h != 10 {
		t.Fatal("within 3 deg")
	}
	if h, s := SnapTurn(10, 13.1); !s || h != 13.1 {
		t.Fatal("snap")
	}
	if PathSnapDeg != 3 || HeroCameraTurnDeg != 30 || HeroTurnAngDeg != 6 {
		t.Fatal("turn consts")
	}
	if got := ForceVelocity([3]float32{20, 0, 0}, 1, 100); !near(float64(got[0]), 2, 1e-6) {
		t.Fatal(got)
	}
	if !CanHitUnit(false, true, 1, 0, 50, 0, 78) || CanHitUnit(false, true, 1, 0, 90, 0, 78) || CanHitUnit(false, true, 1, 0x40, 50, 0, 78) || CanHitUnit(true, true, 1, 0, 50, 0, 78) {
		t.Fatal("hit gate")
	}
}
