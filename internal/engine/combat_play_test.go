package engine

import (
	"fmt"
	"os"
	"testing"

	"joanofarc/internal/animation"
	"joanofarc/internal/engine/rng"
	"joanofarc/internal/entities"
	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
)

// synthetic builds a combatSim with a hero (French) and two actors without
// clips, so the state machine runs on fixed numbers (no game data needed).
func synthetic(t *testing.T) (*combatSim, *cunit, *cunit) {
	t.Helper()
	ents := entities.NewWorldEntities()
	ps := &playSession{mp: &missionPreview{ents: ents}, hero: &actorPreview{}}
	hr := ents.Units.Add(entities.Unit{NationID: 2})
	ps.recno = hr
	cb := &combatSim{ps: ps, rng: rng.New(7), units: map[int]*cunit{}, hero: int(hr), diffD: 1,
		dc: rules.DamageConsts{StrDam: 3, DexDam: 1, AmrDef: 1, MorNor: 50, FAttack: 130, FDefend: 70,
			FallS: 800, FallE: 2400, DistP: 0.5, AmrExDef: 0.5, SieUDam: 1.5, BlockAng: 70},
		cc: rules.CombatConsts{TFallF: 6000, VFallF: 3000, FFallR: 250, ArrFall: 25, FellDur: 2500, InvcDur: 6000, DefFall: 0.2}}
	mk := func(rec int, nation int16, x float32, hero bool) *cunit {
		cu := &cunit{rec: rec, hero: hero, nation: nation, hp: 50, maxH: 50, str: 7, def: 5, morale: 70, weapon: 40,
			radius: 15, height: 78, stability: 100, anim: animation.NewAnimator(animation.NewRig(nil, 1))}
		if !hero {
			cu.act = &missionActor{recno: int32(rec), pos: [3]float32{x, 0, 0}}
		}
		cb.units[rec] = cu
		cb.order = append(cb.order, rec)
		return cu
	}
	e1 := ents.Units.Add(entities.Unit{NationID: 1})
	e2 := ents.Units.Add(entities.Unit{NationID: 1})
	mk(int(hr), 2, 0, true)
	a := mk(int(e1), 1, 50, false)
	v := mk(int(e2), 2, 80, false) // French: hostile to a
	a.act.heading = 0              // faces +X
	v.act.heading = 180
	return cb, a, v
}

func TestMeleeHitKnockdownStandUpAndDeath(t *testing.T) {
	cb, a, v := synthetic(t)
	hs := &animation.HitScript{}
	hs.StartTime, hs.EndTime, hs.Range = 0, 1000, 100
	hs.StartHorizontalAngle, hs.EndHorizontalAngle = -90, 90
	hs.StartVerticalAngle, hs.EndVerticalAngle = -90, 90
	hs.AttackForce, hs.VerticalAttackForce = 100, 100
	a.sw, a.action = &swing{action: 0x1C, hit: hs, dmg: 2, done: map[int]bool{}}, 0x1C
	cb.tick(33)
	if v.hp >= 50 || cb.Hits != 1 {
		t.Fatalf("no hit: hp=%d hits=%d", v.hp, cb.Hits)
	}
	if want := 50 - cb.dc.MeleeDamage(cb.fighter(a, 2), cb.fighter(v, 0), 1); v.hp != want {
		t.Fatalf("hp %d want %d", v.hp, want)
	}
	if v.action != 0x23 || v.stability != 100-(200/250) {
		t.Fatalf("reaction %#x stability %d", v.action, v.stability)
	}
	cb.tick(33) // clip-less reaction ends; once per swing
	if cb.Hits != 1 || v.action != 0 {
		t.Fatalf("second hit or stuck reaction: hits=%d action=%#x", cb.Hits, v.action)
	}
	// Heavy force: immediate knock-down, lock 500..2999, stand-up after it.
	v.hp, a.sw = 1000, &swing{action: 0x1C, done: map[int]bool{}, hit: &animation.HitScript{}}
	*a.sw.hit = *hs
	a.sw.hit.AttackForce = 6000
	cb.tick(33)
	if v.action != rules.ActionKnockDn || v.lock < 500 || v.lock > 2999 {
		t.Fatalf("knockdown: action %#x lock %d", v.action, v.lock)
	}
	a.sw = nil
	for i := 0; i < 120 && v.action != 0; i++ {
		cb.tick(33)
	}
	if v.action != 0 || v.stability != 100 {
		t.Fatalf("never stood up: action %#x", v.action)
	}
	// Killed while down: DIE is deferred to the end of the lock.
	cb.knockDown(v, cb.pos(a), 0)
	v.hp = 0
	cb.afterDamage(v, a)
	if v.action != rules.ActionKnockDn || !cb.dead(v.rec) {
		t.Fatalf("down+dead action %#x", v.action)
	}
	for i := 0; i < 120 && v.action != rules.ActionDie; i++ {
		cb.tick(33)
	}
	if v.action != rules.ActionDie {
		t.Fatal("corpse never died")
	}
	if cb.hostile(a, a) || !cb.hostile(a, v) {
		t.Fatal("hostility")
	}
}

func TestBlockAndInvincibility(t *testing.T) {
	cb, a, v := synthetic(t)
	hs := &animation.HitScript{}
	hs.EndTime, hs.Range, hs.StartHorizontalAngle, hs.EndHorizontalAngle = 1000, 100, -90, 90
	hs.StartVerticalAngle, hs.EndVerticalAngle = -90, 90
	a.sw, a.action = &swing{action: 0x1C, hit: hs, dmg: 100, done: map[int]bool{}}, 0x1C
	v.action = 0x2B // guarding, facing the attacker
	cb.tick(33)
	if v.hp != 50 || cb.Blocks != 1 {
		t.Fatalf("block failed hp=%d blocks=%d", v.hp, cb.Blocks)
	}
	v.action, v.invinc = 0, 6000
	a.sw = &swing{action: 0x1C, hit: hs, dmg: 100, done: map[int]bool{}}
	cb.tick(33)
	if v.hp != 50 {
		t.Fatal("invincible unit was hurt")
	}
}

func TestArrowHitAndDeterminism(t *testing.T) {
	run := func() (int, int) {
		cb, a, v := synthetic(t)
		cb.arw = resources.ProjectileParams{TL: 30000, M: 0.1, FC: 15, GL: 1, ZE: 20}
		a.ranged, a.dex = 100, 4
		v.act.pos = [3]float32{300, 0, 0}
		if !cb.shoot(a.rec, v.rec) {
			t.Fatal("shoot refused")
		}
		for i := 0; i < 90 && cb.ArrowHits == 0; i++ {
			cb.tick(33)
		}
		return v.hp, cb.ArrowHits
	}
	hp1, h1 := run()
	hp2, h2 := run()
	if hp1 != hp2 || h1 != h2 {
		t.Fatal("non-deterministic")
	}
	t.Logf("arrow hits=%d hp=%d", h1, hp1)
	if h1 != 1 || hp1 >= 50 {
		t.Fatalf("arrow did not hit: hits=%d hp=%d", h1, hp1)
	}
}

// TestPlayFightDeterministic runs the real population with AI and combat twice
// (needs the game data) and compares HP and positions.
func TestPlayFightDeterministic(t *testing.T) {
	if d := os.Getenv("JOA_DATA_DIR"); d == "" {
		t.Skip("JOA_DATA_DIR not set")
	} else if _, err := os.Stat(d); err != nil {
		t.Skip("game data not available")
	}
	var dig [2]string
	for i := range dig {
		_, ps := bootPlay(t, 1, false)
		runTicks(ps, 900)
		h := aiDigest(ps)
		for _, rec := range ps.cb.order {
			h += fmt.Sprintf("|%d:%d:%#x", rec, ps.cb.units[rec].hp, ps.cb.units[rec].action)
		}
		dig[i] = h
		t.Logf("hits=%d blocks=%d kills=%d knockdowns=%d shots=%d arrowhits=%d", ps.cb.Hits, ps.cb.Blocks, ps.cb.Kills, ps.cb.Knockdowns, ps.cb.Shots, ps.cb.ArrowHits)
	}
	if dig[0] != dig[1] {
		t.Fatal("combat is not deterministic")
	}
}
