package engine

import (
	"testing"

	"joanofarc/internal/ai"
)

// TestOrderPreemptGate: a running TURN is not replaced by a higher-priority
// SHIFT before its deadline (0x4BB3E0 order 0x0A) and finishes first; a
// running APPROACH_ENEMY is replaced at once and cancelled [C i42 2.1]. Same
// outcome at 2 ms and 33 ms frames.
func TestOrderPreemptGate(t *testing.T) {
	t.Parallel()
	for _, dt := range []int{2, 33} {
		ps, a, en := orderActor(t)
		a.heading, a.mover = 0, nil
		ai.Issue(ps.ai, en.rec, ai.OrderTurn, 1, false, 90, 0, 0, 0, 1000)
		drive(ps, dt, 100)
		ai.Issue(ps.ai, en.rec, ai.OrderShift, 3, false, 1, 0, 0, 0, 1500)
		drive(ps, dt, 200)
		if en.cur == nil || en.cur.ID != ai.OrderTurn {
			t.Fatalf("dt %d: TURN must keep running, cur %+v", dt, en.cur)
		}
		drive(ps, dt, 1700)
		if ps.ai.Executed[ai.OrderTurn] != 1 || ps.ai.Executed[ai.OrderShift] != 1 {
			t.Fatalf("dt %d: executed %v", dt, ps.ai.Executed)
		}

		ps, a, en = orderActor(t)
		a.mover = nil
		ai.Issue(ps.ai, en.rec, ai.OrderApproachEnemy, 1, false, ps.ai.hero, 100, 100, 0, 30000)
		drive(ps, dt, 100)
		if en.cur == nil || en.cur.ID != ai.OrderApproachEnemy {
			t.Fatalf("dt %d: approach not running: %+v", dt, en.cur)
		}
		ai.Issue(ps.ai, en.rec, ai.OrderShift, 3, false, 1, 0, 0, 0, 1500)
		drive(ps, dt, 2*dt)
		if en.cur == nil || en.cur.ID != ai.OrderShift || en.queue.Has(ai.OrderApproachEnemy) {
			t.Fatalf("dt %d: approach must be pre-empted and cancelled: cur %+v queue %v", dt, en.cur, en.queue.Orders())
		}
	}
}

// TestAtkBumpGateAndMission: +0x2DF grows for an AI-run victim (+0x102): every
// spawned unit, row or not, and the hero only in RTS mode [C i34 1.7]; the
// mission number feeds ScenarioIndex [C i34 1.5].
func TestAtkBumpGateAndMission(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, false)
	rt := ps.ai
	a := enemyNearHero(t, ps, 300)
	en := rt.ents[int(a.recno)]
	en.hasRow, en.aiID = false, 0
	s0 := en.seed
	rt.bumpAtk(&cunit{rec: en.rec}, 10, true)
	if en.seed != s0+10 {
		t.Errorf("unit without an AI row is bumped: %d -> %d", s0, en.seed)
	}
	h := rt.ents[rt.hero]
	h0 := h.seed
	ps.rts.Active = false
	rt.bumpAtk(&cunit{rec: rt.hero, hero: true}, 10, true)
	if h.seed != h0 {
		t.Error("player-run hero is not bumped")
	}
	ps.rts.Active = true
	rt.bumpAtk(&cunit{rec: rt.hero, hero: true}, 10, true)
	ps.rts.Active = false
	rt.bumpAtk(&cunit{rec: rt.hero, hero: true}, 10, false)
	if h.seed != h0+20 {
		t.Errorf("RTS hero and the 0x4000 path bump: %d -> %d", h0, h.seed)
	}
	if got := rt.ScenarioIndex(); got != 1 {
		t.Errorf("ScenarioIndex = %d want mission 1", got)
	}
}
