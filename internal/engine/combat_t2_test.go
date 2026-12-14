package engine

import (
	"encoding/binary"
	"testing"

	"joanofarc/internal/entities"
	"joanofarc/internal/world"
)

// M9 tranche T2: kill XP, EP refill, counters, morale ripple, corpse removal.

func t2Sim(t *testing.T) (*combatSim, *cunit, *cunit, *entities.Unit, *entities.Unit) {
	t.Helper()
	cb, a, v := synthetic(t)
	cb.kc = killConsts{CritExp: 3, MorChT: 0.3, MemExp: 0.4, LdExp: 0.4, CBonusL: 50, EBonusL: 100, MBonusL: 3,
		EPNor: 6, EPCap: 15, EPGen: 30}
	ar, _ := cb.ps.mp.ents.Units.Get(int32(a.rec))
	vr, _ := cb.ps.mp.ents.Units.Get(int32(v.rec))
	a.maxE = 100
	cb.ps.cb = cb
	// Spawned units carry their unit.res Level (>= 1); the kill XP reads the
	// raw +0x124 with no clamp (0x7C6E39), so the fixture sets level 1.
	setLevel(ar, 1)
	setLevel(vr, 1)
	return cb, a, v, ar, vr
}

func setLevel(u *entities.Unit, l int) {
	binary.LittleEndian.PutUint16(u.Raw[entities.UnitOffLevel:], uint16(l))
}

func TestKillXPFormula(t *testing.T) {
	cb, a, v, ar, vr := t2Sim(t)
	var got []int
	cb.grantXP = func(rec, xp int) { got = append(got, rec, xp) }
	setLevel(vr, 3)
	setLevel(ar, 1)
	v.exp = 100
	if xp := cb.killXP(v, a, 3, 1, false); xp != 300 {
		t.Fatalf("base %d", xp)
	}
	if xp := cb.killXP(v, a, 3, 1, true); xp != 900 {
		t.Fatalf("crit %d", xp)
	}
	if xp := cb.killXP(v, a, 3, 5, false); xp != 75 { // killer 2 levels higher: /4
		t.Fatalf("level ratio %d", xp)
	}
	v.exp = 0
	if xp := cb.killXP(v, a, 3, 1, false); xp != 10 {
		t.Fatalf("minimum %d", xp)
	}
	// Hero hit combo: 120 hits / 50 = 2 steps -> x(1 + 1.0*2) = 3.
	h := cb.units[cb.hero]
	v.exp, cb.hitCombo = 100, 120
	if xp := cb.killXP(v, h, 3, 1, false); xp != 900 {
		t.Fatalf("combo bonus %d", xp)
	}
	cb.hitCombo = 9999 // capped at M_BONUSL = 3 -> x4
	if xp := cb.killXP(v, h, 3, 1, false); xp != 1200 {
		t.Fatalf("combo cap %d", xp)
	}
	// Through the kill path: 300 XP to the killer.
	cb.hitCombo = 0
	v.hp = 0
	cb.afterDamage(v, a)
	if len(got) != 2 || got[0] != a.rec || got[1] != 300 {
		t.Fatalf("grant %v", got)
	}
	// Second call is a no-op (once per victim).
	cb.onDeath(v, a)
	if len(got) != 2 {
		t.Fatalf("double award %v", got)
	}
}

func TestKillEPCountersAndHeroCombo(t *testing.T) {
	cb, a, v, ar, _ := t2Sim(t)
	cb.grantXP = func(int, int) {}
	for i, c := range []struct{ tier, ep, score, elite int }{{0, 6, 1, 0}, {3, 15, 10, 1}, {4, 30, 10, 1}, {5, 30, 10, 1}} {
		a.ep = 0
		binary.LittleEndian.PutUint16(ar.Raw[unitOffKillScore:], 0)
		binary.LittleEndian.PutUint16(ar.Raw[unitOffKills:], 0)
		binary.LittleEndian.PutUint16(ar.Raw[unitOffEliteKill:], 0)
		v.died, v.tier = false, c.tier
		cb.onDeath(v, a)
		if a.ep != c.ep || rdI16(ar.Raw[:], unitOffKillScore) != c.score || rdI16(ar.Raw[:], unitOffKills) != 1 ||
			rdI16(ar.Raw[:], unitOffEliteKill) != c.elite {
			t.Fatalf("case %d: ep %d score %d", i, a.ep, rdI16(ar.Raw[:], unitOffKillScore))
		}
	}
	a.ep = 95
	v.died, v.tier = false, 4
	cb.onDeath(v, a)
	if a.ep != 100 {
		t.Fatalf("EP clamp %d", a.ep)
	}
	// Hit combo: counted per landed hero hit; only the widget (opened by the
	// second hit) zeroes it, 2000 ms after the last increase it saw [C i58 Q2].
	h := cb.units[cb.hero]
	cb.noteHeroHit(h)
	cb.noteHeroHit(a)
	cb.tick(5000)
	if cb.hitCombo != 1 || cb.combo.Active {
		t.Fatalf("one hit, long pause: combo %d widget %+v", cb.hitCombo, cb.combo)
	}
	cb.noteHeroHit(h)
	if cb.hitCombo != 2 || !cb.combo.Active {
		t.Fatalf("combo %d widget %+v", cb.hitCombo, cb.combo)
	}
	cb.tick(1999)
	if cb.hitCombo != 2 {
		t.Fatal("combo reset early")
	}
	cb.tick(1)
	if cb.hitCombo != 0 || cb.combo.State != 5 {
		t.Fatalf("combo not reset: %d %+v", cb.hitCombo, cb.combo)
	}
	cb.tick(299)
	if cb.combo.Active {
		t.Fatal("widget did not close after the 300 ms fade")
	}
}

func TestTeamXPSharing(t *testing.T) {
	cb, a, v, ar, _ := t2Sim(t)
	var got = map[int]int{}
	cb.grantXP = func(rec, xp int) { got[rec] += xp }
	lead := cb.ps.mp.ents.Units.Add(entities.Unit{NationID: 1})
	m2 := cb.ps.mp.ents.Units.Add(entities.Unit{NationID: 1})
	dead := cb.ps.mp.ents.Units.Add(entities.Unit{NationID: 1, HP: 0})
	for _, r := range []int32{lead, m2} {
		u, _ := cb.ps.mp.ents.Units.Get(r)
		u.HP = 10
	}
	// Plain member: leader gets LD_EXP x xp.
	binary.LittleEndian.PutUint16(ar.Raw[entities.UnitOffLeader:], uint16(lead))
	v.exp = 100
	v.died = false
	cb.onDeath(v, a)
	if got[a.rec] != 100 || got[int(lead)] != 40 { // 100 XP; leader int(100*0.4)
		t.Fatalf("member kill %v", got)
	}
	// Leader kill: members split MEM_EXP x xp by the list count.
	clear(got)
	lu, _ := cb.ps.mp.ents.Units.Get(lead)
	lu.Sub33 = new([0x58]byte)
	lu.Sub33[2] = 4
	for i, r := range []int32{m2, dead, 0, 0} {
		binary.LittleEndian.PutUint16(lu.Sub33[3+2*i:], uint16(r))
	}
	cb.units[int(lead)] = &cunit{rec: int(lead), hp: 10, maxH: 10}
	l := cb.units[int(lead)]
	v.died = false
	cb.onDeath(v, l)
	if got[int(lead)] != 100 || got[int(m2)] != 40/4 || len(got) != 2 {
		t.Fatalf("leader kill %v", got)
	}
}

func TestMoraleRipple(t *testing.T) {
	cb, a, v, ar, vr := t2Sim(t)
	cb.grantXP = func(int, int) {}
	ents := cb.ps.mp.ents
	setGroup := func(u *entities.Unit, n int16) {
		binary.LittleEndian.PutUint16(u.Raw[entities.UnitOffTeam:], uint16(n))
	}
	ar.NationID, vr.NationID = 1, 2
	setGroup(ar, 7)
	setGroup(vr, 9)
	mk := func(nation int16, group int16) *cunit {
		r := ents.Units.Add(entities.Unit{NationID: nation})
		u, _ := ents.Units.Get(r)
		setGroup(u, group)
		cu := &cunit{rec: int(r), morale: 50, hp: 5, maxH: 5, act: &missionActor{recno: r}}
		cb.units[cu.rec] = cu
		cb.order = append(cb.order, cu.rec)
		return cu
	}
	allyG := mk(1, 7)
	allyOther := mk(1, 8)
	foeG := mk(2, 9)
	foeOther := mk(2, 3)
	neutral := mk(3, 7)
	a.morale, v.morale = 50, 50
	// S = w(V infantry 1) + w2(K infantry 1) = 2 -> d = max(1, 0.6) = 1.
	cb.onDeath(v, a)
	if allyG.morale != 51 || a.morale != 51 || foeG.morale != 49 || v.morale != 49 ||
		allyOther.morale != 50 || foeOther.morale != 50 || neutral.morale != 50 {
		t.Fatalf("ripple: %d %d %d %d | %d %d %d", allyG.morale, a.morale, foeG.morale, v.morale,
			allyOther.morale, foeOther.morale, neutral.morale)
	}
	// Big kill: victim king (3) + killer general (3) -> d = 1.8, ftol(50 + 1.8) = 51; -1.8 -> 48.
	v.died, v.ranking, a.ranking = false, 5, 4
	allyG.morale, foeG.morale = 50, 50
	cb.onDeath(v, a)
	if allyG.morale != 51 || foeG.morale != 48 {
		t.Fatalf("scaled ripple: %d %d", allyG.morale, foeG.morale)
	}
	if got := rankWeight2(5, ""); got != 0 || rankWeight2(4, "JOAN_OF_ARC") != 4 || rankWeight(3) != 2 {
		t.Fatal("rank weights")
	}
}

func TestCorpseRemovalFrameLengthIndependent(t *testing.T) {
	for _, dt := range []int{1, 16, 33, 250, 1000} {
		cb, a, v, _, _ := t2Sim(t)
		cb.grantXP = func(int, int) {}
		cb.ps.mp.actors = append(cb.ps.mp.actors, v.act)
		v.hp = 0
		cb.afterDamage(v, a)
		elapsed := 0
		for cb.units[v.rec] != nil && elapsed < 20000 {
			cb.tick(dt)
			elapsed += dt
		}
		if elapsed <= corpseLifeMs || elapsed > corpseLifeMs+dt {
			t.Fatalf("dt %d: removed after %d ms", dt, elapsed)
		}
		if _, ok := cb.ps.mp.ents.Units.Get(int32(v.rec)); ok || len(cb.ps.mp.actors) != 0 || cb.Reaped != 1 {
			t.Fatalf("dt %d: record or actor left", dt)
		}
	}
}

func TestCorpseNeverRemoved(t *testing.T) {
	cb, a, v, _, vr := t2Sim(t)
	cb.grantXP = func(int, int) {}
	// +0x114 == -2 protects the corpse.
	binary.LittleEndian.PutUint32(vr.Raw[unitOffNoDelete:], 0xFFFFFFFE)
	v.hp = 0
	cb.afterDamage(v, a)
	// The hero never gets a timer-driven removal either.
	// The hero's death launch (0x7C6240 l.486-501) stays active: the session
	// gets a stage so the launched body can be placed.
	cb.ps.mp.stage = &world.Stage{}
	h := cb.units[cb.hero]
	h.hp = 0
	cb.afterDamage(h, a)
	if !h.knock.Active() || !v.knock.Active() {
		t.Fatalf("no death launch: hero %+v unit %+v", h.knock, v.knock)
	}
	from, vfrom := cb.pos(h), cb.pos(v)
	cb.tick(100)
	if to := cb.pos(h); to == from {
		t.Fatalf("the death launch did not move the hero: %v", to)
	}
	if to := cb.pos(v); to == vfrom {
		t.Fatalf("the death launch did not move the protected unit: %v", to)
	}
	cb.tick(100000)
	if cb.units[v.rec] == nil || cb.units[cb.hero] == nil || cb.Reaped != 0 {
		t.Fatal("protected corpse removed")
	}
	if cb.corpseAlpha(v) != 255 {
		t.Fatal("protected corpse fades")
	}
	// A revived unit is not removed.
	cb2, a2, v2, _, _ := t2Sim(t)
	cb2.grantXP = func(int, int) {}
	v2.hp = 0
	cb2.afterDamage(v2, a2)
	v2.hp = 5
	cb2.tick(20000)
	if cb2.units[v2.rec] == nil {
		t.Fatal("living unit reaped")
	}
}

func TestTreasureDropHook(t *testing.T) {
	cb, a, v, _, vr := t2Sim(t)
	cb.grantXP = func(int, int) {}
	var item, variant int
	calls := 0
	cb.dropTreasure = func(_ *cunit, it, va int, _ [3]float32) { item, variant = it, va; calls++ }
	binary.LittleEndian.PutUint16(vr.Raw[unitOffTreasure:], 77)
	binary.LittleEndian.PutUint16(vr.Raw[unitOffTreasureV:], 3)
	v.hp = 0
	cb.afterDamage(v, a)
	if calls != 1 || item != 77 || variant != 3 {
		t.Fatalf("drop %d %d %d", calls, item, variant)
	}
	// Game type 2 skips drops.
	cb.gameType = 2
	v.died = false
	cb.onDeath(v, a)
	if calls != 1 {
		t.Fatal("dropped in game type 2")
	}
}

func TestSkipRuleGameType2(t *testing.T) {
	cb, a, v, ar, vr := t2Sim(t)
	n := 0
	cb.grantXP = func(int, int) { n++ }
	cb.gameType = 2
	binary.LittleEndian.PutUint32(vr.Raw[unitOff10C:], 1)
	binary.LittleEndian.PutUint32(ar.Raw[unitOff10C:], 1)
	cb.onDeath(v, a)
	if n != 0 || v.died {
		t.Fatal("skip rule ignored")
	}
}

// TestSetUnitDeadI59: set_unit_dead (0x656410) kills without the death
// routine, restarts the fade, drops collision and shadow, and the corpse is
// removed after corpseLifeMs regardless of the frame length.
func TestSetUnitDeadI59(t *testing.T) {
	for _, dt := range []int{2, 33} {
		cb, _, v, _, vr := t2Sim(t)
		cb.ps.mp.actors = append(cb.ps.mp.actors, v.act)
		xp := 0
		cb.grantXP = func(int, int) { xp++ }
		if !cb.setUnitDead(v.rec) || cb.alive(v) || !v.died || !v.noColl || !v.noShadow || vr.HP != 0 {
			t.Fatalf("dt %d: not dead: hp %d died %v", dt, v.hp, v.died)
		}
		if xp != 0 || v.action == 0x2A {
			t.Fatalf("dt %d: death routine ran", dt)
		}
		elapsed := 0
		for cb.units[v.rec] != nil && elapsed < 20000 {
			cb.tick(dt)
			elapsed += dt
		}
		if elapsed <= corpseLifeMs || elapsed > corpseLifeMs+dt {
			t.Fatalf("dt %d: removed after %d ms", dt, elapsed)
		}
	}
	// An extra life is spent and HP refilled; the unit stays alive.
	cb, _, v, _, vr := t2Sim(t)
	binary.LittleEndian.PutUint32(vr.Raw[entities.UnitOffStateFlag:], 1)
	cb.setUnitDead(v.rec)
	if !cb.alive(v) || v.died || v.flag != 0 || !v.noColl {
		t.Fatalf("extra life: hp %d flag %d died %v", v.hp, v.flag, v.died)
	}
	if cb.setUnitDead(9999) {
		t.Fatal("unknown unit")
	}
}
