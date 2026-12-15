package engine

import (
	"os"
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/animation"
	"joanofarc/internal/engine/rng"
	"joanofarc/internal/entities"
	fscript "joanofarc/internal/format/script"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/physics"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
)

// shareRig is a member (rec 2) and its issuer (rec 1) 100 units apart; moves
// are recorded instead of path-found.
func shareRig() (*aiRuntime, *aiEnt, *aiEnt, *[][3]float32) {
	var goals [][3]float32
	lead := &aiEnt{rec: 1, act: &missionActor{recno: 1, pos: [3]float32{0, 0, 0}}}
	mem := &aiEnt{rec: 2, act: &missionActor{recno: 2, pos: [3]float32{100, 0, 0}}}
	rt := &aiRuntime{ents: map[int]*aiEnt{1: lead, 2: mem}}
	rt.moveFn = func(a *missionActor, g [3]float32) bool {
		goals = append(goals, g)
		a.mover = &physics.Mover{Pos: a.pos}
		a.mover.Follow([][3]float32{g})
		return true
	}
	return rt, lead, mem, &goals
}

// A team copy runs the path request in share mode (0x505DD0, i65 1): a
// standing guide gives status 3 and no move; a walking guide's last node plus
// the member's offset is the goal; FOLLOW_FORMATION keeps the flag on 0 / 3
// and clears it on 1, the other orders keep it only on 3 while the issuer runs
// order 15.
func TestI65PathShareModes(t *testing.T) {
	rt, lead, mem, goals := shareRig()
	o := &ai.Order{ID: ai.OrderMoveToRelative, P: [4]int{500, 0, 0}, Team: true, Issuer: 1}
	mem.queue.Add(*o)
	// Guide standing, issuer runs FOLLOW_FORMATION: status 3, kept, no move.
	lead.cur = &ai.Order{ID: ai.OrderFollowFormation}
	rt.walk(mem, o)
	if len(*goals) != 0 || !o.Team {
		t.Fatalf("standing guide: moves %v team %v, want none / kept", *goals, o.Team)
	}
	// Issuer on another order: 3 no longer keeps the flag (strict rule).
	lead.cur = &ai.Order{ID: ai.OrderMoveToRelative}
	rt.walk(mem, o)
	if o.Team {
		t.Fatal("strict rule kept the flag while the issuer is not on order 15")
	}
	if h, _ := mem.queue.Head(); h.Team {
		t.Fatal("the queue copy kept the flag")
	}
	// The flag is gone: the next request is a normal one toward the order's
	// own goal.
	if len(*goals) != 0 {
		t.Fatalf("the status-3 request moved: %v", *goals)
	}
	rt.walk(mem, o)
	if len(*goals) != 1 || (*goals)[0] != [3]float32{600, 0, 0} {
		t.Fatalf("goals %v, want the own goal 600,0", *goals)
	}

	// FOLLOW_FORMATION with a walking guide: shared goal, status 1 clears.
	rt, lead, mem, goals = shareRig()
	lead.act.mover = &physics.Mover{Pos: lead.act.pos}
	lead.act.mover.Follow([][3]float32{{50, 50, 0}, {200, 300, 0}})
	f := &ai.Order{ID: ai.OrderFollowFormation, Team: true, Issuer: 1}
	if st := rt.pathRequest(mem, f, [3]float32{999, 0, 0}, true, 500); st != ai.PathReady {
		t.Fatalf("status %v, want 1", st)
	}
	if len(*goals) != 1 || (*goals)[0] != [3]float32{300, 300, 0} {
		t.Fatalf("share goal %v, want guide end + offset (300,300)", *goals)
	}
	rt.keepShare(mem, f, ai.PathReady)
	if f.Team {
		t.Fatal("KeepShare kept the flag on status 1")
	}
	f.Team = true
	rt.keepShare(mem, f, ai.PathPending)
	if !f.Team {
		t.Fatal("KeepShare cleared the flag on status 0")
	}
	// Beyond 320 the request is a normal one.
	mem.act.pos = [3]float32{400, 0, 0}
	if _, _, ok := rt.shareGoal(mem, 1); ok {
		t.Fatal("share mode beyond 320 units")
	}
}

// The script format_string of a mission host runs the UI formatter 0x5A31E0
// (i65 9 [C]): style and selector codes work, not only %N substitution.
func TestI65FormatStringUsesUIFormatter(t *testing.T) {
	m := &missionScript{unitsHost: &unitsHost{}, changes: map[int32]bool{}}
	src := `{ STRING s STRING q
		s = FUNC("format_string", "%1,2d / %2s", 1234, "x")
		q = FUNC("format_string", "%1q{none|one|many}", 5) }`
	sc, err := fscript.Parse([]byte(src), "fmt", func(string) ([]byte, error) { return nil, os.ErrNotExist })
	if err != nil {
		t.Fatal(err)
	}
	vm := gscript.New(sc, gscript.Config{Host: m, Seed: 1})
	vm.Tick()
	if vm.Err != nil {
		t.Fatal(vm.Err)
	}
	if v, _ := vm.Var("s"); v.S != "$1,234 / x" {
		t.Errorf("s = %q, want %q", v.S, "$1,234 / x")
	}
	if v, _ := vm.Var("q"); v.S != "many" {
		t.Errorf("q = %q, want many", v.S)
	}
}

// The AI return-to-idle runs the clip starter 0x4FF9F0 rules (i65 8): the idle
// starts rand(5) * 200 ms late for a unit that is not the main character,
// the draw following the idle-variant draw on the gameplay generator, and a
// start after THROW (0x3A) does not blend.
func TestI65IdleStartOffsetAndBlend(t *testing.T) {
	for seed := uint32(1); seed < 50; seed++ {
		probe := rng.New(seed)
		probe.Float32() // IdleVariant
		want := int(probe.Intn(5)) * 200
		if want == 0 {
			continue
		}
		g := rng.New(seed)
		rig := animation.NewRig(nil, 1)
		a := &missionActor{recno: 5, anim: animation.NewAnimator(rig)}
		a.idle = &animation.Action{Row: resources.ActionRow{Movement: "IDLE", BlendTime: 150}, HasClip: true}
		thr := &animation.Action{Row: resources.ActionRow{Movement: "THROW"}, HasClip: true}
		ps := &playSession{recno: 1}
		rt := &aiRuntime{ps: ps, rng: g}
		en := &aiEnt{rec: 5, act: a}
		a.anim.Play(nil, thr.Clip, clipStart(a.anim, thr, false, false, nil, false))
		rt.playIdle(en)
		if g.Intn(1<<30) != probe.Intn(1<<30) {
			t.Fatal("the idle start did not draw rand(5) after the variant draw")
		}
		if w := a.anim.BlendWeight(); w != 1 {
			t.Fatalf("idle after THROW blends (weight %v), want no blend", w)
		}
		a.anim.Advance(want - 1)
		if a.anim.ElapsedMs() != 0 {
			t.Fatalf("idle started before its %d ms offset", want)
		}
		a.anim.Advance(1)
		a.anim.Advance(10)
		if a.anim.ElapsedMs() != 10 {
			t.Fatalf("elapsed %d after the offset, want 10", a.anim.ElapsedMs())
		}
		// The main character draws too but starts at once.
		ps.recno = 5
		a.anim.Play(nil, thr.Clip, clipStart(a.anim, thr, false, false, nil, false))
		rt.playIdle(en)
		a.anim.Advance(1)
		if a.anim.ElapsedMs() != 1 {
			t.Fatal("the main character's idle must start at the clock")
		}
		return
	}
	t.Fatal("no seed gave a non-zero offset")
}

// The detour's second leg searches with maxIter 100 and BODY_R, or 3 * the
// type extent for a class 8 engine that is not a ram (0x4F7BF0, i65 7).
func TestI65SecondLegSearch(t *testing.T) {
	rt := &aiRuntime{}
	unit := func(class, special string) *missionActor {
		return &missionActor{unit: resources.UnitDef{Raw: map[string]string{"unitclass": class, "special": special,
			"collisiontype": "Box3d", "box3dinfx": "-200", "box3dsupx": "80", "box3dinfy": "-40", "box3dsupy": "40"}}}
	}
	for _, c := range []struct {
		a    *missionActor
		want float32
	}{{unit("SIEGE_WEAPON", "TREBUCHET"), 600}, {unit("SIEGE_WEAPON", "BATTERING_RAM"), 32}, {unit("ARCHER", "NORMAL"), 32}} {
		o := rt.secondLegSearch(c.a)
		if o.Radius != c.want || o.MaxIterations != 100 || o.Lane != -1 {
			t.Errorf("%s/%s: %+v, want radius %v, 100 iterations, lane -1", c.a.unit.Raw["unitclass"], c.a.unit.Raw["special"], o, c.want)
		}
	}
}

// The barrack slot count is trunc(pool - Population*0.95) clamped to 0..20
// (0x6BDA00 +0x72, i65 9), the save's RECRUIT +0x93 figure.
func TestI65RecruitAvailable(t *testing.T) {
	for _, c := range []struct{ pool, pop, want int }{{50, 50, 2}, {60, 50, 12}, {40, 50, -7}, {500, 100, 405}} {
		if got := recruitAvailable(c.pool, c.pop); got != c.want {
			t.Errorf("recruitAvailable(%d, %d) = %d, want %d", c.pool, c.pop, got, c.want)
		}
	}
}

// The per-frame unit draw writes the evaluated material colours onto the
// body planes (0x5B5E40, i65 3); an alpha track makes the plane blend.
func TestI65MaterialColoursOnPlanes(t *testing.T) {
	planes := make([]rendering.RenderPlane, 3)
	planes[2].Diffuse = [4]float32{0.5, 0.5, 0.5, 1}
	applyMaterialColours(planes, []animation.MaterialColour{{R: 255, G: 0, B: 0, A: 255}, {R: 255, G: 255, B: 255, A: 51, Blend: true}})
	if planes[0].Diffuse != [4]float32{1, 0, 0, 1} || planes[0].Transparent {
		t.Fatalf("plane 0 = %+v", planes[0])
	}
	if planes[1].Diffuse[3] != 0.2 || !planes[1].Transparent {
		t.Fatalf("plane 1 = %+v", planes[1])
	}
	if planes[2].Diffuse != [4]float32{0.5, 0.5, 0.5, 1} {
		t.Fatal("a plane without a material record changed")
	}
}

// The AI heading snap of a mounted unit goes through the body-heading setter
// 0x4FF870 (i65 7): the mount turns with the rider at once.
func TestI65MountedHeadingSetter(t *testing.T) {
	ents := entities.NewWorldEntities()
	rider := ents.Units.Add(entities.Unit{})
	horse := ents.Units.Add(entities.Unit{})
	u, _ := ents.Units.Get(rider)
	putU16(u.Raw[:], unitOffMount, uint16(horse))
	ra, ha := &missionActor{recno: rider}, &missionActor{recno: horse, heading: 10}
	ps := &playSession{mp: &missionPreview{ents: ents, actors: []*missionActor{ra, ha}}}
	rt := &aiRuntime{ps: ps, ents: map[int]*aiEnt{int(rider): {rec: int(rider), act: ra}}}
	rt.SetHeading(int(rider), 90)
	if ra.heading != 90 || ha.heading != 90 {
		t.Fatalf("rider %v horse %v, want both 90", ra.heading, ha.heading)
	}
	// On foot only the unit turns.
	putU16(u.Raw[:], unitOffMount, 0)
	rt.SetHeading(int(rider), 45)
	if ra.heading != 45 || ha.heading != 90 {
		t.Fatalf("on foot: rider %v horse %v", ra.heading, ha.heading)
	}
}

// The body move of a non-hero unit takes its wall clearance from the body
// type of its unit kind (0x442820, i65 6): engines use max(ex, ey), a horse a
// third of it, a cart 0 until its driver leaves (then type 6), units on foot 0.
func TestI65BodyWallRadius(t *testing.T) {
	ents := entities.NewWorldEntities()
	ps := &playSession{mp: &missionPreview{ents: ents}}
	def := func(special, shape string, kv ...string) resources.UnitDef {
		raw := map[string]string{"special": special, "collisiontype": shape}
		for i := 0; i+1 < len(kv); i += 2 {
			raw[kv[i]] = kv[i+1]
		}
		return resources.UnitDef{Raw: raw}
	}
	treb := &missionActor{unit: def("TREBUCHET", "Box3d", "box3dinfx", "-200", "box3dsupx", "80", "box3dinfy", "-40", "box3dsupy", "40")}
	horse := &missionActor{unit: def("HORSE", "Cylinder", "cylinderradius", "30")}
	foot := &missionActor{unit: def("NORMAL", "Cylinder", "cylinderradius", "15")}
	for _, c := range []struct {
		a    *missionActor
		want float32
	}{{treb, 200}, {horse, 10}, {foot, 0}} {
		if got := ps.bodyWallRadius(c.a); got != c.want {
			t.Errorf("%s: wall radius %v, want %v", c.a.unit.Raw["special"], got, c.want)
		}
	}
	rec := ents.Units.Add(entities.Unit{})
	cart := &missionActor{recno: rec, unit: def("CART", "Cylinder", "cylinderradius", "60")}
	if got := ps.bodyWallRadius(cart); got != 0 {
		t.Fatalf("undriven cart: %v, want 0 (type 0x13)", got)
	}
	u, _ := ents.Units.Get(rec)
	wrI32(u.Raw[:], unitOffLinkTarget, 7)
	if got := ps.bodyWallRadius(cart); got != 0 {
		t.Fatalf("driven cart: %v, want 0", got)
	}
	wrI32(u.Raw[:], unitOffLinkTarget, 0)
	if got := ps.bodyWallRadius(cart); got != 20 {
		t.Fatalf("cart after its driver left: %v, want 60/3 (type 6)", got)
	}
}
