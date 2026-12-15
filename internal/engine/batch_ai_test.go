package engine

import (
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/animation"
	"joanofarc/internal/physics"
	"joanofarc/internal/platform"
	"joanofarc/internal/rules"
)

func TestMissionOneBowPickupAndFlight(t *testing.T) {
	_, ps := bootPlay(t, 1, false)
	cb, sc, cu := ps.cb, ps.mp.script, ps.heroCU()
	ps.bowEnter(cu)
	if !ps.crosshair().NoAmmo {
		t.Fatal("expected empty quiver")
	}
	id := sc.unitsHost.items.IDByCode("ARROW")
	n := sc.itemQuantity(id)
	sc.spawnFloorItem(id, 1, n, ps.pos, 0, 0)
	ps.pickupScan()
	if ps.bow.phase != bowLoad || ps.crosshair().NoAmmo || (&hudRuntime{}).heroAmmo(ps) != n || sc.Side().Get(ammoKey(ps.recno)) != n {
		t.Fatalf("pickup phase %d ammo %d", ps.bow.phase, cb.ammoLeft(cu))
	}
	ps.bow.dir = [3]float32{1, 0, 0}
	ps.bowLaunch(cu)
	if cb.ammoLeft(cu) != n-1 || sc.Side().Get(ammoKey(ps.recno)) != n-1 {
		t.Fatal("wrong quantity after shooting")
	}
	sh := cb.shots[len(cb.shots)-1]
	if sh.fam != physics.FamPROJ {
		t.Fatalf("ARROW family %d", sh.fam)
	}
	z := sh.pr.Pos[2]
	sh.pr.Step(500, nil)
	mid := sh.pr.Pos[2]
	sh.pr.Step(500, nil)
	if mid <= (z+sh.pr.Pos[2])/2 || sh.orient() != sh.pr.Velocity || sh.pr.Velocity[2] >= 0 {
		t.Fatal("shot did not arc and turn downward")
	}
}

func TestMissionOneShootSurvivesHigherPriorityTurn(t *testing.T) {
	_, ps := bootPlay(t, 1, false)
	rt := ps.ai
	en := shooterOf(t, ps)
	en.act.heading = 0
	p := en.act.pos
	p[0] += 600
	placeHeroAt(ps, p, 180)
	en.queue.Clear()
	en.cur = nil
	rt.postOrder(en.rec, ai.Order{ID: ai.OrderShoot, Prio: 3, P: [4]int{1, rt.hero}, Deadline: rt.clock + 5000})
	rt.execute(en)
	rt.postOrder(en.rec, ai.Order{ID: ai.OrderTurn, Prio: 5, P: [4]int{90}, Deadline: rt.clock + 6000})
	for i := 0; i < 150 && rt.cb.Shots == 0; i++ {
		rt.dt = 33
		rt.clock += 33
		en.act.anim.Advance(33)
		rt.stepShot(en)
		rt.execute(en)
	}
	if rt.cb.Shots != 1 || rt.cb.shots[0].fam != physics.FamPROJ {
		t.Fatalf("shots %d", rt.cb.Shots)
	}
}

func TestMissionOneEnergyAgainstKnockedInfantry(t *testing.T) {
	_, ps := bootPlay(t, 1, false)
	settle(ps)
	for i := 0; i < 2000 && ps.cutActive(); i++ {
		runTicks(ps, 1)
	}
	grantSkill(t, ps, "ENERGY_ATTACK_UP")
	h := ps.heroCU()
	h.maxE, h.ep, h.maxH, h.hp = 100, 100, 100, 100
	v := ps.cb.get(int(enemyNearHero(t, ps, 60).recno))
	ps.cb.knockDown(v, ps.pos, 3000)
	if !rules.InDownState(v.action) {
		t.Fatal("failed to knock down infantry")
	}
	hp := v.hp
	in := keys(platform.KeyQ, platform.KeyW)
	in.KeysPressed[platform.KeyQ], in.KeysPressed[platform.KeyW] = true, true
	ps.feed(in)
	ps.mp.advanceUnits(33)
	ps.tick(33)
	ps.feed(keys())
	if h.action != 0x1e {
		t.Fatalf("skill refused action %x cut %v cam %v", h.action, ps.cutActive(), ps.cam.Mode)
	}
	for i := 0; i < 42 && v.hp >= hp; i++ {
		if !rules.InDownState(v.action) {
			t.Fatalf("already stood up %x", v.action)
		}
		ps.mp.advanceUnits(33)
		ps.tick(33)
	}
	if v.hp > 0 && !rules.InDownState(v.action) {
		t.Fatalf("target left knockdown on impact, action %x", v.action)
	}
	if v.hp >= hp {
		t.Fatalf("no damage on downed infantry hp %d action %x hero %x swing %+v", hp, v.action, h.action, h.sw)
	}
}

func TestMissionOneComboOutlivesDeadline(t *testing.T) {
	_, ps := bootPlay(t, 1, false)
	rt := ps.ai
	infantry := enemyNearHero(t, ps, 400)
	actors := []*missionActor{infantry}
	for _, a := range ps.mp.actors {
		if a.nation == ps.heroCU().nation && a.recno != ps.recno && rt.ents[int(a.recno)] != nil && clipFor(a, animation.ActionKey{Position: "STAND", Movement: "ATTACK", Combo: "A"}) != nil {
			actors = append(actors, a)
			break
		}
	}
	if len(actors) < 2 {
		t.Fatal("missing Mission 1 companion")
	}
	for _, a := range actors {
		en := rt.ents[int(a.recno)]
		en.queue.Clear()
		en.cur = nil
		en.hasRow = false
		rt.postOrder(en.rec, ai.Order{ID: ai.OrderComboAttack, Prio: 3, Deadline: rt.clock + 34})
		rt.tick(33)
		if rt.cb.actionOf(en.rec) != 0x1c {
			t.Fatalf("no opening strike for %d", en.rec)
		}
		for i := 0; i < 80; i++ {
			a.anim.Advance(33)
			rt.tick(33)
		}
		if !rt.moveReady(en) || rt.cb.get(en.rec).sw != nil {
			t.Fatalf("unit %d stranded after expired combo, action %x", en.rec, rt.cb.actionOf(en.rec))
		}
	}
}
