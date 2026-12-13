package engine

import (
	"testing"

	"joanofarc/internal/animation"
	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/input"
	"joanofarc/internal/physics"
	"joanofarc/internal/resources"
)

// shotAimHigh is the 0x4945C0 -> 0x496D40 solve of 0x7C7AB0 (i56 D6,
// corrected): the shipped ARW block (MXD 0, AV 0) gives a NaN vector, which
// the x87 test sends low; the PROJ block lobs to the 0.25 floor beyond 800
// horizontal units, so a far target always gets the high idle.
func TestShotAimHighSolve(t *testing.T) {
	arw := resources.ProjectileParams{TL: 7000, DL: 3000, M: 1, FC: 200, ZE: 20}
	proj := resources.ProjectileParams{TL: 7000, DL: 3000, M: 1, MXD: 4000, FC: 30000, AV: 1800, GL: 0.5, ZE: 20}
	from := [3]float32{0, 0, 60}
	if shotAimHigh(arw, 0, from, [3]float32{100, 0, 500}) {
		t.Fatal("ARW block: NaN vector must stay low (SHTIDLE)")
	}
	if !shotAimHigh(proj, 0.25, from, [3]float32{1500, 0, 0}) {
		t.Fatal("PROJ beyond 800: the floor 0.25 lob is high")
	}
	if shotAimHigh(proj, 0.25, from, [3]float32{300, 0, 0}) {
		t.Fatal("PROJ near and level: low")
	}
	if !shotAimHigh(proj, 0.25, from, [3]float32{300, 0, 400}) {
		t.Fatal("PROJ near and well above: high")
	}
}

// boneWorld turns the bone's model-space origin by the actor heading and
// moves it to the actor position.
func TestBoneWorldFrame(t *testing.T) {
	if _, ok := boneWorld(nil, "bip01 R Hand"); ok {
		t.Fatal("no actor, no bone")
	}
	if _, ok := boneWorld(&missionActor{}, "bip01 R Hand"); ok {
		t.Fatal("no rig, no bone")
	}
}

// The search ray (0x560D80 / 0x530F20, i56 Q2): an anti-portal stored as
// T0, T1, T3, T2 blocks a crossing segment with 0 < t < 1 inside its edges;
// a gate quad blocks only while the gate is closed (blockers in).
func TestSearchLOSQuads(t *testing.T) {
	// S1L1 anti-portal 1 (text order).
	t0 := [3]float32{6609.30, 8924.91, 287.94}
	t1 := [3]float32{4244.24, 8926.79, 287.94}
	t2 := [3]float32{6609.30, 8925.55, -508.76}
	t3 := [3]float32{4244.24, 8927.43, -508.76}
	q := newLOSQuad([4][3]float32{t0, t1, t3, t2}, nil)
	cases := []struct {
		from, to [3]float32
		hit      bool
	}{
		{[3]float32{5000, 8000, 0}, [3]float32{5000, 9800, 0}, true},
		{[3]float32{5000, 9800, 0}, [3]float32{5000, 8000, 0}, true},      // either side
		{[3]float32{7000, 8000, 0}, [3]float32{7000, 9800, 0}, false},     // beside the quad
		{[3]float32{5000, 8000, 400}, [3]float32{5000, 9800, 400}, false}, // above it
		{[3]float32{5000, 8000, 0}, [3]float32{5000, 8900, 0}, false},     // ends short (t > 1)
		{[3]float32{4000, 8000, 0}, [3]float32{7000, 8000, 0}, false},     // parallel
	}
	for i, c := range cases {
		if got := q.hits(c.from, c.to); got != c.hit {
			t.Errorf("case %d: hit %v, want %v", i, got, c.hit)
		}
	}
	g := &structure.Structure{Blockers: true}
	gq := newLOSQuad([4][3]float32{{0, 100, -50}, {200, 100, -50}, {200, 100, 340}, {0, 100, 340}}, g)
	from, to := [3]float32{100, 0, 60}, [3]float32{100, 300, 0}
	if !gq.hits(from, to) {
		t.Fatal("closed gate blocks")
	}
	g.Blockers = false
	if gq.hits(from, to) {
		t.Fatal("open gate lets the ray through")
	}
}

// Item targets (+0x2DD) take the 0x5133E0 path (i56 Q3a): families 3-5 raise
// by the type's height without a model and draw no noise; PROJ near the
// shooter raises by it too and draws nothing; PROJ beyond 300 draws the x / y
// noise (distance taken before the raise).
func TestAimAtItem(t *testing.T) {
	cb, a, _ := synthetic(t)
	cb.arrAccu = 50
	cb.projs = map[string]resources.ProjectileParams{"PROJ": {M: 1, MXD: 4000, AV: 1800, GL: 0.5}}
	it := &structure.Structure{Proto: &structure.Proto{Height: 240}, Pos: [3]float32{250, 0, 10}}
	before := *cb.rng
	if p := cb.aimAtItem(a, it, physics.FamSTM); p != [3]float32{250, 0, 250} {
		t.Fatalf("STM raise: %v", p)
	}
	if p := cb.aimAtItem(a, it, physics.FamPROJ); p != [3]float32{250, 0, 250} {
		t.Fatalf("PROJ near: %v", p)
	}
	if *cb.rng != before {
		t.Fatal("no noise draws near or for families 3-5")
	}
	it.Pos = [3]float32{50 + 299, 0, 10} // 299 away before the raise
	cb.aimAtItem(a, it, physics.FamPROJ)
	if *cb.rng != before {
		t.Fatal("the 300 gate is measured before the raise")
	}
	it.Pos = [3]float32{1000, 0, 10}
	cb.aimAtItem(a, it, physics.FamPROJ)
	if *cb.rng == before {
		t.Fatal("PROJ beyond 300 draws the aim noise")
	}
}

// The dismount action 0x51 / 0x52 holds the hero until its clip ends, then
// 0x7C7AB0 idles the unit; the end lands within one frame for any frame
// length (2 ms vs 33 ms).
func TestDismountHoldFrameLength(t *testing.T) {
	end := func(dt int) int {
		cb, _, _ := synthetic(t)
		ps := cb.ps
		ps.cb = cb
		ps.hero.anim = animation.NewAnimator(animation.NewRig(nil, 1))
		ps.hero.anim.Play(nil, animation.Clip{Name: "H_DMNT_L", EndMs: 700}, animation.PlayOptions{})
		cb.get(int(ps.recno)).action = actHDmntL
		for ms := 0; ms <= 2000; ms += dt {
			if !ps.dismountHold() {
				if cb.get(int(ps.recno)).action != 0 {
					t.Fatal("the clip end idles the unit")
				}
				return ms
			}
			ps.hero.anim.Advance(dt)
		}
		return -1
	}
	a, b := end(2), end(33)
	if a < 700 || b < 700 || a-b > 33 || b-a > 33 {
		t.Fatalf("hold ends at %d ms (2 ms frames) / %d ms (33 ms frames)", a, b)
	}
}

// The play-time counters run on real time every frame while the result is
// open (0x4E5FC0 l.12-14), paused or not, independent of the frame length.
func TestRealPlayCounter(t *testing.T) {
	run := func(dt int64) int64 {
		m := &missionScript{unitsHost: &unitsHost{}}
		for ms := int64(0); ms < 990; ms += dt {
			m.stepRealPlay(dt)
		}
		return m.realPlayMs
	}
	if a, b := run(2), run(33); a != 990 || b != 990 {
		t.Fatalf("2 ms: %d, 33 ms: %d", a, b)
	}
	m := &missionScript{unitsHost: &unitsHost{}}
	m.State().Result = 2
	m.stepRealPlay(100)
	if m.realPlayMs != 0 {
		t.Fatal("a decided mission stops the counter")
	}
}

// The give SMS formats MessageName with the UI formatter (0x5A6660).
func TestUnitsHostFormatMessage(t *testing.T) {
	h := &unitsHost{}
	if got := h.FormatMessage("%1p{one|many}", 2); got != "many" {
		t.Fatalf("got %q", got)
	}
}

// The item class is the STD.SET ITEMCLASS index (i53 row 21).
func TestItemClassIDTable(t *testing.T) {
	for name, want := range map[string]int{"GATE": 1, "wall": 4, "POTION": 7, "BOX": 10, "LADDER": 11, "KEG": 18, "CONSUMABLE": 0} {
		if got := itemClassID(name); got != want {
			t.Errorf("%s = %d, want %d", name, got, want)
		}
	}
}

// Clip effects (0x5ABE30, i55 Q7): a looping clip tags its emitters
// clipLoop (+0x1A == 2); the manager walk steps them only while the owner is
// drawn and never removes them; the owner's next clip removes them. A
// one-shot clip's emitter ends at effect time + 5000 ms through the walk.
func TestClipLoopEmitters(t *testing.T) {
	fx := testFX(t)
	a := &missionActor{pos: [3]float32{100, 200, 0}}
	fx.clipEffects(a, []animation.ScheduledEffect{{Script: "fx.txt", DelayMs: 0, ExpiresMs: 5000, Bone: -1}}, true)
	if len(fx.systems) != 1 || !fx.systems[0].clipLoop || fx.systems[0].owner != a {
		t.Fatalf("loop emitter not tagged: %+v", fx.systems)
	}
	f := fx.systems[0]
	for ms := 0; ms < 500; ms += 33 {
		fx.tick(33)
	}
	if f.sys.Live() != 0 {
		t.Fatal("an undrawn owner's loop emitter does not step")
	}
	a.drawn = true
	for ms := 0; ms < 500; ms += 33 {
		fx.tick(33)
	}
	if f.sys.Live() == 0 {
		t.Fatal("a drawn owner steps its loop emitter")
	}
	fx.clipEffects(a, []animation.ScheduledEffect{{Script: "fx.txt", DelayMs: 0, ExpiresMs: 5000, Bone: -1}}, false)
	if len(fx.systems) != 1 || fx.systems[0] == f || fx.systems[0].clipLoop {
		t.Fatal("the next clip removes the loop emitter and starts a timed one")
	}
	for ms := 0; ms < 9000 && len(fx.systems) > 0; ms += 33 {
		fx.tick(33)
	}
	if len(fx.systems) != 0 {
		t.Fatal("the one-shot clip's emitter ends")
	}
}

// The one-shot clip emitter ends at the same time with 2 ms and 33 ms
// updates (within one update), and an actor removal takes its loop emitters.
func TestClipEmitterFrameLength(t *testing.T) {
	var end [2]int
	for i, dt := range []int{2, 33} {
		fx := testFX(t)
		a := &missionActor{drawn: true}
		fx.clipEffects(a, []animation.ScheduledEffect{{Script: "fx.txt", ExpiresMs: animation.EffectLifetimeMs, Bone: -1}}, false)
		end[i] = -1
		for ms := dt; ms <= 20000; ms += dt {
			fx.tick(dt)
			if len(fx.systems) == 0 {
				end[i] = ms
				break
			}
		}
		if end[i] < 0 {
			t.Fatalf("dt %d: emitter never ended", dt)
		}
		fx.clipEffects(a, []animation.ScheduledEffect{{Script: "fx.txt", Bone: -1}}, true)
		fx.clipEffects(a, nil, false) // removeMissionActor
		if len(fx.systems) != 0 {
			t.Fatalf("dt %d: the removed actor's loop emitter stays", dt)
		}
	}
	// Dropped once empty: after the 5000 ms end, within the longest particle
	// life (0.9 s) plus two updates, at both frame lengths.
	for i, dt := range []int{2, 33} {
		if end[i] < animation.EffectLifetimeMs || end[i] > animation.EffectLifetimeMs+900+2*dt {
			t.Fatalf("dt %d: dropped at %d ms", dt, end[i])
		}
	}
}

// RTS task orders: a non-hero unit takes a task record (13, p1 = target,
// priority = its own + 1); the controlled hero does not.
func TestIssueOrderByTask(t *testing.T) {
	cb, attacker, defender := synthetic(t)
	ps := cb.ps
	ps.cb = cb
	ps.mp.script = &missionScript{unitsHost: &unitsHost{ents: ps.mp.ents}}
	u, _ := ps.mp.ents.Units.Get(int32(attacker.rec))
	u.Raw[unitOffTaskPrio] = 3
	ps.IssueOrder(input.OrderRequest{Task: input.TaskRTSAttackUnit, Kind: input.RTSKindAttack, Units: []int32{int32(attacker.rec)}, Target: int32(defender.rec)})
	if rdI32(u.Raw[:], entities.UnitOffTask) != input.TaskRTSAttackUnit || rdI32(u.Raw[:], entities.UnitOffTaskP1) != defender.rec || u.Raw[unitOffTaskPrio] != 4 {
		t.Fatalf("task %d p1 %d prio %d", rdI32(u.Raw[:], entities.UnitOffTask), rdI32(u.Raw[:], entities.UnitOffTaskP1), u.Raw[unitOffTaskPrio])
	}
	if info, ok := ps.RTSUnit(int32(defender.rec)); !ok || !info.Alive {
		t.Fatal("RTSUnit of a live unit")
	}
	if ps.RTSAction(input.OrderRequest{Kind: input.RTSKindNone}) != true {
		t.Fatal("kind 9 is consumed")
	}
}

// 0x50D550(mask): full only when the mask has rows and all are occupied.
func TestCrewRowsFull(t *testing.T) {
	h := &unitsHost{}
	ps := &playSession{mp: &missionPreview{script: &missionScript{unitsHost: h}}}
	pts := []resources.UnitAttachPoint{{Usage: "M"}, {Usage: "F"}, {Usage: "M"}}
	h.Side().Attach = map[int]*gscript.AttachSlots{5: {Occ: []int{1, 0, 2}, Res: []int{0, 0, 0}}}
	if !ps.crewRowsFull(5, pts, 1) || ps.crewRowsFull(5, pts, 2) || ps.crewRowsFull(5, pts, 4) {
		t.Fatal("0x50D550 polarity")
	}
	if ps.crewRowsFull(6, pts, 1) {
		t.Fatal("an engine without crew state has empty rows")
	}
}
