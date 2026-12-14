package engine

import (
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/animation"
)

// shooterOf returns a mission-1 AI actor with SHTLOAD, SHTIDLE and SHTOUT
// clips and a ranged value.
func shooterOf(t *testing.T, ps *playSession) *aiEnt {
	t.Helper()
	for _, rec := range ps.ai.order {
		en := ps.ai.ents[rec]
		cu := ps.cb.get(rec)
		if en.act == nil || cu == nil || cu.ranged == 0 {
			continue
		}
		if clipFor(en.act, animation.ActionKey{Movement: "SHTLOAD"}) != nil &&
			clipFor(en.act, animation.ActionKey{Movement: "SHTIDLE"}) != nil &&
			clipFor(en.act, animation.ActionKey{Movement: "SHTOUT"}) != nil {
			return en
		}
	}
	t.Skip("no shooter with the shot clips")
	return nil
}

// runShot gives en a SHOOT order at the hero (p1 = 1) and steps the order
// executor, the shot chain and the clip at dt ms. It returns the moves seen
// in order and the elapsed ms at which the shot left (-1 none).
func runShot(t *testing.T, dt int) ([]string, int, int) {
	_, ps := bootPlay(t, 1, false)
	rt := ps.ai
	en := shooterOf(t, ps)
	hero := rt.ents[rt.hero]
	// Face the hero exactly, 600 units ahead.
	o := ps.mp.stage.Origin
	p := en.act.pos
	en.act.heading = 0
	en.act.mover = nil
	placeHeroAt(ps, [3]float32{p[0] + o[0] + 600, p[1] + o[1], p[2]}, 180)
	en.queue.Clear()
	en.cur = nil
	en.queue.Add(ai.Order{ID: ai.OrderShoot, Prio: 3, P: [4]int{1, hero.rec}, Deadline: rt.clock + 1500})
	var moves []string
	fired, shots0 := -1, rt.cb.Shots
	for el := 0; el < 8000; el += dt {
		rt.dt = dt
		rt.clock += uint32(dt)
		rt.stepShot(en)
		if _, ok := en.queue.Head(); ok {
			rt.execute(en)
		}
		if m := en.shot.move; m != "" && (len(moves) == 0 || moves[len(moves)-1] != m) {
			moves = append(moves, m)
		}
		if fired < 0 && rt.cb.Shots > shots0 {
			fired = el
		}
		if en.started == false && en.cur == nil && fired >= 0 && en.shot.move == "" {
			break
		}
		en.act.anim.Advance(dt)
	}
	return moves, fired, rt.Executed[ai.OrderShoot]
}

// 0x4BD090 / 0x7C7AB0: an AI SHOOT starts SHTLOAD, runs SHTIDLE then SHTOUT
// (SHTLOAD2 first for a crossbow), releases the shot inside SHTOUT and ends
// the order once the chain is done; the release time is the same at 2 ms
// and 33 ms frames up to one frame per chain step.
func TestPlayAIShootRunsLoadChain(t *testing.T) {
	t.Parallel()
	m33, f33, done := runShot(t, 33)
	if len(m33) < 3 || m33[0] != "SHTLOAD" || m33[len(m33)-1] != "SHTOUT" && m33[len(m33)-1] != "SHTOUTH" {
		t.Fatalf("chain %v", m33)
	}
	if f33 < 0 || done != 1 {
		t.Fatalf("shot left at %d, SHOOT done %d", f33, done)
	}
	m2, f2, _ := runShot(t, 2)
	t.Logf("chain %v release %d ms (33 ms) / %d ms (2 ms)", m33, f33, f2)
	if len(m2) != len(m33) {
		t.Fatalf("chain differs: %v vs %v", m2, m33)
	}
	if d := f33 - f2; d < -2 || d > 33*len(m33) {
		t.Fatalf("release at %d ms (33 ms frames) vs %d ms (2 ms frames)", f33, f2)
	}
}

// 0x4BD090: a target outside +-10 degrees of the facing makes the order
// wait without starting SHTLOAD.
func TestPlayAIShootWaitsForFacing(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, false)
	rt := ps.ai
	en := shooterOf(t, ps)
	hero := rt.ents[rt.hero]
	o := ps.mp.stage.Origin
	p := en.act.pos
	en.act.heading = 90 // hero at +X: 90 degrees off
	en.act.mover = nil
	placeHeroAt(ps, [3]float32{p[0] + o[0] + 600, p[1] + o[1], p[2]}, 180)
	en.queue.Clear()
	en.cur = nil
	en.queue.Add(ai.Order{ID: ai.OrderShoot, Prio: 3, P: [4]int{1, hero.rec}, Deadline: rt.clock + 1500})
	for i := 0; i < 10; i++ {
		rt.dt = 33
		rt.execute(en)
	}
	if en.shot.move != "" || en.started {
		t.Fatalf("started off-facing: move %q", en.shot.move)
	}
}
