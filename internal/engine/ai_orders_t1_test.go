package engine

import (
	"math"
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/animation"
	"joanofarc/internal/physics"
)

// drive ticks the AI runtime (and the unit animation) for ms of game time in
// dt-sized frames.
func drive(ps *playSession, dt, ms int) {
	for t := 0; t < ms; t += dt {
		ps.mp.advanceUnits(dt)
		ps.ai.tick(dt)
		ps.cb.tick(dt)
	}
}

// orderActor returns a hostile AI soldier moved 600 units from the hero with
// its own think disabled, so only the hand-issued orders run.
func orderActor(t *testing.T) (*playSession, *missionActor, *aiEnt) {
	_, ps := bootPlay(t, 1, false)
	a := enemyNearHero(t, ps, 600)
	en := ps.ai.ents[int(a.recno)]
	en.hasRow = false
	return ps, a, en
}

func TestShiftExecutorMovesSidewaysAndIsFrameIndependent(t *testing.T) {
	t.Parallel()
	var dist [2]float64
	for i, dt := range []int{2, 33} {
		ps, a, en := orderActor(t)
		if clipFor(a, animation.ActionKey{Movement: "MOVE_L"}) == nil {
			t.Skip("actor has no MOVE_L clip")
		}
		a.heading = 0
		a.mover = nil
		start := a.pos
		ai.Issue(ps.ai, en.rec, ai.OrderShift, 1, false, 1, 0, 0, 0, 1500)
		drive(ps, dt, 2000)
		if ps.ai.Executed[ai.OrderShift] != 1 || en.queue.Len() != 0 {
			t.Fatalf("dt %d: shift not completed: %v", dt, ps.ai.Executed)
		}
		dx, dy := float64(a.pos[0]-start[0]), float64(a.pos[1]-start[1])
		if dy <= 1 || math.Abs(dx) > math.Abs(dy)*0.3 {
			t.Fatalf("dt %d: shift left of heading 0 should move +Y, got (%.1f, %.1f)", dt, dx, dy)
		}
		dist[i] = math.Hypot(dx, dy)
	}
	if math.Abs(dist[0]-dist[1]) > 0.15*dist[0]+float64(physics.UnitsPerTick(5, 33)) {
		t.Fatalf("shift distance differs across frame lengths: %.1f vs %.1f", dist[0], dist[1])
	}
}

func TestTurnExecutorRotatesWithinDeadline(t *testing.T) {
	t.Parallel()
	var final [2]float32
	for i, dt := range []int{2, 33} {
		ps, a, en := orderActor(t)
		a.heading, a.mover = 0, nil
		ai.Issue(ps.ai, en.rec, ai.OrderTurn, 1, false, 90, 0, 0, 0, 1000)
		drive(ps, dt, 200) // 6 deg per 33 ms: not done yet
		if ps.ai.Executed[ai.OrderTurn] != 0 || a.heading <= 20 || a.heading >= 80 {
			t.Fatalf("dt %d: mid-turn heading %.1f executed %v", dt, a.heading, ps.ai.Executed)
		}
		drive(ps, dt, 800)
		if ps.ai.Executed[ai.OrderTurn] != 1 {
			t.Fatalf("dt %d: turn not finished (heading %.1f)", dt, a.heading)
		}
		final[i] = a.heading
		if math.Abs(float64(a.heading)-90) > 2.5 {
			t.Fatalf("dt %d: final heading %.1f", dt, a.heading)
		}
	}
	// A turn that cannot finish by the deadline is dropped by the queue.
	ps, a, en := orderActor(t)
	a.heading, a.mover = 0, nil
	ai.Issue(ps.ai, en.rec, ai.OrderTurn, 1, false, 180, 0, 0, 0, 200)
	drive(ps, 33, 400)
	if en.queue.Len() != 0 || math.Abs(float64(wrap180(a.heading))) > 60 {
		t.Fatalf("deadline: len %d heading %.1f", en.queue.Len(), a.heading)
	}
}

func TestComboChainPlaysEachLetter(t *testing.T) {
	t.Parallel()
	for _, dt := range []int{2, 33} {
		ps, a, en := orderActor(t)
		for _, c := range []string{"A", "AA"} {
			if clipFor(a, animation.ActionKey{Position: "STAND", Movement: "ATTACK", Combo: c}) == nil {
				t.Skip("actor lacks the A/AA rows")
			}
		}
		rt := ps.ai
		ai.Issue(rt, en.rec, ai.OrderComboAttack, 2, false, rt.ComboID(ai.ComboAA), 0, 0, 0, 5000)
		maxStep, swings := 0, 0
		lastStart := uint32(0)
		for i := 0; i < 3000/dt; i++ {
			ps.mp.advanceUnits(dt)
			rt.tick(dt)
			ps.cb.tick(dt)
			maxStep = max(maxStep, en.comboStep)
			if en.comboStep > 0 && en.comboStart != lastStart {
				swings++
				lastStart = en.comboStart
			}
		}
		if rt.Executed[ai.OrderComboAttack] != 1 || en.queue.Len() != 0 {
			t.Fatalf("dt %d: chain not completed: %v", dt, rt.Executed)
		}
		t.Logf("dt %d: steps %d swings %d", dt, maxStep, swings)
		if maxStep < 1 || swings < 1 {
			t.Fatalf("dt %d: nothing played", dt)
		}
	}
}

func TestComboChainIsFrameLengthEquivalent(t *testing.T) {
	t.Parallel()
	var steps, swings [2]int
	for i, dt := range []int{2, 33} {
		ps, a, en := orderActor(t)
		if clipFor(a, animation.ActionKey{Position: "STAND", Movement: "ATTACK", Combo: "AA"}) == nil {
			t.Skip("no AA row")
		}
		rt := ps.ai
		ai.Issue(rt, en.rec, ai.OrderComboAttack, 2, false, rt.ComboID(ai.ComboAA), 0, 0, 0, 5000)
		last := uint32(0)
		for k := 0; k < 3000/dt; k++ {
			ps.mp.advanceUnits(dt)
			rt.tick(dt)
			steps[i] = max(steps[i], en.comboStep)
			if en.comboStep > 0 && en.comboStart != last {
				swings[i]++
				last = en.comboStart
			}
		}
	}
	if steps[0] != steps[1] || swings[0] != swings[1] {
		t.Fatalf("2 ms steps/swings %d/%d vs 33 ms %d/%d", steps[0], swings[0], steps[1], swings[1])
	}
}

func TestBlockHoldsWhileWindingUpThenHandsOffToAI(t *testing.T) {
	t.Parallel()
	ps, a, en := orderActor(t)
	rt := ps.ai
	en.hasRow = true // the hand-off needs the AI row
	tgt := rt.hero
	ai.Issue(rt, en.rec, ai.OrderBlock, 2, false, tgt, 0, 0, 0, 300)
	drive(ps, 33, 200)
	if rt.cb.actionOf(en.rec) != 0x2B {
		t.Fatalf("not guarding: %#x", rt.cb.actionOf(en.rec))
	}
	// The hero winds up an attack at the unit: the guard outlives its deadline.
	hu := rt.cb.get(rt.hero)
	a.pos = [3]float32{ps.pos[0] + 60, ps.pos[1], ps.pos[2]}
	a.place()
	ps.heading = physics.HeadingTo(ps.pos, a.pos)
	hu.action = 0x1C
	before := rt.Thinks
	drive(ps, 33, 600)
	if rt.Executed[ai.OrderBlock] != 0 || !en.queue.Has(ai.OrderBlock) {
		t.Fatalf("guard dropped while the enemy winds up: %v", rt.Executed)
	}
	hu.action = 0
	drive(ps, 33, 200)
	if rt.Executed[ai.OrderBlock] != 1 || rt.cb.actionOf(en.rec) == 0x2B {
		t.Fatalf("guard not released: %v action %#x", rt.Executed, rt.cb.actionOf(en.rec))
	}
	if rt.Thinks == before {
		t.Fatal("no immediate AI think after the block (hand-off)")
	}
}

// 0x4BF240 -> 0x501190 -> 0x4FF9F0: BLOCK starts GUARD 0x2B without a loop;
// the clip ends and the action holds (0x7C7AB0 l.277-279) until the order
// ends.
func TestBlockGuardClipPlaysOnce(t *testing.T) {
	t.Parallel()
	ps, _, _ := orderActor(t)
	rt := ps.ai
	var en *aiEnt
	var g *animation.Action
	for _, rec := range rt.cb.order { // recno order: deterministic pick
		if e := rt.ents[rec]; e != nil && !e.dead && e.act != nil {
			if g = clipFor(e.act, animation.ActionKey{Position: "STAND", Movement: "GUARD1"}); g != nil {
				en = e
				break
			}
		}
	}
	if en == nil {
		t.Skip("no actor with a GUARD1 clip")
	}
	ai.Issue(rt, en.rec, ai.OrderBlock, 2, false, 0, 0, 0, 0, 60000)
	drive(ps, 33, int(g.Clip.DurationMs())+200)
	_, c, _ := en.act.anim.Clip()
	if c.Name != g.Clip.Name || !en.act.anim.Finished() || rt.cb.actionOf(en.rec) != 0x2B {
		t.Fatalf("clip %s finished %v action %#x", c.Name, en.act.anim.Finished(), rt.cb.actionOf(en.rec))
	}
}
