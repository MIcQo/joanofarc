package engine

import (
	"encoding/binary"
	"math"
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/audio"
	"joanofarc/internal/engine/rng"
	"joanofarc/internal/entities"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
	"joanofarc/internal/ui"
)

// 0x527FB0 l.65-67: a stored LARGE_WEAPON_PUSH sets +0x29D = 1 and runs the
// think cadence 0x49D810 inside the same call, not on the next tick.
func TestTaskPushThinksSynchronously(t *testing.T) {
	cb, a, _ := synthetic(t)
	rt := &aiRuntime{cb: cb, ps: cb.ps, ents: map[int]*aiEnt{a.rec: {rec: a.rec, interval: 500}}, clock: 10000}
	en := rt.ents[a.rec]
	en.queue.Add(ai.Order{ID: ai.OrderMove, Prio: 1})
	rt.onTaskSet(a.rec, ai.TaskLargeWeaponPush)
	if rt.Thinks != 1 || en.queue.Len() != 0 || en.think.NextThink != 1 {
		t.Fatalf("task 15 must think at once: thinks %d queue %d next %d", rt.Thinks, en.queue.Len(), en.think.NextThink)
	}
	rt.onTaskSet(a.rec, ai.TaskApproachPlace)
	if rt.Thinks != 1 {
		t.Fatal("other tasks do not force a think")
	}
	// 0x49D810 still applies its due test: 1 + interval must be below the clock.
	rt.clock = 400
	rt.onTaskSet(a.rec, ai.TaskLargeWeaponPush)
	if rt.Thinks != 1 {
		t.Fatal("the think is not due before 1 + interval")
	}
}

// 0x44F0B0(2) / 0x43C7D0: recno from the highest down, 3-D reach 70, the
// first hit decides (a ridden first hit refuses the mount; the nearer free
// horse with a lower recno is never tried).
func TestMountCandidateFirstHitHighestRecno(t *testing.T) {
	cb, a, v := synthetic(t)
	ps := cb.ps
	ps.cb = cb
	a.special, v.special = "HORSE", "HORSE"
	a.act.pos = [3]float32{30, 0, 0}
	v.act.pos = [3]float32{65, 0, 0}
	if got := ps.mountCandidate(); got != v.rec {
		t.Fatalf("first hit from the highest recno: got %d want %d", got, v.rec)
	}
	vr, _ := ps.mp.ents.Units.Get(int32(v.rec))
	putU16(vr.Raw[:], unitOffRider, uint16(a.rec))
	if got := ps.mountCandidate(); got != 0 {
		t.Fatalf("a ridden first hit refuses the mount, got %d", got)
	}
	putU16(vr.Raw[:], unitOffRider, 0)
	v.act.pos = [3]float32{50, 0, 50} // 3-D distance 70.7 > 70
	if got := ps.mountCandidate(); got != a.rec {
		t.Fatalf("3-D reach 70: got %d want %d", got, a.rec)
	}
	a.act.pos = [3]float32{71, 0, 0}
	if got := ps.mountCandidate(); got != 0 {
		t.Fatalf("outside 70: got %d", got)
	}
}

// 0x7C6240 l.392-407: the morale ripple walks every unit record, drawn or
// not; an undrawn member's record morale moves too.
func TestMoraleRippleReachesUndrawnRecords(t *testing.T) {
	cb, a, v, ar, vr := t2Sim(t)
	cb.grantXP = func(int, int) {}
	ents := cb.ps.mp.ents
	grp := func(u *entities.Unit, n int16) {
		binary.LittleEndian.PutUint16(u.Raw[entities.UnitOffTeam:], uint16(n))
	}
	ar.NationID, vr.NationID = 1, 2
	grp(ar, 7)
	grp(vr, 9)
	ally := ents.Units.Add(entities.Unit{NationID: 1, Morale: 40})
	foe := ents.Units.Add(entities.Unit{NationID: 2, Morale: 40})
	au, _ := ents.Units.Get(ally)
	fu, _ := ents.Units.Get(foe)
	grp(au, 7)
	grp(fu, 9)
	a.morale, v.morale = 50, 50
	cb.onDeath(v, a)
	if au.Morale != 41 || fu.Morale != 39 || a.morale != 51 || v.morale != 49 {
		t.Fatalf("undrawn ally %d foe %d, drawn %d %d", au.Morale, fu.Morale, a.morale, v.morale)
	}
}

// 0x4FE8C0: the leader's MORALE_DROP / MORALE_BASE come from its record's
// equipment even when the leader is not drawn. With equipment the decoded
// order (MORALE_BASE 0 < morale) keeps the morale; without it the drop lands.
func TestMoraleDropReadsUndrawnLeaderEquipment(t *testing.T) {
	cb, _, v, _, vr := t2Sim(t)
	ents := cb.ps.mp.ents
	lead := ents.Units.Add(entities.Unit{NationID: 2})
	binary.LittleEndian.PutUint16(vr.Raw[entities.UnitOffTeam:], 9)
	binary.LittleEndian.PutUint16(vr.Raw[entities.UnitOffLeader:], uint16(lead))
	if got := cb.moraleAfter(v.rec, vr, 50, 45); got != 45 {
		t.Fatalf("no equipment: drop lands, got %d", got)
	}
	lr, _ := ents.Units.Get(lead)
	lr.Equipment = &entities.Equipment{}
	if got := cb.moraleAfter(v.rec, vr, 50, 45); got != 50 {
		t.Fatalf("undrawn leader with equipment: got %d", got)
	}
}

// 0x5103C0: the team morale is the integer average of the leader and its
// valid members; a member without a team object asks its leader; no team
// gives the own morale.
func TestTeamMorale(t *testing.T) {
	cb, a, v, ar, vr := t2Sim(t)
	ents := cb.ps.mp.ents
	a.morale, v.morale = 70, 41
	if got := cb.teamMorale(a.rec, 0); got != 70 {
		t.Fatalf("no team: %d", got)
	}
	m := ents.Units.Add(entities.Unit{NationID: 1, Morale: 30})
	mr, _ := ents.Units.Get(m)
	for _, u := range []*entities.Unit{ar, vr, mr} {
		binary.LittleEndian.PutUint16(u.Raw[entities.UnitOffTeam:], 5)
		binary.LittleEndian.PutUint16(u.Raw[entities.UnitOffLeader:], uint16(a.rec))
	}
	ar.Sub33 = new([0x58]byte)
	ar.Sub33[2] = 3
	for i, r := range []int{v.rec, int(m), 99} { // 99: no record, not counted
		binary.LittleEndian.PutUint16(ar.Sub33[3+2*i:], uint16(r))
	}
	want := (70 + 41 + 30) / 3
	if got := cb.teamMorale(a.rec, 0); got != want {
		t.Fatalf("leader average %d want %d", got, want)
	}
	if got := cb.teamMorale(int(m), 0); got != want {
		t.Fatalf("member asks the leader: %d want %d", got, want)
	}
}

// 0x512830 Ru per CollisionType (0x527D20: Sphere 1, Box3d 2, Cylinder 3;
// 0x525080 atoi's the values): Box3d takes -Box3dInfX, Cylinder the radius.
func TestUnitDropRadius(t *testing.T) {
	for _, c := range []struct {
		raw  map[string]string
		want float32
	}{
		{map[string]string{"collisiontype": "Cylinder", "cylinderradius": "15"}, 15},
		{map[string]string{"collisiontype": "Box3d", "box3dinfx": "-15 "}, 15},
		{map[string]string{"collisiontype": "Cylinder", "cylinderradius": "22.7"}, 22},
		{map[string]string{"collisiontype": "None"}, 0},
	} {
		if got := unitDropRadius(resources.UnitDef{Raw: c.raw}); got != c.want {
			t.Errorf("%v: %v want %v", c.raw, got, c.want)
		}
	}
}

// 0x512830: the angle is random(360) on the gameplay stream, one draw per
// attempt; the world item takes the unit's nation and heading (+0x62,
// radians) and the 0x52 pick-up record (the port's floor record).
func TestDropToGroundSimStreamNationHeading(t *testing.T) {
	t.Parallel()
	eng, _ := uiEngine(t)
	ps, h := eng.preview.play, eng.preview.hud
	seed := eng.RNG.Sim.Seed()
	before := map[int32]bool{}
	ps.mp.ents.Items.ForEachLive(func(r int32, _ *entities.Item) { before[r] = true })
	if !h.dropToGround(ps, ui.InvEntry{ID: 2, Count: 3, Level: 2}) {
		t.Skip("no walkable spot beside the hero in this pose")
	}
	var rec int32
	ps.mp.ents.Items.ForEachLive(func(r int32, _ *entities.Item) {
		if !before[r] {
			rec = r
		}
	})
	it, _ := ps.mp.ents.Items.Get(rec)
	cu := h.cardUnit(ps)
	if got := int16(binary.LittleEndian.Uint16(it.Raw[itemOffNation:])); got != cu.NationID {
		t.Fatalf("nation %d want %d", got, cu.NationID)
	}
	if got := math.Float32frombits(binary.LittleEndian.Uint32(it.Raw[itemOffYaw:])); math.Abs(float64(got)-float64(cu.Heading)*math.Pi/180) > 1e-5 {
		t.Fatalf("heading %v for %v deg", got, cu.Heading)
	}
	if fl, ok := ps.mp.script.floor[rec]; !ok || fl.level != 2 || fl.count != 3 {
		t.Fatalf("floor record %+v %v", fl, ok)
	}
	// Replay the draws: the n-th angle that lands is where the item lies.
	o := ps.mp.stage.Origin
	x := math.Float32frombits(binary.LittleEndian.Uint32(it.Raw[itemOffPos:])) - o[0]
	y := math.Float32frombits(binary.LittleEndian.Uint32(it.Raw[itemOffPos+4:])) - o[1]
	ang := math.Atan2(float64(cu.Y-o[1]-y), float64(cu.X-o[0]-x)) * 180 / math.Pi
	r := rng.New(seed)
	n := 0
	for ; n < itemDropTry; n++ {
		want := float64(cu.Heading) + float64(r.Range(360))
		if d := math.Mod(want-ang+720+180, 360) - 180; math.Abs(d) < 0.01 {
			break
		}
	}
	if n == itemDropTry {
		t.Fatalf("angle %v is not one of the sim stream's random(360) draws", ang)
	}
	if eng.RNG.Sim.Seed() != r.Seed() {
		t.Fatal("the drop must draw exactly once per attempt from the sim stream")
	}
}

// 0x452D20: the test volume is the central half of the view (hx = 0.5/P11,
// hy = 0.5/P22), near 4, far 8000 in RTS; a sphere counts when no plane puts
// it beyond -r; the radius is truncated.
func TestRTSTranslucencyVolume(t *testing.T) {
	cam := rendering.NewCamera(rendering.Pose{}, 800, 600) // eye at 0, looking +X, 45 deg, aspect 4:3
	half := 0.5 * math.Tan(math.Pi/8)                      // hy slope; hx = 4/3 * hy
	cw := &cameraWorld{translucent: make([]bool, 8)}
	add := func(c [3]float32, r float32) int {
		cw.meshes = append(cw.meshes, boomMesh{prop: len(cw.meshes), transp: true, hc: c, hr: float32(int32(r))})
		return len(cw.meshes) - 1
	}
	y := float32(1000 * half * 4 / 3) // the central-half edge at x = 1000
	in := []int{
		add([3]float32{1000, 0, 0}, 1),
		add([3]float32{1000, y + 9, 0}, 10), // 9 beyond the side plane along y, radius 10 (> its distance)
		add([3]float32{7990, 0, 0}, 1),
	}
	out := []int{
		add([3]float32{1000, y + 40, 0}, 10.9), // radius truncated to 10
		add([3]float32{8100, 0, 0}, 50),
		add([3]float32{-100, 0, 0}, 50),
		add([3]float32{1000, 0, float32(1000*half) + 30}, 10),
	}
	cw.meshes = append(cw.meshes, boomMesh{prop: 7, transp: false, hc: [3]float32{1000, 0, 0}, hr: 100})
	cw.translucent[7] = true // a stale mark of a non-CanTransparent prop is cleared
	cw.rtsTranslucency(cam)
	for _, i := range in {
		if !cw.translucent[i] {
			t.Errorf("mesh %d at %v should be translucent", i, cw.meshes[i].hc)
		}
	}
	for _, i := range out {
		if cw.translucent[i] {
			t.Errorf("mesh %d at %v should stay opaque", i, cw.meshes[i].hc)
		}
	}
	if cw.translucent[7] {
		t.Error("only CanTransparent objects turn translucent")
	}
}

// 0x49C710: the offset turns by the item heading in 1/256 turn steps
// (byte(__ftol(yaw * 256/2pi)), wrapping through the byte).
func TestGlowPosition(t *testing.T) {
	if b := glowAngle(0); b != 0 {
		t.Fatal(b)
	}
	if b := glowAngle(float32(-math.Pi / 2)); b != 192 {
		t.Fatalf("-90 deg -> %d, want 192", b)
	}
	if b := glowAngle(0.0245); b != 0 { // 0.998 of a step truncates to 0
		t.Fatalf("truncation: %d", b)
	}
	p := glowPos([3]float32{100, 200, 10}, 0, 0, -15, 4)
	if p != [3]float32{100, 185, 14} {
		t.Fatalf("yaw 0: %v", p)
	}
	p = glowPos([3]float32{0, 0, 0}, float32(math.Pi), 0, -15, 4) // byte 128: s 0, c -1
	if math.Abs(float64(p[0])) > 1e-5 || math.Abs(float64(p[1]-15)) > 1e-5 || p[2] != 4 {
		t.Fatalf("yaw 180: %v", p)
	}
}

// 0x486910 / 0x487960: target 1 within 1000, linear to 0 at 2500; the alpha
// moves by 0.007 per game ms; one occlusion test per frame (round robin).
func TestGlowFade(t *testing.T) {
	clear := func(*glow) bool { return false }
	gs := &glowSet{list: []glow{{pos: [3]float32{500, 0, 0}}, {pos: [3]float32{1750, 0, 0}}, {pos: [3]float32{3000, 0, 0}}}}
	now := uint32(0)
	for i := 0; i < 20; i++ {
		now += 33
		gs.update([3]float32{}, now, clear)
	}
	if a := gs.list[0].alpha; a != 1 {
		t.Fatalf("near glow alpha %v", a)
	}
	if a := gs.list[1].alpha; math.Abs(float64(a)-0.5) > 1e-6 {
		t.Fatalf("1750 away: alpha %v, want 0.5", a)
	}
	if a := gs.list[2].alpha; a != 0 {
		t.Fatalf("beyond 2500: alpha %v", a)
	}
	// Hidden: the glow fades out at the same rate.
	g := &gs.list[0]
	g.visible = true
	gs.step(g, true, [3]float32{}, now+50, func(*glow) bool { return true })
	if math.Abs(float64(g.alpha)-0.65) > 1e-5 || g.visible {
		t.Fatalf("occluded: alpha %v visible %v", g.alpha, g.visible)
	}
}

// One occlusion test per frame while the glows are within range.
func TestGlowOneOcclusionTestPerFrame(t *testing.T) {
	gs := &glowSet{list: make([]glow, 3)}
	for i := 0; i < 9; i++ {
		gs.update([3]float32{}, uint32(33*(i+1)), func(*glow) bool { return false })
	}
	if gs.Tests != 9 {
		t.Fatalf("%d tests in 9 frames", gs.Tests)
	}
}

// The fade is on the game clock: 2 ms and 33 ms frames give the same alpha
// up to the first frame (0x487960 steps every glow without the test first,
// so the first frame's time passes while the glow is still hidden).
func TestGlowFadeFrameLength(t *testing.T) {
	run := func(dt uint32) float32 {
		gs := &glowSet{list: []glow{{pos: [3]float32{100, 0, 0}}}}
		for now := dt; now <= 99; now += dt {
			gs.update([3]float32{}, now, func(*glow) bool { return false })
		}
		return gs.list[0].alpha
	}
	a2, a33 := run(2), run(33)
	if d := math.Abs(float64(a2 - a33)); d > 33*0.007+1e-5 || a2 < 0.6 {
		t.Fatalf("2 ms %v vs 33 ms %v", a2, a33)
	}
}

// A headless session has no audio device but keeps the directors' gameplay
// draws (0x4E6FE0 runs whether or not sound plays): the music pick draws
// once per update.
func TestHeadlessDirectorsDrawSimStream(t *testing.T) {
	t.Parallel()
	eng, _ := uiEngine(t)
	ps := eng.preview.play
	if ps.audio != nil || ps.silent == nil {
		t.Fatalf("headless session: audio %v silent %v", ps.audio != nil, ps.silent != nil)
	}
	ps.silent.env.Update(0, audio.EnvSituation{}) // channels idle
	seed := eng.RNG.Sim.Seed()
	sit, _ := ps.audioSituation(ps.silent.battleR)
	sit.Enabled = true
	ps.silent.music.Update(33, sit)
	r := rng.New(seed)
	r.Next15()
	if eng.RNG.Sim.Seed() != r.Seed() {
		t.Fatal("one music update must make one gameplay draw")
	}
}
