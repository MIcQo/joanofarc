package engine

import (
	"math"
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/physics"
	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

// losRig is a shooter (rec 1) and a target (rec 2) on a stage whose PFD
// height grid is 8 x 8 cells of 64 units, all 0 except the vertex column x =
// col (every row) at height h.
func losRig(col int, h int32, from, to [3]float32) *aiRuntime {
	g := &resources.PFDGrid{Cols: 9, Rows: 9, CellW: 64, CellH: 64, Values: make([]int32, 81)}
	for y := 0; y < 9; y++ {
		g.Values[y*9+col] = h
	}
	stage := &world.Stage{Size: [2]float32{512, 512}, Nav: &world.NavMesh{Grid: g}}
	rt := &aiRuntime{ents: map[int]*aiEnt{
		1: {rec: 1, act: &missionActor{recno: 1, pos: from}},
		2: {rec: 2, act: &missionActor{recno: 2, pos: to}},
	}}
	rt.ps = &playSession{mp: &missionPreview{stage: stage}}
	return rt
}

// 0x5130A0: the ray from the shooter's feet + 50 samples the grid every
// (t - u) / n with n = trunc(len / 64); a vertex strictly above the ray
// blocks, the int16 read drops the high half, a sample beyond the grid ends
// the walk, n == 0 and no grid are clear, a target without a record is
// blocked.
func TestTerrainBlockedGridLOS(t *testing.T) {
	from, to := [3]float32{10, 10, 0}, [3]float32{300, 10, 0} // n = 4: x 10, 82.5, 155, 227.5
	if !losRig(3, 100, from, to).TerrainBlocked(1, 2) {
		t.Fatal("ridge 100 at cell 3 does not block the z 50 ray")
	}
	if losRig(3, 50, from, to).TerrainBlocked(1, 2) {
		t.Fatal("ridge equal to the ray height blocks (test is strict >)")
	}
	if losRig(3, 0x10000+30, from, to).TerrainBlocked(1, 2) {
		t.Fatal("grid value not read as int16")
	}
	if losRig(4, 100, from, to).TerrainBlocked(1, 2) {
		t.Fatal("cell 4 is past the last sample (the ray stops before the target)")
	}
	// The ray climbs with the target: z = 50 + i * 100 / 4 at sample i; cell
	// 3 is sample 3 at z 125.
	up := [3]float32{300, 10, 100}
	if !losRig(3, 126, from, up).TerrainBlocked(1, 2) || losRig(3, 125, from, up).TerrainBlocked(1, 2) {
		t.Fatal("ray height does not follow the target z")
	}
	// Walking off the grid (cell index > W = 8) ends the walk unblocked even
	// with a ridge on the far side of the target.
	if losRig(8, 1000, [3]float32{10, 10, 0}, [3]float32{1200, 10, 0}).TerrainBlocked(1, 2) == false {
		// cell 8 is a valid vertex (index == W) and lies on the ray
		t.Fatal("index == W must still be read")
	}
	rt := losRig(3, 1000, [3]float32{-200, 10, 0}, [3]float32{300, 10, 0})
	if rt.TerrainBlocked(1, 2) {
		t.Fatal("a sample at a negative cell must end the walk")
	}
	if losRig(0, 1000, from, [3]float32{60, 10, 0}).TerrainBlocked(1, 2) {
		t.Fatal("n == 0 (closer than 64) must be clear")
	}
	if !losRig(3, 0, from, to).TerrainBlocked(1, 9) {
		t.Fatal("a target without a record must be blocked (0x428B70)")
	}
	noGrid := losRig(3, 100, from, to)
	noGrid.ps.mp.stage.Nav = nil
	if noGrid.TerrainBlocked(1, 2) {
		t.Fatal("no PFD: 0x5600C0 gives 0, no walk")
	}
}

// projRig: the synthetic rig with AI entities for the hero, a (nation 1) and
// v (nation 2, hostile to a).
func projRig(t *testing.T) (*aiRuntime, *combatSim, *cunit, *cunit) {
	cb, a, v := synthetic(t)
	rt := &aiRuntime{ps: cb.ps, cb: cb, hero: cb.hero, ents: map[int]*aiEnt{}}
	for rec, cu := range cb.units {
		rt.ents[rec] = &aiEnt{rec: rec, act: cu.act, nation: cu.nation}
	}
	return rt, cb, a, v
}

func shotAt(cb *combatSim, shooter int, p [3]float32) *shot {
	sh := &shot{pr: &physics.Projectile{Pos: p}, shooter: shooter}
	cb.addShot(sh)
	return sh
}

// 0x467C30("E", r): nearest flight item within r of a hostile live shooter,
// only the target's when the unit has one; ties keep the highest slot; the
// slots are reused LIFO (0x5857A0). RotationToProjectile turns toward it.
func TestNearestHostileProjectile(t *testing.T) {
	rt, cb, a, v := projRig(t)
	u := a.rec // at (50, 0, 0)
	if got := rt.NearestHostileProjectile(u, 100); got != 0 {
		t.Fatalf("no shots: %d", got)
	}
	far := shotAt(cb, v.rec, [3]float32{50, 30, 0})  // recno 1, d2 900
	near := shotAt(cb, v.rec, [3]float32{50, 0, 20}) // recno 2, d2 400
	if far.recno != 1 || near.recno != 2 {
		t.Fatalf("slots %d %d", far.recno, near.recno)
	}
	if got := rt.NearestHostileProjectile(u, 100); got != 2 {
		t.Fatalf("nearest: %d, want 2", got)
	}
	if got := rt.NearestHostileProjectile(u, 25); got != 2 {
		t.Fatalf("r 25 (d2 400 <= 625): %d", got)
	}
	if got := rt.NearestHostileProjectile(u, 19); got != 0 {
		t.Fatalf("out of range: %d", got)
	}
	// Tie: a third shot at d2 400 takes slot 3, the highest recno wins.
	tie := shotAt(cb, v.rec, [3]float32{50, -20, 0})
	if got := rt.NearestHostileProjectile(u, 100); got != int(tie.recno) {
		t.Fatalf("tie: %d, want %d", got, tie.recno)
	}
	// RotationToProjectile: heading 0 (+X), the item at +Y is 90 degrees.
	if r := rt.RotationToProjectile(u, int(tie.recno)); r != -90 {
		t.Fatalf("turn to (50,-20): %d, want -90", r)
	}
	if r := rt.RotationToProjectile(u, 99); r != 0 {
		t.Fatalf("gone shot turn %d", r)
	}
	// LIFO reuse: one 0x4913C0 pass frees 3 then 2 (descending), so the
	// next shot pops slot 2, the one after it slot 3.
	cb.dropShots(func(s *shot) bool { return s == near || s == tie })
	if s := shotAt(cb, v.rec, [3]float32{50, 5, 0}); s.recno != 2 {
		t.Fatalf("reuse: slot %d, want 2", s.recno)
	}
	if s := shotAt(cb, v.rec, [3]float32{50, 6, 0}); s.recno != 3 {
		t.Fatalf("reuse: slot %d, want 3", s.recno)
	}
	// All three die in one pass: the next shot takes slot 1, then 2, then a
	// new slot 4 after 3.
	cb.dropShots(func(*shot) bool { return true })
	for _, want := range []int32{1, 2, 3, 4} {
		if s := shotAt(cb, v.rec, [3]float32{0, 0, 0}); s.recno != want {
			t.Fatalf("after a full drop: slot %d, want %d", s.recno, want)
		}
	}
	cb.dropShots(func(*shot) bool { return true })

	// Friendly shooter (a's own nation) is not 'E'.
	ally := shotAt(cb, a.rec, [3]float32{50, 1, 0})
	if got := rt.NearestHostileProjectile(u, 100); got != 0 {
		t.Fatalf("own shot counted: %d", got)
	}
	cb.dropShots(func(s *shot) bool { return s == ally })

	// With a target only the target's shots count.
	vs := shotAt(cb, v.rec, [3]float32{50, 10, 0})
	hs := shotAt(cb, cb.hero, [3]float32{50, 5, 0}) // hero: nation 2, hostile
	if got := rt.NearestHostileProjectile(u, 100); got != int(hs.recno) {
		t.Fatalf("no target: %d, want the hero's %d", got, hs.recno)
	}
	rt.SetTarget(u, v.rec)
	if got := rt.NearestHostileProjectile(u, 100); got != int(vs.recno) {
		t.Fatalf("target v: %d, want %d", got, vs.recno)
	}
	rt.SetTarget(u, 0)
	// A dead shooter is skipped unless it is the main character.
	cb.units[cb.hero].hp = 0
	if got := rt.NearestHostileProjectile(u, 100); got != int(hs.recno) {
		t.Fatalf("dead main character skipped: %d", got)
	}
	cb.units[cb.hero].hp = 50
	v.hp = 0
	cb.dropShots(func(s *shot) bool { return s == hs })
	if got := rt.NearestHostileProjectile(u, 100); got != 0 {
		t.Fatalf("dead shooter counted: %d", got)
	}
	v.hp = 50
	// A shooter without a unit record (0x428B70) is skipped.
	delete(rt.ents, v.rec)
	if got := rt.NearestHostileProjectile(u, 100); got != 0 {
		t.Fatalf("gone shooter counted: %d", got)
	}
}

// The special general's idle body turns toward the flight item and blocks
// (0x538C90 l.99-108) through the live runtime: no enemy within range(1) /
// range(2) (class 1: 800 / 1600), v's arrow 40 units to the left.
func TestIdleSGTurnsTowardProjectile(t *testing.T) {
	rt, cb, a, v := projRig(t)
	u := a.rec
	rt.ents[u].class = 1
	cb.ps.pos = [3]float32{-5000, 0, 0}
	v.act.pos = [3]float32{9000, 9000, 0}
	shotAt(cb, v.rec, [3]float32{50, 40, 0})
	ai.Dispatch(rt, ai.AISpecialGeneral, u)
	var turned, blocked bool
	for _, o := range rt.Queue(u).Orders() {
		turned = turned || (o.ID == ai.OrderTurn && o.P[0] == 90 && o.Prio == 1)
		blocked = blocked || (o.ID == ai.OrderBlock && o.Prio == 1)
	}
	if !turned || !blocked {
		t.Fatalf("orders %+v: want TURN 90 and BLOCK, prio 1", rt.Queue(u).Orders())
	}
	// Out of range(2): no defence.
	rt.Queue(u).Clear()
	cb.dropShots(func(*shot) bool { return true })
	shotAt(cb, v.rec, [3]float32{50, 1700, 0})
	ai.Dispatch(rt, ai.AISpecialGeneral, u)
	for _, o := range rt.Queue(u).Orders() {
		if o.ID == ai.OrderBlock {
			t.Fatalf("blocked a shot beyond range(2): %+v", o)
		}
	}
}

// 0x652F80: trunc(heading - bearing) wrapped, 0 for a missing unit or equal
// xy.
func TestAimError(t *testing.T) {
	rt, _, a, v := projRig(t)
	u := a.rec
	ang := 10.5 * math.Pi / 180
	v.act.pos = [3]float32{50 + float32(100*math.Cos(ang)), float32(100 * math.Sin(ang)), 0}
	if e := rt.AimError(u, v.rec); e != -10 {
		t.Fatalf("10.5 degrees left: %v, want -10 (truncated)", e)
	}
	v.act.pos = [3]float32{50, 0, 30}
	if e := rt.AimError(u, v.rec); e != 0 {
		t.Fatalf("same xy: %v", e)
	}
	v.act.pos = [3]float32{50, -100, 0}
	if e := rt.AimError(u, v.rec); e != 90 {
		t.Fatalf("90 right: %v", e)
	}
	if e := rt.AimError(u, 99); e != 0 {
		t.Fatalf("missing target: %v", e)
	}
}

// BigReach (0x430190 mount link or +0x22 > 1) and the +0x114 read.
func TestBigReachAndGate114(t *testing.T) {
	rt, cb, a, _ := projRig(t)
	u := a.rec
	cb.ps.pos = [3]float32{0, 0, 0}
	if rt.BigReach(u) {
		t.Fatal("near, on foot")
	}
	r := cb.record(a)
	putU16(r.Raw[:], unitOffMount, 7)
	if !rt.BigReach(u) {
		t.Fatal("mounted (+0x1E2 != 0)")
	}
	putU16(r.Raw[:], unitOffMount, 0)
	putU16(r.Raw[:], unitOffMount+2, 1) // 0x430190 returns the whole dword
	if !rt.BigReach(u) {
		t.Fatal("+0x1E2 read as i16")
	}
	putU16(r.Raw[:], unitOffMount+2, 0)
	cb.ps.mp.actors = []*missionActor{a.act}
	a.act.pos = [3]float32{2500, 0, 0}
	if rt.BigReach(u) {
		t.Fatal("unit +0x22 is the stored class, not recomputed: no write yet")
	}
	cb.ps.storeDistClasses() // 0x51E280
	if c := rdI32(r.Raw[:], unitOffDistClass); c != 2 {
		t.Fatalf("stored +0x22 = %d, want 2", c)
	}
	if !rt.BigReach(u) {
		t.Fatal("distance class 2")
	}
	if g := rt.HeroGateRecno114(u); g != 0 {
		t.Fatalf("fresh +0x114 %d", g)
	}
	wrI32(r.Raw[:], unitOffNoDelete, -2)
	if g := rt.HeroGateRecno114(u); g != -2 {
		t.Fatalf("+0x114 %d, want -2", g)
	}
}

// AUTOBOW 0x544CB0 on the live runtime: the search accepts |trunc(rel)| <= 10
// (ang1 10), the aim test needs |0x652F80| < 10, so an enemy 10.5 degrees off
// the heading is found but fails the aim and clears +0x2D7 (i34 W10); at 9.5
// degrees the target stays.
func TestAutobowFailedAimClearsTarget(t *testing.T) {
	for _, c := range []struct {
		deg   float64
		clear bool
	}{{10.5, true}, {9.5, false}} {
		rt, cb, a, v := projRig(t)
		u := a.rec
		cb.ps.pos = [3]float32{-20000, 0, 0}
		ang := c.deg * math.Pi / 180
		v.act.pos = [3]float32{50 + float32(1000*math.Cos(ang)), float32(1000 * math.Sin(ang)), 0}
		if got := rt.SearchEx(u, ai.FilterEnemy, 3000, 0, 0, 10, 65); got != v.rec {
			t.Fatalf("%v deg: search found %d, want %d", c.deg, got, v.rec)
		}
		rt.SetTarget(u, v.rec)
		ai.Dispatch(rt, ai.AIAutobow, u)
		if cleared := rt.Target(u) == 0; cleared != c.clear {
			t.Fatalf("%v deg: aim error %v, target cleared %v, want %v", c.deg, rt.AimError(u, v.rec), cleared, c.clear)
		}
	}
}
