package physics

import (
	"math"
	"testing"

	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

// ---- 16. body turner 0x4F2190 ---------------------------------------------

func TestTurnRateForShape(t *testing.T) {
	for shape, want := range map[int]float32{0: 20, 1: 20, 2: 20, 3: 20, 4: 1, 5: 2, 6: 5, 7: 20, 8: 1, 9: 1, 10: 1, 11: 1, 12: 20, 13: 1} {
		if got := TurnRateForShape(shape); got != want {
			t.Errorf("shape %d: %v, want %v", shape, got, want)
		}
	}
	if TurnCap(1) != 25 || TurnCap(2) != 90 || TurnCap(4) != 90 {
		t.Fatal("TurnCap")
	}
}

func TestBodyTurn(t *testing.T) {
	// 33 ms at rate 20: 20 degrees toward the desired heading.
	if b, turning := BodyTurn(0, 90, 33, 20, 25); b != 20 || !turning {
		t.Fatalf("step = %v %v", b, turning)
	}
	// The shorter way across 0, wrapping to [0, 360).
	if b, _ := BodyTurn(10, 350, 33, 20, 25); b != 350 {
		t.Fatalf("across 0 = %v", b)
	}
	if b, _ := BodyTurn(350, 10, 33, 5, 25); b != 355 {
		t.Fatalf("forward across 0 = %v", b)
	}
	// A step that closes the gap exactly still reports turning (step <=
	// remaining); one beyond it does not.
	if b, turning := BodyTurn(0, 20, 33, 20, 25); b != 20 || !turning {
		t.Fatalf("exact = %v %v", b, turning)
	}
	if b, turning := BodyTurn(0, 19, 33, 20, 25); b != 19 || turning {
		t.Fatalf("overshoot = %v %v", b, turning)
	}
	// Cap: a 100 ms frame at rate 20 is 60.6 degrees, capped to 25 near the
	// hero (class < 2) and 90 further away.
	if b, _ := BodyTurn(0, 120, 100, 20, TurnCap(1)); b != 25 {
		t.Fatalf("cap 25 = %v", b)
	}
	if b, _ := BodyTurn(0, 120, 100, 20, TurnCap(3)); math.Abs(float64(b)-60.606) > 1e-2 {
		t.Fatalf("cap 90 = %v", b)
	}
	if _, turning := BodyTurn(30, 30, 33, 20, 25); turning {
		t.Fatal("no difference must not turn")
	}
}

// The AI mover snaps the desired heading (one stalled call), then stalls while
// the body turns, then walks.
func TestMoverShapeTurnStall(t *testing.T) {
	m := &Mover{Speed: 5, ShapeRate: TurnRateForShape(6), TurnCapDeg: TurnCap(1), StallWhileTurning: true}
	m.Follow([][3]float32{{0, 0, 0}, {0, 100, 0}})
	m.Step(nil) // desired 0 -> 90: snap, no move
	if !m.Stalled || m.Desired != 90 || m.Heading != 0 || m.Pos != ([3]float32{}) {
		t.Fatalf("snap: %+v", m)
	}
	// 90 degrees at 5 per tick: 18 turning calls, the 18th closes the gap
	// exactly and still stalls (step <= remaining); the 19th walks.
	n := 0
	for m.Step(nil); m.Stalled; m.Step(nil) {
		n++
		if m.Pos != ([3]float32{}) {
			t.Fatalf("moved while turning: %+v", m)
		}
	}
	if n != 18 || m.Heading != 90 || m.Pos[1] != 5 {
		t.Fatalf("turn ticks %d, %+v", n, m)
	}
	// Without the AI stall the unit walks while the body turns.
	h := &Mover{Speed: 5, ShapeRate: 5, Desired: 90}
	h.Follow([][3]float32{{0, 0, 0}, {0, 100, 0}})
	h.Desired = 90
	h.Step(nil)
	if h.Stalled || h.Pos[1] != 5 || h.Heading != 5 {
		t.Fatalf("player mover: %+v", h)
	}
}

func TestMoverShapeTurnFrameRateIndependent(t *testing.T) {
	run := func(dt int) (turnDoneMs int, pos [3]float32) {
		m := &Mover{Speed: 6, ShapeRate: 20, TurnCapDeg: TurnCap(1), StallWhileTurning: true, Heading: 0}
		m.Follow([][3]float32{{0, 0, 0}, {0, 300, 0}})
		turnDoneMs = -1
		for el := 0; el < dtTestMs; el += dt {
			m.StepDT(nil, dt)
			if turnDoneMs < 0 && m.Heading == 90 {
				turnDoneMs = el + dt
			}
		}
		return turnDoneMs, m.Pos
	}
	a, pa := run(33)
	b, pb := run(2)
	// The desired-heading snap costs one call at either frame time; the turn
	// itself (90 degrees at 20 per 33 ms = 148.5 ms) ends within a frame.
	if math.Abs(float64(a-33)-float64(b-2)) > 33 {
		t.Fatalf("turn done at %d ms (33 ms frames) vs %d ms (2 ms frames)", a, b)
	}
	if math.Abs(float64(pa[1]-pb[1])) > 7 {
		t.Fatalf("distance %v vs %v", pa, pb)
	}
}

// ---- 18. waypoint radius table ----------------------------------------------

func TestReachRadii(t *testing.T) {
	cases := []struct {
		m       bool
		class   int
		task15  bool
		mid, la float32
	}{
		{false, 1, false, 15, 15},
		{false, 2, false, 75, 30},
		{true, 1, false, 75, 30},
		{true, 3, false, 150, 30},
		{true, 3, true, 150, 15},
		{false, 2, true, 75, 15},
	}
	for _, c := range cases {
		mid, last := ReachRadii(ReachDT, c.m, c.class, c.task15)
		if mid != c.mid || last != c.la {
			t.Errorf("%+v: %v %v", c, mid, last)
		}
	}
}

func TestMoverReachRadiiPassNodes(t *testing.T) {
	mid, last := ReachRadii(ReachDT, true, 3, false) // 150 / 30
	m := &Mover{Pos: [3]float32{0, 0, 0}, Speed: 10, ReachMid: mid, ReachLast: last}
	// Nodes at 100 and 140 are within 150: both pass in the first call; the
	// unit walks toward the node at 400 without landing on the others.
	m.Follow([][3]float32{{0, 0, 0}, {100, 0, 0}, {140, 0, 0}, {400, 0, 0}, {400, 400, 0}})
	m.Step(nil)
	if len(m.Remaining()) != 2 || m.Pos[0] != 10 {
		t.Fatalf("pass: %+v rem %v", m.Pos, m.Remaining())
	}
	// The last node ends the route at 30 units (planar, dist2 <= 900).
	m = &Mover{Pos: [3]float32{0, 0, 50}, Speed: 10, ReachMid: 15, ReachLast: 30}
	m.Follow([][3]float32{{0, 0, 0}, {0, 30, 0}})
	if !m.Step(nil) || m.Pos[1] != 0 {
		t.Fatalf("last radius: %+v", m)
	}
	m = &Mover{Pos: [3]float32{0, 0, 0}, Speed: 10, ReachMid: 15, ReachLast: 30}
	m.Follow([][3]float32{{0, 0, 0}, {0, 30.01, 0}})
	if m.Step(nil) {
		t.Fatal("30.01 is outside the last radius")
	}
	// ReachLast 0 with mid radii: the last node needs the exact landing.
	m = &Mover{Pos: [3]float32{0, 0, 0}, Speed: 10, ReachMid: 75}
	m.Follow([][3]float32{{0, 0, 0}, {50, 0, 0}, {50, 15, 0}})
	n := 0
	for !m.Step(nil) {
		n++
	}
	if m.Pos != [3]float32{50, 15, 0} {
		t.Fatalf("exact last landing: %v after %d", m.Pos, n)
	}
}

// ---- 17. blocked-path detour ------------------------------------------------

type seqRNG struct {
	vals []int
	args []int
}

func (s *seqRNG) rand(n int) int {
	s.args = append(s.args, n)
	v := s.vals[0]
	s.vals = s.vals[1:]
	return v
}

func TestDetourBlockAndCountdown(t *testing.T) {
	d := NewDetour(5)
	now := 0
	// Blocked for more than 500 ms triggers one wait decrement.
	fired := 0
	for i := 0; i < 20; i++ {
		now += 33
		if d.Observe(true, now, 33) {
			fired++
			if now != 33+16*33 { // stamp at 33, fires at the first tick > 533
				t.Fatalf("fired at %d", now)
			}
		}
	}
	if fired != 1 || !d.Waiting() || d.Wait != 4 {
		t.Fatalf("observe: fired %d %+v", fired, d)
	}
	// Unblocking resets the counter.
	e := NewDetour(5)
	for i := 0; i < 30; i++ {
		if e.Observe(i%2 == 0, i*33, 33) {
			t.Fatal("alternating contact must not trigger")
		}
	}
	// Countdown: 4 -> below 1 after 4 ticks (3.0, 2.0, 1.0, 0.0).
	n := 0
	for {
		n++
		exp, det := d.Countdown(33, 5, 30)
		if exp {
			if !det || n != 4 || d.WaitInit != 6 || d.Wait != 6 || d.Waiting() {
				t.Fatalf("expiry n=%d det=%v %+v", n, det, d)
			}
			break
		}
	}
	// With a detour tried and no path clear, the next expiry does not detour.
	d.Tried = true
	d.Wait = 0.5
	if exp, det := d.Countdown(33, 5, 30); !exp || det || d.WaitInit != 7 {
		t.Fatalf("tried: %v %v %+v", exp, det, d)
	}
	// waitInit wraps to INIT_W_C at MAX_W_C.
	d.WaitInit, d.Wait = 29, 0.5
	d.Countdown(33, 5, 30)
	if d.WaitInit != 5 || d.Wait != 5 {
		t.Fatalf("wrap: %+v", d)
	}
	d.Wait = 2
	d.MoveRequested()
	if d.Wait != 5 {
		t.Fatal("0x505DD0 resets wait = waitInit")
	}
}

func TestDetourCountdownFrameRateIndependent(t *testing.T) {
	run := func(dt int) int {
		d := NewDetour(10)
		d.Wait = 9
		for el := dt; el < 2000; el += dt {
			if exp, _ := d.Countdown(dt, 10, 30); exp {
				return el
			}
		}
		return -1
	}
	a, b := run(33), run(2)
	if a < 0 || b < 0 || math.Abs(float64(a-b)) > 33 {
		t.Fatalf("expiry %d ms vs %d ms", a, b)
	}
}

func TestDetourPlan(t *testing.T) {
	// Body heading 30 is 30 degrees counter-clockwise of travel 0 (< 180):
	// the side-step is negated, heading 0 - (90 + 10) = -100.
	r := &seqRNG{vals: []int{10, 30, 50}}
	d := NewDetour(5)
	p := d.Plan(r.rand, [3]float32{100, 100, 7}, 0, 30)
	if len(r.args) != 3 || r.args[0] != 25 || r.args[1] != 100 || r.args[2] != 100 {
		t.Fatalf("rng order %v", r.args)
	}
	rad := -100 * math.Pi / 180
	if !near(float64(p.Target[0]), 100+math.Cos(rad)*50, 1e-3) || !near(float64(p.Target[1]), 100+math.Sin(rad)*70, 1e-3) || p.Target[2] != 7 {
		t.Fatalf("target %v", p.Target)
	}
	if p.SideDeg != 260 || !d.Tried || d.Phase != 1 {
		t.Fatalf("plan %+v %+v", p, d)
	}
	// Body on the other side (rel 330 >= 180): +side; the phase wraps to 0.
	r = &seqRNG{vals: []int{0, 0, 0}}
	p = d.Plan(r.rand, [3]float32{}, 0, 330)
	if p.SideDeg != 90 || d.Phase != 0 {
		t.Fatalf("plan 2 %+v %+v", p, d)
	}
	// Phases 2 and 3 use rand(45) around travel -+ 90.
	d.Phase = 2
	r = &seqRNG{vals: []int{5, 0, 0}}
	if p = d.Plan(r.rand, [3]float32{}, 180, 0); p.SideDeg != 85 || r.args[0] != 45 {
		t.Fatalf("phase 2 %+v %v", p, r.args)
	}
	d.Phase = 3
	r = &seqRNG{vals: []int{5, 0, 0}}
	if p = d.Plan(r.rand, [3]float32{}, 180, 0); p.SideDeg != 275 {
		t.Fatalf("phase 3 %+v", p)
	}
	// Second leg along the travel heading, two draws.
	r = &seqRNG{vals: []int{0, 80}}
	if g := SecondLeg(r.rand, [3]float32{10, 10, 3}, 90); !near(float64(g[0]), 10, 1e-4) || !near(float64(g[1]), 110, 1e-4) || g[2] != 3 {
		t.Fatalf("second leg %v", g)
	}
	if rr, k := SecondLegRadius(30, false, 0); rr != 30 || k != -1 {
		t.Fatal("BODY_R radius")
	}
	if rr, k := SecondLegRadius(30, true, 0); rr != 180 || k != 0.5 {
		t.Fatal("engine default radius")
	}
	if rr, _ := SecondLegRadius(30, true, 100); rr != 300 {
		t.Fatal("engine extent radius")
	}
}

// ---- 19. wall slide ----------------------------------------------------------

func TestWallSlideFrameRateIndependent(t *testing.T) {
	w := oneStage()
	def := resources.UnitDef{RunSpeed: 2}
	self := world.Cylinder{Radius: 15, Height: 78}
	run := func(dt int) [3]float32 {
		p := [3]float32{1050, 198, 7}
		for el := 0; el < dtTestMs; el += dt {
			p = DriveDT(w, def, p, 30, DriveInput{Forward: 1}, self, nil, dt).Pos
		}
		return p
	}
	a, b := run(33), run(2)
	// Sliding along y = 200 at speed * cos 30 (no turn: |cos| > 0.707 only
	// steers the caller's desired heading).
	// The unit first walks up to the edge (y <= 200), then slides.
	want := 1050 + float64(Speed(def, Run))*60*math.Cos(math.Pi/6)
	if !near(float64(a[0]), want, 0.5) || !near(float64(b[0]), want, 0.5) || a[1] > 200 || b[1] > 200 {
		t.Fatalf("slide 33 ms %v, 2 ms %v, want x %.2f", a, b, want)
	}
}

func TestWallSlideShallowAngleNoTurn(t *testing.T) {
	w := oneStage()
	self := world.Cylinder{Radius: 15, Height: 78}
	// 60 degrees off the wall: |cos| = 0.5 <= 0.707, slides without turning.
	rad := 60 * math.Pi / 180
	r := Displace(w, [3]float32{1100, 198, 7}, [2]float32{float32(10 * math.Cos(rad)), float32(10 * math.Sin(rad))}, self, nil)
	if !r.Blocked || r.SlideTurn || r.Pos[1] != 198 || !near(float64(r.Pos[0]), 1105, 1e-3) {
		t.Fatalf("shallow slide %+v", r)
	}
}

// ---- 45. horse ---------------------------------------------------------------

func TestHorseServoSteadySpeed(t *testing.T) {
	up := [3]float32{0, 0, 1}
	run := func(dtMs int, capMS, accel float32) [3]float32 {
		var v [3]float32
		for el := 0; el < 1980; el += dtMs {
			v, _ = HorseServo(v, [2]float32{1, 0}, capMS, accel, float32(dtMs)/1000, up)
		}
		return v
	}
	for _, c := range []struct{ cap, acc, want float32 }{{HorseWalkCap, HorseWalkAccel, 4.53}, {HorseGallopCap, HorseGallopAccel, 6.23}} {
		a, b := run(33, c.cap, c.acc), run(2, c.cap, c.acc)
		if !near(float64(a[0]), float64(c.want), 0.05) || !near(float64(b[0]), float64(c.want), 0.05) {
			t.Fatalf("steady %v: 33 ms %v, 2 ms %v", c.want, a, b)
		}
		if a[1] != 0 || math.Abs(float64(a[2])) > 1e-5 {
			t.Fatalf("drift %v", a)
		}
	}
	// The velocity is re-aimed with its magnitude kept: a sideways horse
	// turned to +y keeps 3 m/s and accelerates along y.
	v, _ := HorseServo([3]float32{3, 0, 0}, [2]float32{0, 1}, 5, 40, 0.001, up)
	if math.Abs(float64(v[0])) > 1e-5 || v[1] <= 2.9 {
		t.Fatalf("re-aim %v", v)
	}
	// At or above the cap there is no push: friction only.
	v, _ = HorseServo([3]float32{6, 0, 0}, [2]float32{1, 0}, 5, 40, 0.01, up)
	if v[0] >= 6 {
		t.Fatalf("above cap %v", v)
	}
	// Steep ground (n.z <= 0.9): no servo push, only gravity and friction.
	steep := [3]float32{0.5, 0, 0.866}
	v, _ = HorseServo([3]float32{}, [2]float32{1, 0}, 5, 40, 0.01, steep)
	if g, _ := HorseServo([3]float32{}, [2]float32{1, 0}, 5, 0, 0.01, steep); v != g {
		t.Fatalf("steep ground pushed %v vs %v", v, g)
	}
}

func TestHorseStop(t *testing.T) {
	draws := 0
	r := func(v float32) func() float32 { return func() float32 { draws++; return v } }
	res, ok := HorseStop(0x0A, 0.3, r(0.9))
	if !ok || res != (HorseStopResult{0x43, 1, true}) {
		t.Fatalf("walk %+v", res)
	}
	if res, _ = HorseStop(0x10, 0.3, r(0.1)); !res.ClearVelocity {
		t.Fatal("back stops at once")
	}
	if res, _ = HorseStop(0x0B, 0.3, r(0.31)); res != (HorseStopResult{0x47, 0x3F, false}) {
		t.Fatalf("skid A %+v", res)
	}
	if res, _ = HorseStop(0x09, 0.3, r(0.3)); res != (HorseStopResult{0x48, 0x3E, false}) {
		t.Fatalf("skid B %+v", res)
	}
	if _, ok = HorseStop(0x01, 0.3, r(0.5)); ok {
		t.Fatal("idle mount: nothing")
	}
	if draws != 5 {
		t.Fatalf("the draw comes before the action test: %d", draws)
	}
}

func TestHorseFollowsRider(t *testing.T) {
	sh, rev, ok := FollowRider(120, 100, 0x0A, func(float32) bool { return true })
	if !ok || rev || sh != 120 {
		t.Fatalf("follow %v %v %v", sh, rev, ok)
	}
	sh, rev, _ = FollowRider(120, 100, 0x0A, func(float32) bool { return false })
	if !rev || sh != 100 {
		t.Fatalf("refused %v %v", sh, rev)
	}
	if _, _, ok = FollowRider(120, 100, 0x50, nil); ok {
		t.Fatal("actions 0x4F..0x52 skip the link")
	}
	selfTurned := false
	if SetRiderHeading(10, 0, func(float32) bool { return false }, func(float32) bool { selfTurned = true; return true }) || selfTurned {
		t.Fatal("a refused mount rotation refuses the rider")
	}
	if !SetRiderHeading(10, 0x4F, func(float32) bool { return false }, func(float32) bool { return true }) {
		t.Fatal("action 0x4F does not rotate the mount")
	}
}

func TestMountAllowed(t *testing.T) {
	if !MountAllowed(false, 2, 1, 0) || MountAllowed(false, 2, 0, 1) || !MountAllowed(false, 3, 0, 1) || MountAllowed(false, 3, 1, 0) {
		t.Fatal("kind gate")
	}
	if MountAllowed(true, 2, 1, 1) || MountAllowed(false, 0, 1, 1) {
		t.Fatal("hidden / other kinds")
	}
}
