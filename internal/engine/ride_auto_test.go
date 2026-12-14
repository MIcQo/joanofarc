package engine

import (
	"math"
	"testing"

	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/input"
	"joanofarc/internal/physics"
	"joanofarc/internal/resources"
)

// mountHero links the synthetic hero to actor v as its horse (+0x1E2).
func mountHero(t *testing.T, cb *combatSim, horse int) {
	t.Helper()
	r, ok := cb.ps.mp.ents.Units.Get(cb.ps.recno)
	if !ok {
		t.Fatal("no hero record")
	}
	r.Raw[unitOffMount] = byte(horse)
}

// rideFor runs the mounted hero forward for holdMs, then releases for
// coastMs, in dt frames.
func rideFor(t *testing.T, holdMs, coastMs, dt int) (pos [3]float32, horse *missionActor, stops int) {
	cb, a, v, _ := pathWorld(t)
	ps := cb.ps
	a.act.pos = [3]float32{0, 900, 0} // out of the way
	v.act.pos = ps.pos
	mountHero(t, cb, v.rec)
	for ms := 0; ms < holdMs; ms += dt {
		if !ps.rideLocomote(input.Intent{Forward: 1}, dt) {
			t.Fatal("mounted hero took the foot path")
		}
	}
	for ms := 0; ms < coastMs; ms += dt {
		ps.rideLocomote(input.Intent{}, dt)
	}
	return ps.pos, v.act, ps.ride.Stops
}

// TestRideServoFrameLength: the horse servo gives the same travel at 2 ms
// and 33 ms frames, settles at the gallop speed accel / (0.9 * 9.81) and
// the ridden horse follows the rider.
func TestRideServoFrameLength(t *testing.T) {
	p2, h2, s2 := rideFor(t, 3300, 0, 2)
	p33, h33, _ := rideFor(t, 3300, 0, 33)
	if math.Abs(float64(p2[0]-p33[0])) > 0.5 || math.Abs(float64(p2[1]-p33[1])) > 0.5 {
		t.Fatalf("2 ms %v vs 33 ms %v", p2, p33)
	}
	if h2.pos != p2 || h33.pos != p33 || h2.heading != 0 {
		t.Fatalf("horse did not follow: %v %v", h2.pos, p2)
	}
	if s2 != 0 {
		t.Fatalf("stop skid while held: %d", s2)
	}
	// Gallop steady state 55 / 8.829 = 6.23 m/s: the last second covers
	// about 6.23 * 46.1 = 287 units.
	pa, _, _ := rideFor(t, 2300, 0, 2)
	if d := p2[0] - pa[0]; d < 270 || d > 300 {
		t.Fatalf("last second covered %v units", d)
	}
}

// TestRideStopSkid: releasing a galloping horse runs the stop skid once; the
// horse coasts (no instant stop) and slows on friction.
func TestRideStopSkid(t *testing.T) {
	held, _, _ := rideFor(t, 2000, 0, 33)
	coast, _, stops := rideFor(t, 2000, 1000, 33)
	if stops != 1 {
		t.Fatalf("stop skids %d", stops)
	}
	if d := coast[0] - held[0]; d <= 0 || d > 100 {
		t.Fatalf("coast distance %v", d)
	}
}

// TestRideFootWhenUnmounted: without a mount link the foot path runs.
func TestRideFootWhenUnmounted(t *testing.T) {
	cb, _, _, _ := pathWorld(t)
	if cb.ps.rideLocomote(input.Intent{Forward: 1}, 33) {
		t.Fatal("unmounted hero rode")
	}
}

// autoWorld puts hostile a at (x, y) and the hero in attack action act.
func autoWorld(t *testing.T, x, y float32) (*combatSim, *cunit) {
	cb, a, v, _ := pathWorld(t)
	a.act.pos = [3]float32{x, y, 0}
	v.act.pos = [3]float32{-500, 0, 0}
	return cb, a
}

// TestAutoTargetSnapsOnAttackEntry: entering an attack snaps the heading to
// the hostile in front within 150; the rest of the attack does not re-snap.
func TestAutoTargetSnapsOnAttackEntry(t *testing.T) {
	cb, a := autoWorld(t, 60, 80) // 100 units away, 53.13 deg
	ps := cb.ps
	hero := cb.units[cb.hero]
	ps.autoTarget()
	if ps.auto.Snaps != 0 {
		t.Fatal("snap without an attack")
	}
	hero.action = 0x1C
	ps.autoTarget()
	if ps.auto.target != a.rec || ps.auto.Snaps != 1 || math.Abs(float64(ps.heading)-53.130102) > 1e-3 {
		t.Fatalf("target %d snaps %d heading %v", ps.auto.target, ps.auto.Snaps, ps.heading)
	}
	ps.heading = 0
	ps.autoTarget()
	if ps.auto.Snaps != 1 || ps.heading != 0 {
		t.Fatal("snapped again inside the same attack")
	}
	hero.action = 0
	ps.autoTarget()
	if ps.auto.target != 0 {
		t.Fatal("target kept outside the attack")
	}
}

// TestAutoTargetRules: behind, beyond 150, mounted or option off: no snap;
// the smallest perpendicular distance wins.
func TestAutoTargetRules(t *testing.T) {
	try := func(x, y float32, prep func(cb *combatSim)) (int, float32) {
		cb, _ := autoWorld(t, x, y)
		if prep != nil {
			prep(cb)
		}
		cb.units[cb.hero].action = 0x1C
		cb.ps.autoTarget()
		return cb.ps.auto.Snaps, cb.ps.heading
	}
	if n, _ := try(-60, 10, nil); n != 0 {
		t.Fatal("target behind the hero")
	}
	if n, _ := try(140, 60, nil); n != 0 { // 152 units
		t.Fatal("target beyond 150")
	}
	// 0x433C20 tests ctl+0xC4; a mounted hero has it with the +0x1E2 link.
	if n, _ := try(60, 80, func(cb *combatSim) { mountHero(t, cb, 99); cb.ps.setCtlMounted(true) }); n != 0 {
		t.Fatal("mounted hero picked a target")
	}
	if n, _ := try(60, 80, func(cb *combatSim) { cb.ps.auto.enabled = func() bool { return false } }); n != 0 {
		t.Fatal("option off picked a target")
	}
	// Two hostiles: the one nearer the forward line wins although farther.
	cb, a, v, _ := pathWorld(t)
	a.act.pos = [3]float32{40, 40, 0}
	v.act.pos = [3]float32{120, 10, 0}
	v.nation, a.nation = 1, 1
	cb.units[cb.hero].action = 0x1C
	cb.ps.autoTarget()
	if cb.ps.auto.target != v.rec {
		t.Fatalf("picked %d, want %d", cb.ps.auto.target, v.rec)
	}
}

// TestShotUsesCollisionShape: a unit with a Box3d block is hit by its box
// (heading-oriented), not by the radius; a Cylinder unit by its cylinder.
func TestShotUsesCollisionShape(t *testing.T) {
	cb, _, v, _ := pathWorld(t)
	v.act.pos = [3]float32{100, 0, 0}
	v.act.unit.Raw = map[string]string{"collisiontype": "Box3d", "box3dinfx": "-15", "box3dinfy": "-12", "box3dinfz": "0",
		"box3dsupx": "80", "box3dsupy": "12", "box3dsupz": "70"}
	v.act.heading = 90 // body along +Y
	// A shot along x at y = 60 crosses the turned box; the radius test (15)
	// would miss it.
	if _, ok := cb.shotHitsUnit(v, [3]float32{0, 60, 30}, [3]float32{200, 60, 30}); !ok {
		t.Fatal("box hit missed")
	}
	v.shape = nil
	v.act.heading = 0
	if _, ok := cb.shotHitsUnit(v, [3]float32{0, 60, 30}, [3]float32{200, 60, 30}); ok {
		t.Fatal("box hit beside the body")
	}
	v.shape = nil
	v.act.unit.Raw = map[string]string{"collisiontype": "Cylinder", "cylindercenterz": "40", "cylinderradius": "15", "cylinderheight": "80"}
	if _, ok := cb.shotHitsUnit(v, [3]float32{0, 0, 85}, [3]float32{200, 0, 85}); ok {
		t.Fatal("cylinder hit above its top")
	}
	if tHit, ok := cb.shotHitsUnit(v, [3]float32{0, 0, 40}, [3]float32{200, 0, 40}); !ok || math.Abs(float64(tHit)-85.0/200) > 1e-4 {
		t.Fatalf("cylinder t %v ok %v", tHit, ok)
	}
}

// siegeProj is a lob family row that reaches 150-300 units.
var siegeProj = resources.ProjectileParams{TL: 20000, DL: 20000, M: 1, MXD: 20000, MND: 500, FC: 30000, TR: 100, AV: 2150, GL: 1, ZE: 20}

// runSiegeShot fires a cannon from a (at 50) at a unit behind a closed gate
// in dt frames and reports the gate HP and the structure hits.
func runSiegeShot(t *testing.T, dt int, fam string) (int32, int, int) {
	cb, a, v, _ := pathWorld(t)
	cb.projs = map[string]resources.ProjectileParams{fam: siegeProj}
	a.ranged, a.dex = 100, 4
	switch fam {
	case "CAN":
		a.special = "CANNON"
	case "EXPL":
		a.action = 0x12 // fire arrow launch action (0x507FC0 family 2)
	}
	v.act.pos = [3]float32{300, 0, 0}
	g := structGate(1, 200)
	cb.structs = structure.NewSet()
	cb.structs.Add(g)
	if !cb.shoot(a.rec, v.rec) {
		t.Fatal("shoot refused")
	}
	if len(cb.shots) != 1 || physics.FamilyNames[cb.shots[0].fam] != fam {
		t.Fatalf("family %v", cb.shots)
	}
	for ms := 0; ms < 8000 && len(cb.shots) > 0; ms += dt {
		cb.tick(dt)
	}
	return g.HP, cb.StructHits, cb.ArrowHits
}

// TestSiegeAndFireShotsDamageGate: a cannon ball (0x40) and a fire shot
// (0x2000) hit the closed gate with the shooter's ranged power, at 2 ms and
// 33 ms frames alike.
func TestSiegeAndFireShotsDamageGate(t *testing.T) {
	for _, fam := range []string{"CAN", "EXPL"} {
		hp2, sh2, ah2 := runSiegeShot(t, 2, fam)
		hp33, sh33, ah33 := runSiegeShot(t, 33, fam)
		if hp2 != hp33 || sh2 != sh33 || ah2 != ah33 {
			t.Fatalf("%s: 2 ms (hp %d struct %d unit %d) vs 33 ms (hp %d struct %d unit %d)", fam, hp2, sh2, ah2, hp33, sh33, ah33)
		}
		cb, a, _, _ := pathWorld(t)
		a.ranged, a.dex = 100, 4
		want := int32(math.Trunc(1500 - float64(cb.dc.RangedPower(cb.fighter(a, 0))*0.5))) // once, ftol
		if sh2 != 1 || hp2 != want || ah2 != 0 {
			t.Fatalf("%s: gate hp %d want %d, struct hits %d unit hits %d", fam, hp2, want, sh2, ah2)
		}
	}
}

// TestShotFamily: the 0x507FC0 action switch and the Special fallback.
func TestShotFamily(t *testing.T) {
	cb, a, _, _ := pathWorld(t)
	for act, want := range map[int]int{0xD: physics.FamARW, 0x11: physics.FamPROJ, 0xF: physics.FamEXPL, 0x13: physics.FamCAN, 0x14: physics.FamSTC} {
		a.action = act
		if got := cb.shotFamily(a); got != want {
			t.Fatalf("action %#x: family %d want %d", act, got, want)
		}
	}
	a.action = 0
	for sp, want := range map[string]int{"TREBUCHET": physics.FamSTC, "BOMBARD": physics.FamCAN, "NORMAL": physics.FamARW} {
		a.special = sp
		if got := cb.shotFamily(a); got != want {
			t.Fatalf("%s: family %d want %d", sp, got, want)
		}
	}
}
