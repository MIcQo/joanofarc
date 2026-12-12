package engine

import (
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/entities"
)

// TestHitTargetWritesByKind is 0x75D540 W5-W9 (i44 Q1): melee keeps a dead
// but existing victim target and honours the action gate; a projectile
// replaces a dead target without the gate and fills the victim's leader;
// the attacker takes the victim when its own target is gone or dead.
func TestHitTargetWritesByKind(t *testing.T) {
	cb, rt, a, v := hitSetup(t)
	rt.ps = cb.ps
	corpse := &aiEnt{rec: 98, dead: true}
	rt.ents[98] = corpse

	// Melee: a dead target still exists, so the victim keeps it.
	rt.ents[v.rec].target, rt.ents[a.rec].target = 98, 98
	cb.onHit(v, a, false, 10)
	if rt.ents[v.rec].target != 98 {
		t.Fatalf("melee victim replaced an existing dead target: %d", rt.ents[v.rec].target)
	}
	if rt.ents[a.rec].target != v.rec {
		t.Fatalf("attacker with a dead target takes the victim: %d", rt.ents[a.rec].target)
	}
	// Melee: a gone target is replaced unless the victim is attacking.
	rt.ents[v.rec].target = 77 // no such record
	v.action = 0x33
	cb.onHit(v, a, false, 10)
	if rt.ents[v.rec].target != 77 {
		t.Fatal("melee victim in SHTOUT keeps its target")
	}
	v.action = 0
	cb.onHit(v, a, false, 10)
	if rt.ents[v.rec].target != a.rec {
		t.Fatal("melee victim with a gone target takes the attacker")
	}

	// Projectile: dead target replaced, no action gate, leader filled.
	lr := cb.ps.mp.ents.Units.Add(entities.Unit{NationID: 1})
	rt.ents[int(lr)] = &aiEnt{rec: int(lr)}
	vr := cb.record(v)
	putU16(vr.Raw[:], entities.UnitOffLeader, uint16(lr))
	rt.ents[v.rec].target = 98
	v.action = 0x33
	cb.onHit(v, a, true, 5)
	if rt.ents[v.rec].target != a.rec {
		t.Fatalf("projectile victim with a dead target takes the attacker: %d", rt.ents[v.rec].target)
	}
	if rt.ents[int(lr)].target != a.rec {
		t.Fatalf("projectile: the victim's leader takes the attacker: %d", rt.ents[int(lr)].target)
	}
	// The leader keeps a dead but existing target (no dead test for it).
	rt.ents[int(lr)].target = 98
	cb.onHit(v, a, true, 5)
	if rt.ents[int(lr)].target != 98 {
		t.Fatal("leader with an existing target keeps it")
	}
}

// TestSearchTargetExistenceOnly: "T" returns the target while its record
// exists, dead or not, and whatever the hostility (0x54B480).
func TestSearchTargetExistenceOnly(t *testing.T) {
	_, rt, a, _ := hitSetup(t)
	rt.ents[98] = &aiEnt{rec: 98, dead: true}
	rt.ents[a.rec].target = 98
	if got := rt.Search(a.rec, ai.FilterTarget, 0); got != 98 {
		t.Fatalf("dead target: %d", got)
	}
	rt.ents[a.rec].target = 77
	if got := rt.Search(a.rec, ai.FilterTarget, 0); got != 0 {
		t.Fatalf("gone target: %d", got)
	}
}

// TestQueueRestartReachesExecutor: re-issuing APPROACH_ENEMY on a new target
// while it runs restarts it in place (0x4BAC60 -> 0x4378A0); a pending
// same-kind order is dropped.
func TestQueueRestartReachesExecutor(t *testing.T) {
	_, rt, a, _ := hitSetup(t)
	en := rt.ents[a.rec]
	ai.Issue(rt, a.rec, ai.OrderApproachEnemy, 1, false, 5, 60, 60, 0, 30000)
	h, _ := en.queue.Head()
	o := h
	en.cur, en.started = &o, true
	ai.Issue(rt, a.rec, ai.OrderApproachEnemy, 1, false, 6, 60, 60, 0, 30000)
	if !en.cur.Restart || en.cur.P[0] != 6 || en.queue.Len() != 1 {
		t.Fatalf("restart: %+v queue %+v", *en.cur, en.queue.Orders())
	}
	ai.Issue(rt, a.rec, ai.OrderMove, 0, false, 1, 2, 0, 0, 1000)
	ai.Issue(rt, a.rec, ai.OrderMove, 0, false, 9, 9, 0, 0, 1000)
	for _, q := range en.queue.Orders() {
		if q.ID == ai.OrderMove && q.P[0] != 1 {
			t.Fatal("a pending same-kind order must be dropped, not refreshed")
		}
	}
}

// TestBattleMusicLineOfSight: the director's search 0x54B480 has the 'E'
// line-of-sight filter, so a hostile behind a blocker starts no battle music.
func TestBattleMusicLineOfSight(t *testing.T) {
	cb, a, _ := synthetic(t)
	ps := cb.ps
	ps.cb = cb
	a.class = 2
	a.act.pos = [3]float32{100, 0, 0}
	hero := cb.get(int(ps.recno))
	if !ps.enemyInBattleRange(hero, 1500) {
		t.Fatal("visible enemy in range")
	}
	ps.ai = &aiRuntime{cb: cb, ents: map[int]*aiEnt{
		hero.rec: {rec: hero.rec}, a.rec: {rec: a.rec},
	}}
	ps.ai.los = func(x, y *aiEnt) bool { return false }
	if ps.enemyInBattleRange(hero, 1500) {
		t.Fatal("an enemy out of sight must not count")
	}
	ps.ai.los = nil
	if !ps.enemyInBattleRange(hero, 1500) {
		t.Fatal("no obstacle model: every ray is clear")
	}
}
