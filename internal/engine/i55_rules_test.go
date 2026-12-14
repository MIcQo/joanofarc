package engine

import (
	"encoding/binary"
	"math"
	"testing"
	"time"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/entities"
	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

// i55 Q2: the mount path has no test on the mount's HP; the rider gate reads
// unit.res HorseRiding (JOAN_OF_ARC 10) without any port-written +0x173.
func TestMountDeadHorseAndUnitResGateI55(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	ps := eng.preview.play
	frames(eng, win, 1, 33*time.Millisecond)
	h := liveHorse(t, ps)
	h.hp = 0
	if ps.cb.alive(h) {
		t.Fatal("horse still alive")
	}
	if got := ps.mountCandidate(); got != h.rec {
		t.Fatalf("dead horse refused: %d", got)
	}
	u, _ := ps.mp.ents.Units.Get(ps.recno)
	putU32(u.Raw[:], unitOffHorseSet, 0)
	putU32(u.Raw[:], unitOffElephSet, 0)
	if d := ps.unitDefOf(int(ps.recno)); atoiC(d.Raw["horseriding"]) != 10 {
		t.Fatalf("%s HorseRiding %q", d.Code, d.Raw["horseriding"])
	}
	if !ps.mountGateFor(int(ps.recno), 2) {
		t.Fatal("unit.res HorseRiding gate refused the hero")
	}
	// A rider type with HorseRiding 0 is refused (no H_IDLE stand-in).
	saved := ps.hero.unit.Raw
	raw := map[string]string{}
	for k, v := range saved {
		raw[k] = v
	}
	raw["horseriding"] = "0"
	ps.hero.unit.Raw = raw
	defer func() { ps.hero.unit.Raw = saved }()
	if ps.mountGateFor(int(ps.recno), 2) {
		t.Fatal("HorseRiding 0 passed the gate")
	}
}

// i55 Q2: reaping a dead AI rider (10 s after death) frees its horse
// (+0x1E6 = 0, +0x102 = 1) at the same game time with 2 ms and 33 ms ticks.
func TestReapFreesHorseFrameIndependentI55(t *testing.T) {
	freedAt := func(dt int) int {
		cb, a, v, _, vr := t2Sim(t)
		cb.grantXP = func(int, int) {}
		cb.ps.mp.actors = append(cb.ps.mp.actors, v.act)
		ents := cb.ps.mp.ents
		hr := ents.Units.Add(entities.Unit{NationID: 2})
		hu, _ := ents.Units.Get(hr)
		putU16(vr.Raw[:], unitOffMount, uint16(hr))
		putU16(hu.Raw[:], unitOffRider, uint16(v.rec))
		v.hp = 0
		cb.afterDamage(v, a)
		for el := dt; el < 20000; el += dt {
			cb.tick(dt)
			if rdI16(hu.Raw[:], unitOffRider) == 0 {
				if binary.LittleEndian.Uint16(hu.Raw[unitOffAIFlag:]) != 1 {
					t.Fatalf("dt %d: horse +0x102 not set", dt)
				}
				return el
			}
		}
		return -1
	}
	a, b := freedAt(2), freedAt(33)
	if a <= corpseLifeMs || a > corpseLifeMs+2 || b <= corpseLifeMs || b > corpseLifeMs+33 {
		t.Fatalf("freed at %d ms (2 ms) / %d ms (33 ms)", a, b)
	}
}

// i55 Q2: a dead horse ridden by the controlled hero fades but is not reaped
// (it carries the hero's +0x102 = 0).
func TestHeroMountNotReapedI55(t *testing.T) {
	cb, a, v, _, vr := t2Sim(t)
	cb.grantXP = func(int, int) {}
	putU16(vr.Raw[:], unitOffRider, uint16(cb.ps.recno))
	v.hp = 0
	cb.afterDamage(v, a)
	cb.tick(20000)
	if cb.units[v.rec] == nil || cb.Reaped != 0 {
		t.Fatal("the hero's horse was reaped")
	}
	if cb.corpseAlpha(v) != 0 {
		t.Fatalf("the hero's dead horse does not fade: %d", cb.corpseAlpha(v))
	}
}

// i53 / i55 Q8: no frontal window for a missing hit script; the bodiless
// event shape (radius 50 + weapon range, no cone) also hits a unit behind.
func TestSwingWithoutHitScriptI55(t *testing.T) {
	cb, a, v := synthetic(t)
	cb.ps.pos = [3]float32{5000, 0, 0} // the hero out of reach
	v.act.pos = [3]float32{20, 0, 0}   // behind a (a at x 50 faces +X)
	a.wrange = 0
	a.sw, a.action = &swing{action: 0x1C, dmg: 2, done: map[int]bool{}}, 0x1C
	cb.tick(33)
	if cb.Hits+cb.Blocks != 1 {
		t.Fatalf("hits %d blocks %d", cb.Hits, cb.Blocks)
	}
	cb2, a2, v2 := synthetic(t)
	cb2.ps.pos = [3]float32{5000, 0, 0}
	v2.act.pos = [3]float32{50 + 51, 0, 0} // outside radius 50
	a2.wrange = 0
	a2.sw, a2.action = &swing{action: 0x1C, dmg: 2, done: map[int]bool{}}, 0x1C
	cb2.tick(33)
	if cb2.Hits+cb2.Blocks != 0 {
		t.Fatal("hit outside radius 50")
	}
}

// i52 #1: the terrain emitter body test skips a unit more than 0.5 m above
// its floor and a unit on a building polygon.
func TestTerrainBodySkipsI55(t *testing.T) {
	pfd := &resources.PFD{
		Points: [][3]int32{{0, 0, 0}, {100, 0, 0}, {100, 100, 0}, {0, 100, 0}, {200, 0, 0}, {200, 100, 0}},
		Polys: []resources.PFDPoly{
			{BBox: [6]int32{0, 0, 0, 100, 100, 0}, Verts: []int32{1, 2, 3, 4}, Flag: 1},
			{BBox: [6]int32{100, 0, 0, 200, 100, 0}, Verts: []int32{2, 5, 6, 3}, Flag: 1, ModelRef: 1},
		},
	}
	nav := world.NewNavMesh(pfd)
	skips := func(pos [3]float32) bool {
		p, floor := nav.Relocate(nil, pos[0], pos[1], pos[2]) // the stored body polygon and floor
		return terrainBodySkips(p, floor, pos)
	}
	if skips([3]float32{50, 50, 0}) || skips([3]float32{50, 50, 23}) {
		t.Fatal("standing unit skipped")
	}
	if !skips([3]float32{50, 50, 24}) {
		t.Fatal("airborne unit (> 0.5 m) not skipped")
	}
	if !skips([3]float32{150, 50, 0}) {
		t.Fatal("building polygon not skipped")
	}
	if terrainBodySkips(nil, 0, [3]float32{150, 50, 0}) {
		t.Fatal("off-mesh body on its floor skipped")
	}
}

// 0x60BF40(yaw, tilt, 0): the tilt turns about the yawed local Y axis, so a
// negative tilt lifts the model's +X toward +Z.
func TestGrassTiltAboutLocalYI55(t *testing.T) {
	m := grassMatrix(0, 0, 0, 0, -math.Pi/2)
	x := m.Mul4x1(mgl32.Vec4{1, 0, 0, 0})
	if math.Abs(float64(x[2]-1)) > 1e-5 || math.Abs(float64(x[0])) > 1e-5 {
		t.Fatalf("+X -> %v", x)
	}
	m = grassMatrix(0, 0, 0, math.Pi/2, -math.Pi/2) // yaw 90: local X is world +Y
	y := m.Mul4x1(mgl32.Vec4{0, 1, 0, 0})
	if math.Abs(float64(y[0]+1)) > 1e-5 { // local Y (world -X) is the axis: unchanged
		t.Fatalf("local Y moved: %v", y)
	}
}

// 0x681070 orientation of model particles (i55 Q7).
func TestSmoRotationI55(t *testing.T) {
	apply := func(o [3]float32) mgl32.Vec4 { return smoRotation(o, 0).Mul4x1(mgl32.Vec4{1, 0, 0, 0}) }
	near := func(v mgl32.Vec4, w [3]float32) bool {
		for i := range w {
			if math.Abs(float64(v[i]-w[i])) > 1e-5 {
				return false
			}
		}
		return true
	}
	cases := []struct {
		o    [3]float32
		want [3]float32
	}{
		{[3]float32{1, 0, 0}, [3]float32{1, 0, 0}},
		{[3]float32{-1, 0, 0}, [3]float32{-1, 0, 0}},
		{[3]float32{0, 1, 0}, [3]float32{0, 1, 0}},
		{[3]float32{0, 0, 1}, [3]float32{0, 0, 1}}, // pitch -pi/2 tilts +X up
		{[3]float32{1, 1, 0}, [3]float32{float32(math.Sqrt2 / 2), float32(math.Sqrt2 / 2), 0}},
		{[3]float32{1, 0, 1}, [3]float32{float32(math.Sqrt2 / 2), 0, float32(math.Sqrt2 / 2)}},
	}
	for _, c := range cases {
		if v := apply(c.o); !near(v, c.want) {
			t.Errorf("orientation %v: +X -> %v, want %v", c.o, v, c.want)
		}
	}
}

// i55 Q1: an AI searcher rejects a candidate in another walk-mesh component
// (a closed gate between them); the hero searcher is not subject to it.
func TestSearchRoomRuleI55(t *testing.T) {
	pfd := &resources.PFD{}
	for i := 0; i <= 5; i++ {
		pfd.Points = append(pfd.Points, [3]int32{int32(i * 100), -100, 0}, [3]int32{int32(i * 100), 100, 0})
	}
	for i := 0; i < 5; i++ {
		a, b := int32(2*i+1), int32(2*i+3)
		pfd.Polys = append(pfd.Polys, resources.PFDPoly{Flag: 1, BBox: [6]int32{int32(i * 100), -100, 0, int32(i*100 + 100), 100, 0},
			Verts: []int32{a, b, b + 1, a + 1}})
		if i > 0 {
			pfd.Edges = append(pfd.Edges, resources.PFDEdge{PolyA: int32(i + 1), SideA: 4, PolyB: int32(i), SideB: 2})
		}
	}
	nav := world.NewNavMesh(pfd)
	w, me := newPolicyWorld(t, []int{50}, []float32{250})
	me.act.pos = [3]float32{50, 0, 0}
	w.rt.ps.mp.stage = &world.Stage{Nav: nav}
	if got := w.rt.Search(me.rec, "E", 1000); got != 100 {
		t.Fatalf("same room: %d", got)
	}
	nav.SetBlocked(2, true)
	if got := w.rt.Search(me.rec, "E", 1000); got != 0 {
		t.Fatalf("other room found: %d", got)
	}
	w.rt.ents[me.rec].class = 5 // archers are exempt
	w.cb.units[me.rec].class = 5
	if got := w.rt.Search(me.rec, "E", 1000); got != 100 {
		t.Fatalf("exempt archer: %d", got)
	}
}
