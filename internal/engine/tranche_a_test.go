package engine

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/animation"
	fscript "joanofarc/internal/format/script"
)

// TestStopCurrTaskReopensTask: stop_curr_task (0x652370 -> 0x528300) clears
// the task record, so a later give_task of a lower priority is accepted
// (0x527F10 accepts any task when the unit has none).
func TestStopCurrTaskReopensTask(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, false)
	sc := ps.mp.script
	var u int
	for _, a := range ps.mp.actors {
		if a.nation == 1 {
			u = int(a.recno)
			break
		}
	}
	if u == 0 {
		t.Skip("no English unit")
	}
	idle, follow := fscript.TaskID("IDLE"), fscript.TaskID("FOLLOW_UNIT")
	sc.StopCurrTask(u)
	sc.GiveTask(u, idle, [5]int{2}, false)
	sc.GiveTask(u, follow, [5]int{1, int(ps.recno)}, false)
	if got := ps.ai.RawTask(u); got != idle {
		t.Fatalf("priority 1 task replaced a priority 2 one: task %d", got)
	}
	sc.StopCurrTask(u)
	if got := ps.ai.RawTask(u); got != 0 {
		t.Fatalf("stop_curr_task left task %d", got)
	}
	sc.GiveTask(u, follow, [5]int{1, int(ps.recno)}, false)
	if got := ps.ai.RawTask(u); got != follow {
		t.Fatalf("give_task FOLLOW_UNIT p1 after stop_curr_task: task %d, want %d", got, follow)
	}
}

// TestS1L1CampStopCurrTask replays the first-camp event of S1L1_tactic.sce
// (l.225-229 and 643-650): the four soldiers given IDLE drop it on
// stop_curr_task and follow their captain's DEFEND_PLACE.
func TestS1L1CampStopCurrTask(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, false)
	sc := ps.mp.script
	runLiveScript(t, sc, `{
		INT bic INT b2 INT b3 INT c1 INT c2 INT camp
		bic = FUNC("search_unit_by_name", "Geffrey Oakham")
		b2 = FUNC("search_unit_by_name", "BIC02")
		b3 = FUNC("search_unit_by_name", "BIC03")
		c1 = FUNC("search_unit_by_name", "CI01")
		c2 = FUNC("search_unit_by_name", "CI02")
		camp = FUNC("search_place_by_name", "Camp 1 Place")
		ACTION("give_task", bic, "IDLE", 1, 0, 0, 0, 0)
		ACTION("give_task", c1, "IDLE", 1, 0, 0, 0, 0)
		ACTION("give_task", c2, "IDLE", 1, 0, 0, 0, 0)
		ACTION("give_task", b2, "IDLE", 1, 0, 0, 0, 0)
		ACTION("give_task", b3, "IDLE", 1, 0, 0, 0, 0)
		FUNC("stop_curr_task", b2)
		FUNC("stop_curr_task", b3)
		FUNC("stop_curr_task", c1)
		FUNC("stop_curr_task", c2)
		FUNC("set_unit_team", b2, 10)
		FUNC("set_unit_team", b3, 10)
		ACTION("give_task", bic, "DEFEND_PLACE", 3, camp, 0, 0, 0)
	}`)
	bic := unitByName(sc, "Geffrey Oakham")
	if bic == 0 {
		t.Skip("no BIC captain")
	}
	defend := fscript.TaskID("DEFEND_PLACE")
	if got := ps.ai.RawTask(bic); got != defend {
		t.Fatalf("captain task %d, want DEFEND_PLACE %d", got, defend)
	}
	for _, n := range []string{"BIC02", "BIC03", "CI01", "CI02"} {
		u := unitByName(sc, n)
		if u == 0 {
			t.Fatalf("%s not found", n)
		}
		if got := ps.ai.RawTask(u); got != 0 {
			t.Errorf("%s keeps its own task %d after stop_curr_task", n, got)
		}
		if l := ps.ai.Leader(u); l == bic {
			if got := ps.ai.Task(u); got != defend {
				t.Errorf("%s inherits task %d, want DEFEND_PLACE", n, got)
			}
		}
	}
}

// TestScriptOrdersReachAI: give_order queues the order (prio, team, p1..p4,
// timeout), the give_order WAIT stays blocked while it is pending, and
// stop_all_order drops it.
func TestScriptOrdersReachAI(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, false)
	sc := ps.mp.script
	var u int
	for _, rec := range ps.ai.order {
		if en := ps.ai.ents[rec]; en != nil && en.act != nil && !en.dead {
			u = rec
			break
		}
	}
	if u == 0 {
		t.Skip("no AI unit")
	}
	sc.GiveOrder(u, ai.OrderTurn, [7]int{3, 0, 90, 0, 0, 0, 2500})
	if sc.OrderDone(u, ai.OrderTurn) {
		t.Fatal("give_order TURN reported done at once")
	}
	if o, ok := ps.ai.ents[u].queue.Head(); !ok || o.ID != ai.OrderTurn || o.Prio != 3 || o.P[0] != 90 {
		t.Fatalf("queued order %+v", o)
	}
	sc.StopAllOrder(u)
	if !sc.OrderDone(u, ai.OrderTurn) || ps.ai.ents[u].cur != nil || ps.ai.ents[u].queue.Len() != 0 {
		t.Fatal("stop_all_order left the order")
	}
	// The hero runs no orders: a give_order on it ends at its deadline.
	h := int(ps.recno)
	sc.GiveOrder(h, ai.OrderTurn, [7]int{999, 0, 10, 0, 0, 0, 100})
	if sc.OrderDone(h, ai.OrderTurn) {
		t.Fatal("hero order done before its deadline")
	}
	runTicks(ps, 10)
	if !sc.OrderDone(h, ai.OrderTurn) {
		t.Fatal("hero order still pending after its deadline")
	}
}

// TestSetIdleStopsHero: set_idle on the controlled hero leaves the RUN row at
// once, and in a cut scene the hero's clip keeps advancing.
func TestSetIdleStopsHero(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, false)
	if ps.anims["RUN"] == nil || ps.anims["IDLE"] == nil {
		t.Skip("hero lacks RUN / IDLE")
	}
	ps.setAnim(ps.anims["RUN"], true)
	sc := ps.mp.script
	sc.WorldSetIdle(int(ps.recno))
	if ps.current != ps.anims["IDLE"] {
		t.Fatalf("hero clip %v after set_idle, want IDLE", ps.current.Row.Movement)
	}
	ps.setAnim(ps.anims["RUN"], true)
	runLiveScript(t, sc, `{ FUNC("set_cut_scene_flag", 1) }`)
	if !ps.cutActive() {
		t.Skip("cut scene flag did not take")
	}
	runTicks(ps, 3)
	if ps.current != ps.anims["IDLE"] {
		t.Fatalf("hero still plays %v in the cut scene", ps.current.Row.Movement)
	}
	before := ps.hero.anim.ElapsedMs()
	runTicks(ps, 3)
	if ps.hero.anim.ElapsedMs() <= before {
		t.Fatal("hero clip frozen in the cut scene")
	}
}

// TestHeroBecomesTeamLeader: load / add_unit leave ranking 0 (0x4F8550), so
// set_unit_ranking(joan, "GENERAL") creates the team object and a unit put in
// team 1 follows Joan.
func TestHeroBecomesTeamLeader(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, false)
	runTicks(ps, 5) // the init block of S1L1.sce
	sc := ps.mp.script
	joan := sc.SearchUnitByCode("JOAN_OF_ARC")
	if joan == 0 {
		t.Fatal("no Joan")
	}
	if l := ps.ai.Leader(joan); l != joan {
		t.Fatalf("Leader(joan) = %d, want %d (no team object)", l, joan)
	}
	m := unitByName(sc, "Marcel Parcheminier")
	if m == 0 {
		t.Skip("no messenger")
	}
	runLiveScript(t, sc, `{
		INT m
		m = FUNC("search_unit_by_name", "Marcel Parcheminier")
		FUNC("set_unit_team", m, 1)
		FUNC("stop_curr_task", m)
	}`)
	if l := ps.ai.Leader(m); l != joan {
		t.Fatalf("Leader(messenger) = %d, want Joan %d", l, joan)
	}
	if got := ps.ai.RawTask(m); got != 0 {
		t.Fatalf("messenger keeps task %d", got)
	}
}

// aiSwingActor finds a living hostile AI actor with a STAND/ATTACK A clip
// carrying root travel.
func aiSwingActor(ps *playSession) (*aiEnt, *animation.Action) {
	for _, rec := range ps.ai.order {
		en := ps.ai.ents[rec]
		if en == nil || en.act == nil || en.dead || en.act.nation != 1 {
			continue
		}
		act := clipFor(en.act, animation.ActionKey{Position: "STAND", Movement: "ATTACK", Combo: ai.ComboA})
		if act == nil {
			continue
		}
		en.act.anim.Play(act.Library, act.Clip, animation.PlayOptions{PinRoot: true})
		dx, dy := en.act.anim.RootOffset(act.Clip.DurationMs())
		if math.Hypot(float64(dx), float64(dy)) > 10 {
			return en, act
		}
	}
	return nil, nil
}

// TestAIAttackRootMotionFrameIndependent: an AI swing moves the unit by the
// clip's root travel (0x52DAA0 first branch), the same at 2 ms and 33 ms.
func TestAIAttackRootMotionFrameIndependent(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, false)
	en, act := aiSwingActor(ps)
	if en == nil {
		t.Skip("no AI actor with root travel")
	}
	a := en.act
	start, heading := a.pos, a.heading
	run := func(dt int) [3]float32 {
		a.pos, a.heading, a.mover = start, heading, nil
		a.place()
		ps.ai.playRootClip(en, act)
		ps.ai.cb.beginSwing(en.rec, 0x1C, act)
		for !a.anim.Finished() {
			a.anim.Advance(dt)
			ps.ai.aiRootMotion(en)
		}
		ps.ai.cb.endAttack(en.rec)
		return a.pos
	}
	p2, p33 := run(2), run(33)
	d := math.Hypot(float64(p2[0]-start[0]), float64(p2[1]-start[1]))
	if d < 5 {
		t.Fatalf("swing moved the unit %.1f units", d)
	}
	if e := math.Hypot(float64(p2[0]-p33[0]), float64(p2[1]-p33[1])); e > 0.5 {
		t.Fatalf("2 ms vs 33 ms lunge differ by %.2f (%v vs %v)", e, p2, p33)
	}
}

// TestAIAttackRootMotionLandsHit: an enemy swing started out of plain reach
// (90 units from the hero, facing it: the A swing misses from there without
// the lunge) lunges in and hits.
func TestAIAttackRootMotionLandsHit(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, false)
	en, _ := aiSwingActor(ps)
	if en == nil {
		t.Skip("no AI actor with root travel")
	}
	a := en.act
	a.pos = [3]float32{ps.pos[0] + 90, ps.pos[1], ps.pos[2]}
	a.heading, a.mover = 180, nil
	a.place()
	hero := ps.cb.get(int(ps.recno))
	hp := hero.hp
	en.queue.Clear()
	en.cur = nil
	ps.ai.postOrder(en.rec, ai.Order{ID: ai.OrderComboAttack, Prio: 99, P: [4]int{1}, Deadline: ps.ai.clock + 5000})
	for i := 0; i < 60 && hero.hp == hp; i++ {
		runTicks(ps, 1)
	}
	if hero.hp >= hp {
		t.Fatalf("swing from 90 units did not hit (hero hp %d, unit at %v, hero at %v)", hero.hp, a.pos, ps.pos)
	}
}

// TestKnockHopsReturnToGround: a unit knocked four times in the air lands on
// the ground under it, not on a floor raised by the hop.
func TestKnockHopsReturnToGround(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, true)
	nav := ps.mp.stage.Nav
	var v *cunit
	for _, a := range ps.mp.actors {
		cu := ps.cb.get(int(a.recno))
		if cu != nil && a.nation == 1 && nav.FindPolygon(a.pos[0], a.pos[1], a.pos[2], 0) != nil {
			v = cu
			break
		}
	}
	if v == nil {
		t.Skip("no grounded actor")
	}
	for i := 0; i < 4; i++ {
		ps.cb.knockBackDir(v, float32(90*i), 3000, 5000, 1)
		for k := 0; k < 4; k++ {
			ps.cb.tick(33)
		}
	}
	for k := 0; k < 200 && v.hopping; k++ {
		ps.cb.tick(33)
	}
	p := v.act.pos
	poly := nav.FindPolygon(p[0], p[1], p[2], 0)
	if poly == nil {
		t.Fatalf("unit off the nav mesh at %v", p)
	}
	if g := nav.PolyHeight(poly, p[0], p[1]); math.Abs(float64(p[2]-g)) > 0.5 {
		t.Fatalf("unit z %.2f, ground %.2f after the hops", p[2], g)
	}
}

// TestKnockStaysOnNavMesh: repeated strong knocks in every direction never
// carry a unit off the walkable polygons.
func TestKnockStaysOnNavMesh(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, true)
	nav := ps.mp.stage.Nav
	var v *cunit
	for _, a := range ps.mp.actors {
		cu := ps.cb.get(int(a.recno))
		if cu != nil && a.nation == 1 && nav.FindPolygon(a.pos[0], a.pos[1], a.pos[2], 0) != nil {
			v = cu
			break
		}
	}
	if v == nil {
		t.Skip("no grounded actor")
	}
	for i := 0; i < 32; i++ {
		ps.cb.knockBackDir(v, float32(45*(i%8)), 20000, 0, 1)
		for k := 0; k < 6; k++ {
			ps.cb.tick(33)
			p := v.act.pos
			if nav.FindPolygon(p[0], p[1], p[2]-v.hopZ, 0) == nil {
				t.Fatalf("knock %d left the nav mesh at %v", i, p)
			}
		}
	}
}

// unitByName is search_unit_by_name over the records (name at +0x3D,
// highest recno first).
func unitByName(sc *missionScript, name string) int {
	for n := sc.ents.Units.Slots(); n >= 1; n-- {
		u, ok := sc.ents.Units.Get(int32(n))
		if !ok {
			continue
		}
		b := u.Raw[0x3D : 0x3D+0x40]
		if i := bytes.IndexByte(b, 0); i >= 0 {
			b = b[:i]
		}
		if strings.EqualFold(string(b), name) {
			return n
		}
	}
	return 0
}
