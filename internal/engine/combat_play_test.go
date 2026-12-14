package engine

import (
	"fmt"
	"os"
	"testing"

	"joanofarc/internal/animation"
	"joanofarc/internal/engine/rng"
	"joanofarc/internal/entities"
	"joanofarc/internal/physics"
	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
)

// synthetic builds a combatSim with a hero (French) and two actors without
// clips, so the state machine runs on fixed numbers (no game data needed).
func synthetic(t *testing.T) (*combatSim, *cunit, *cunit) {
	t.Helper()
	ents := entities.NewWorldEntities()
	ps := &playSession{mp: &missionPreview{ents: ents}, hero: &actorPreview{}}
	ps.hero.unit.TriggerMask = 0x401
	hr := ents.Units.Add(entities.Unit{NationID: 2})
	ps.recno = hr
	cb := &combatSim{ps: ps, rng: rng.New(7), units: map[int]*cunit{}, hero: int(hr), diffD: 1,
		dc: rules.DamageConsts{StrDam: 3, DexDam: 1, AmrDef: 1, MorNor: 50, FAttack: 130, FDefend: 70,
			FallS: 800, FallE: 2400, DistP: 0.5, AmrExDef: 0.5, SieUDam: 1.5, BlockAng: 70},
		cc: rules.CombatConsts{TFallF: 6000, VFallF: 3000, FFallR: 250, ArrFall: 25, FellDur: 2500, InvcDur: 6000, DefFall: 0.2}}
	// The engine clock as the original starts it (timeGetTime, never 0).
	cb.sysClock = NewClock()
	cb.sysClock.Seed(5_000_000)
	mk := func(rec int, nation int16, x float32, hero bool) *cunit {
		cu := &cunit{rec: rec, hero: hero, nation: nation, hp: 50, maxH: 50, str: 7, def: 5, morale: 70, weapon: 40,
			radius: 15, height: 78, stability: 100, anim: animation.NewAnimator(animation.NewRig(nil, 1))}
		if !hero {
			cu.act = &missionActor{recno: int32(rec), pos: [3]float32{x, 0, 0}}
			cu.act.unit.TriggerMask = 0x401 // TRIGGER_ATTACK | TRIGGER_DOWN_ATTACK (type +0x11C)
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
	af := cb.fighter(a, 2)
	af.K1 = rules.MeleeK1(0x1C)
	if want := 50 - cb.dc.MeleeDamage(af, cb.fighter(v, 0), 1, 0); v.hp != want {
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
	a.sw.dmg = 2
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
	t.Parallel()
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

func swingHS(start, rng int) *animation.HitScript {
	hs := &animation.HitScript{}
	hs.StartTime, hs.Range = start, float32(rng)
	hs.StartHorizontalAngle, hs.EndHorizontalAngle = -90, 90
	hs.StartVerticalAngle, hs.EndVerticalAngle = 0, 0 // vertical angles must not matter
	hs.AttackForce, hs.VerticalAttackForce = 3000, 500
	return hs
}

// The melee event fires once at StartTime; a victim out of range at that
// instant is never hit by the swing, even if it walks in later.
func TestMeleeOneShotAtStartTime(t *testing.T) {
	cb, a, v := synthetic(t)
	a.sw, a.action = &swing{action: 0x1C, hit: swingHS(100, 100), dmg: 5, done: map[int]bool{}}, 0x1C
	cb.tick(33)
	if cb.Hits != 0 {
		t.Fatal("hit before StartTime")
	}
	a.anim.Play(nil, animation.Clip{}, animation.PlayOptions{Loop: true})
	a.anim.Advance(100)
	v.act.pos = [3]float32{400, 0, 0} // out of range at the event instant
	cb.tick(33)
	if cb.Hits != 0 || !a.sw.fired {
		t.Fatalf("event must run once and miss: hits=%d fired=%v", cb.Hits, a.sw.fired)
	}
	v.act.pos = [3]float32{80, 0, 0}
	cb.tick(33)
	if cb.Hits != 0 {
		t.Fatal("swing hit a unit that was out of range at StartTime")
	}
}

// Range includes the weapon range; the vertical cone angles are ignored; a
// swing is void once the attacker left its attack action.
func TestMeleeWeaponRangeAndVoidSwing(t *testing.T) {
	cb, a, v := synthetic(t)
	v.act.pos = [3]float32{190, 0, 0}
	a.sw, a.action = &swing{action: 0x1C, hit: swingHS(0, 100), dmg: 5, done: map[int]bool{}}, 0x1C
	cb.tick(33)
	if cb.Hits != 0 {
		t.Fatal("hit beyond Range")
	}
	a.wrange = 50
	a.sw = &swing{action: 0x1C, hit: swingHS(0, 100), dmg: 5, done: map[int]bool{}}
	v.act.pos = [3]float32{190, 0, 60} // 3D distance 152.3 > 150
	cb.tick(33)
	if cb.Hits != 0 {
		t.Fatal("3D distance must count")
	}
	v.act.pos = [3]float32{190, 0, 30} // 143 inside 150; vertical angle is outside [0,0]
	a.sw = &swing{action: 0x1C, hit: swingHS(0, 100), dmg: 5, done: map[int]bool{}}
	cb.tick(33)
	if cb.Hits != 1 {
		t.Fatalf("weapon range + horizontal-only cone: hits=%d", cb.Hits)
	}
	v.hp = 50
	a.action = 0 // left the attack action
	a.sw = &swing{action: 0x1C, hit: swingHS(0, 100), dmg: 5, done: map[int]bool{}}
	cb.tick(33)
	if cb.Hits != 1 {
		t.Fatal("void swing dealt damage")
	}
}

func TestFlinchOnlyFor1CAnd49AndKnockBack(t *testing.T) {
	for _, tc := range []struct {
		action int
		flinch bool
	}{{0x1C, true}, {0x49, true}, {0x1D, false}, {0x46, false}, {0x08, false}} {
		cb, a, v := synthetic(t)
		a.sw, a.action = &swing{action: tc.action, hit: swingHS(0, 100), dmg: 5, done: map[int]bool{}}, tc.action
		cb.tick(33)
		if cb.Hits != 1 {
			t.Fatalf("%#x: no hit", tc.action)
		}
		if got := v.action == 0x23; got != tc.flinch {
			t.Errorf("%#x: flinch=%v want %v (action %#x)", tc.action, got, tc.flinch, v.action)
		}
		// F=3000 on mass 60 held 100 ms: 5 m/s horizontal.
		if !v.knock.Active() || v.knock.Vel[0] != 5 || v.knock.RemainingMs != 100-33 && v.knock.RemainingMs != 100 {
			t.Errorf("%#x: knock %+v", tc.action, v.knock)
		}
	}
	if want := physics.ForceVelocity([3]float32{3000, 0, 500}, 60, 100); want[0] != 5 {
		t.Fatalf("ForceVelocity %v", want)
	}
}

func TestEnergyKnockdownCoinAndStability(t *testing.T) {
	downs := 0
	for seed := uint32(1); seed <= 40; seed++ {
		cb, a, v := synthetic(t)
		cb.rng = rng.New(seed)
		a.sw, a.action = &swing{action: 0x1E, hit: swingHS(0, 100), dmg: 5, done: map[int]bool{}}, 0x1E
		cb.tick(33)
		if v.action == 0x23 {
			t.Fatal("energy attacks do not flinch")
		}
		if rules.InDownState(v.action) {
			downs++
		}
	}
	if downs == 0 || downs == 40 {
		t.Fatalf("energy knock-down must be a coin flip, got %d/40", downs)
	}
}

func TestGuardOnlyBlocksListedActionsNoRoll(t *testing.T) {
	for act, blocked := range map[int]bool{0x2B: true, 0x2C: false, 0x2D: true} {
		cb, a, v := synthetic(t)
		a.sw, a.action = &swing{action: 0x1C, hit: swingHS(0, 100), dmg: 5, done: map[int]bool{}}, 0x1C
		v.action = act
		cb.tick(33)
		if (cb.Blocks == 1) != blocked || (v.hp == 50) != blocked {
			t.Errorf("action %#x: blocks=%d hp=%d", act, cb.Blocks, v.hp)
		}
	}
	// Attacked from behind: no block.
	cb, a, v := synthetic(t)
	a.sw, a.action = &swing{action: 0x1C, hit: swingHS(0, 100), dmg: 5, done: map[int]bool{}}, 0x1C
	v.action, v.act.heading = 0x2B, 0
	cb.tick(33)
	if cb.Blocks != 0 || v.hp == 50 {
		t.Fatal("guard blocked from behind")
	}
}

func TestDownedAndUntouchable(t *testing.T) {
	cb, a, v := synthetic(t)
	// Light 'A' cannot hit a downed unit, a heavy swing can.
	v.action, v.lock = 0x40, 5000
	a.sw, a.action = &swing{action: 0x1C, light: true, hit: swingHS(0, 100), dmg: 5, done: map[int]bool{}}, 0x1C
	cb.tick(33)
	if cb.Hits != 0 {
		t.Fatal("light hit a downed unit")
	}
	a.sw = &swing{action: 0x1C, hit: swingHS(0, 100), dmg: 5, done: map[int]bool{}}
	cb.tick(33)
	if cb.Hits != 1 {
		t.Fatal("heavy swing must hit a downed unit")
	}
	// DOWN attack only on downed victims, once, with a 50..100 pierce roll.
	cb2, a2, v2 := synthetic(t)
	a2.sw, a2.action = &swing{action: 0x22, hit: swingHS(0, 100), dmg: 5, done: map[int]bool{}}, 0x22
	cb2.tick(33)
	if cb2.Hits != 0 {
		t.Fatal("DOWN attack hit a standing unit")
	}
	v2.action, v2.lock = 0x40, 5000
	a2.sw = &swing{action: 0x22, hit: swingHS(0, 100), dmg: 5, done: map[int]bool{}}
	cb2.tick(33)
	if cb2.Hits != 1 || !v2.downHit {
		t.Fatal("DOWN attack missed a downed unit")
	}
	a2.sw = &swing{action: 0x22, hit: swingHS(0, 100), dmg: 5, done: map[int]bool{}}
	cb2.tick(33)
	if cb2.Hits != 1 {
		t.Fatal("second DOWN attack must be refused (+0x1E1)")
	}
	// Energy/rush victims are untouchable.
	cb3, a3, v3 := synthetic(t)
	v3.action = 0x53
	a3.sw, a3.action = &swing{action: 0x1C, hit: swingHS(0, 100), dmg: 5, done: map[int]bool{}}, 0x1C
	cb3.tick(33)
	if cb3.Hits != 0 {
		t.Fatal("rushing victim was hit")
	}
}

func TestHostilityAndTier(t *testing.T) {
	cb, a, v := synthetic(t)
	n0 := &cunit{nation: 0}
	if cb.hostile(a, a) || !cb.hostile(a, v) {
		t.Fatal("same nation never hostile")
	}
	if !cb.ps.nationsHostile(0, 1) || !cb.ps.nationsHostile(1, 0) || cb.ps.nationsHostile(0, 0) {
		t.Fatal("nation 0 is hostile to every other nation for hits")
	}
	if cb.hostile(a, n0) { // 0x5094D0 needs B.nation != 0: a nation-0 shooter cannot hurt
		t.Fatal("hostile(x, nation0) must be false")
	}
	// A nation-0 shooter's arrow does nothing; a friendly arrow neither.
	sh := &shot{shooter: n0.rec}
	cb.units[n0.rec] = n0
	n0.act = &missionActor{}
	cb.arrowHit(sh, v)
	if cb.ArrowHits != 0 {
		t.Fatal("nation-0 shooter hit")
	}
	if rules.InvincibilityOnKnockdown(cb.cc, 3, 0) != 0 || rules.InvincibilityOnKnockdown(cb.cc, 4, 0) == 0 {
		t.Fatal("only GENERAL/KING (tier >= 4) get INVC_DUR")
	}
	if rankingID("CAPTAIN") != 3 || rankingID("KING") != 5 || rankingID("ARCHER") != 1 {
		t.Fatal("ranking ids")
	}
}

// The unit half of a keg blast runs 0x505650 on every unit in range whose
// type mask has TRIGGER_EXPLOSIVE_KEG_ATTACK (i56 D12): +10 to the AI attack
// chance with no +0x102 gate, none for knock-down actions, a running
// invincibility timer, out of range (planar r and |dz| <= r) or a keg without
// damage.
func TestKegBlastBumpsAttackChance(t *testing.T) {
	cb, a, v := synthetic(t)
	got := map[int]int{}
	cb.onBlast = func(u *cunit) { got[u.rec] += 10 }
	cb.kegUnitBlast([3]float32{60, 0, 0}, 200, 40)
	if len(got) != 0 {
		t.Fatalf("no unit has the keg trigger bit: %v", got)
	}
	cb.ps.hero.unit.TriggerMask = kegTrigger
	a.act.unit.TriggerMask, v.act.unit.TriggerMask = kegTrigger|1, kegTrigger
	cb.kegUnitBlast([3]float32{60, 0, 0}, 200, 40)
	if got[a.rec] != 10 || got[v.rec] != 10 || got[cb.hero] != 10 {
		t.Fatalf("all three in range bump: %v", got)
	}
	got = map[int]int{}
	a.action, v.invinc = 0x40, 500
	cb.kegUnitBlast([3]float32{60, 0, 0}, 200, 40)
	if got[a.rec] != 0 || got[v.rec] != 0 || got[cb.hero] != 10 {
		t.Fatalf("gates: %v", got)
	}
	got = map[int]int{}
	cb.kegUnitBlast([3]float32{1000, 0, 0}, 200, 40)
	cb.kegUnitBlast([3]float32{60, 0, 0}, 200, 0)
	cb.kegUnitBlast([3]float32{60, 0, 201}, 200, 40) // |dz| > r
	if len(got) != 0 {
		t.Fatalf("out of range / no damage: %v", got)
	}
	// The walk is recno high to low (0x4EF090), not map order.
	a.action, v.invinc = 0, 0
	var seq []int
	cb.onBlast = func(u *cunit) { seq = append(seq, u.rec) }
	cb.kegUnitBlast([3]float32{60, 0, 0}, 200, 40)
	if len(seq) != 3 || seq[0] != v.rec || seq[1] != a.rec || seq[2] != cb.hero {
		t.Fatalf("walk order %v", seq)
	}
}

// 0x5133E0 aim for a unit target: z + height*0.8 for every family; PROJ /
// EXPL beyond 300 add the shooter's noise (rand(ARR_ACCU), sign by rand(2))
// and re-aim along the shooter's facing when the solved direction is more
// than acos(0.9) off it; the hero and siege weapons draw no noise.
func TestAimAtUnitNoiseRaiseAndFacing(t *testing.T) {
	cb, a, v := synthetic(t)
	cb.arrAccu = 50
	v.act.pos = [3]float32{1050, 0, 0}
	v.height = 100
	a.act.heading = 0
	// STC: raise only, no draw.
	seed := *cb.rng
	p := cb.aimAtUnit(a, v, physics.FamSTC)
	if p != [3]float32{1050, 0, 80} || *cb.rng != seed {
		t.Fatalf("STC aim %v (rng drawn: %v)", p, *cb.rng != seed)
	}
	// PROJ facing the target: noise within +-49 on x/y, z raised.
	p = cb.aimAtUnit(a, v, physics.FamPROJ)
	if p[2] != 80 || p[0] < 1001 || p[0] > 1099 || p[1] < -49 || p[1] > 49 || *cb.rng == seed {
		t.Fatalf("PROJ aim %v", p)
	}
	// Facing away: re-aimed behind the shooter at the target distance.
	a.act.heading = 180
	p = cb.aimAtUnit(a, v, physics.FamPROJ)
	if p[0] > -900 || p[2] != 80 {
		t.Fatalf("re-aim along the facing: %v", p)
	}
	// Close shots and siege weapons: no noise.
	a.act.heading = 0
	v.act.pos = [3]float32{250, 0, 0}
	seed = *cb.rng
	if p := cb.aimAtUnit(a, v, physics.FamEXPL); p != [3]float32{250, 0, 80} || *cb.rng != seed {
		t.Fatalf("close EXPL %v", p)
	}
	v.act.pos = [3]float32{1050, 0, 0}
	a.class = unitClassSiege
	if n := cb.aimNoise(a); n != 0 || *cb.rng != seed {
		t.Fatal("siege weapons draw no noise")
	}
}
