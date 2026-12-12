package engine

import (
	"math"
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/animation"
	"joanofarc/internal/engine/rng"
	"joanofarc/internal/entities"
	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
)

// M9 tranche T1: difficulty, regen, retaliation, knock-down variants, target
// policies, hero stat mirroring.

func TestSetDifficultyIndexesTables(t *testing.T) {
	cb, _, _ := synthetic(t)
	cb.diff = resources.DifficultyMultipliers{
		Damage: [4]float32{0.5, 1, 1.5, 2}, AI: [4]float32{0.6, 1, 1.4, 1.8}, Block: [4]float32{0.6, 1, 1.4, 1.8}}
	cb.blockPer = 50
	for lvl, want := range []struct {
		d, a float32
		def  int
	}{{0.5, 0.6, 30}, {1, 1, 50}, {1.5, 1.4, 70}, {2, 1.8, 90}} {
		cb.SetDifficulty(lvl)
		if cb.diffD != want.d || cb.AIDifficul != want.a || cb.DefChance != want.def {
			t.Fatalf("level %d: %v %v %d", lvl, cb.diffD, cb.AIDifficul, cb.DefChance)
		}
	}
	cb.SetDifficulty(9) // clamps to Very hard
	if cb.level != 3 {
		t.Fatalf("clamp: %d", cb.level)
	}
	// The AI runtime reads the live values (a later change reaches it).
	rt := &aiRuntime{cb: cb, ents: map[int]*aiEnt{1: {rec: 1, seed: 50}}}
	cb.SetDifficulty(0)
	if rt.DefChance(1) != 30 || rt.AtkChance(1) != 30 {
		t.Fatalf("runtime chances %d %d", rt.DefChance(1), rt.AtkChance(1))
	}
	// Damage scales with the _D factor.
	cb.SetDifficulty(1)
	a, v := cb.units[2], cb.units[3]
	_ = v
	af := cb.fighter(a, 2)
	af.K1 = rules.MeleeK1(0x1C)
	cb.units[cb.hero].nation = 2
	hostile := cb.fighter(a, 2)
	if !hostile.HostileToPlayer {
		t.Skip("synthetic attacker not hostile to the hero")
	}
	cb.SetDifficulty(0)
	lo := cb.dc.MeleeDamage(af, cb.fighter(v, 0), cb.diffD, 0)
	cb.SetDifficulty(3)
	hi := cb.dc.MeleeDamage(af, cb.fighter(v, 0), cb.diffD, 0)
	if lo >= hi {
		t.Fatalf("difficulty does not scale damage: easy %d very hard %d", lo, hi)
	}
}

func regenCB(t *testing.T) (*combatSim, *cunit) {
	cb, a, _ := synthetic(t)
	cb.recovHP, cb.recovT, cb.recovMP, cb.defHPR = 10000, 10000, 1, 0.1
	a.hp, a.maxH, a.ep, a.maxE, a.def = 10, 50, 0, 5, 30
	return cb, a
}

func TestHPEPRegen(t *testing.T) {
	cb, a := regenCB(t)
	cb.tick(9999)
	if a.hp != 10 || a.ep != 0 {
		t.Fatalf("early regen: %d %d", a.hp, a.ep)
	}
	cb.tick(1)
	if a.hp != 13 || a.ep != 1 { // max(1, 30*0.1) = 3
		t.Fatalf("hp %d ep %d", a.hp, a.ep)
	}
	cb.tick(200000) // clamps at the maxima
	if a.hp != 50 || a.ep != 5 {
		t.Fatalf("clamp: %d %d", a.hp, a.ep)
	}
	a.def, a.hp = 3, 10 // defense*0.1 < 1: at least 1
	cb.tick(10000)
	if a.hp != 11 {
		t.Fatalf("min 1: %d", a.hp)
	}
	a.hp = 0 // dead units do not regenerate
	cb.tick(30000)
	if a.hp != 0 {
		t.Fatalf("dead regen %d", a.hp)
	}
}

func TestRegenFrameLengthEquivalent(t *testing.T) {
	var got [2][2]int
	for i, dt := range []int{2, 33} {
		cb, a := regenCB(t)
		for ms := 0; ms < 47000; ms += dt {
			cb.tick(dt)
		}
		got[i] = [2]int{a.hp, a.ep}
	}
	if got[0] != got[1] {
		t.Fatalf("2 ms %v vs 33 ms %v", got[0], got[1])
	}
}

func hitSetup(t *testing.T) (*combatSim, *aiRuntime, *cunit, *cunit) {
	cb, a, v := synthetic(t)
	rt := &aiRuntime{cb: cb, rng: rng.New(3), Executed: map[int]int{}, ents: map[int]*aiEnt{
		a.rec: {rec: a.rec, act: a.act, hasRow: true, aiID: 1, seed: 50},
		v.rec: {rec: v.rec, act: v.act, hasRow: true, aiID: 1, seed: 50},
	}}
	cb.onHit, cb.onKnockdown = rt.onHit, rt.onKnockdown
	return cb, rt, a, v
}

func TestRetaliationTargetsAndAttackChanceBumps(t *testing.T) {
	cb, rt, a, v := hitSetup(t)
	a.sw, a.action = &swing{action: 0x1C, hit: swingHS(0, 100), dmg: 2}, 0x1C
	cb.tick(33)
	if cb.Hits != 1 {
		t.Fatal("no hit")
	}
	if rt.ents[v.rec].target != a.rec || rt.ents[a.rec].target != v.rec {
		t.Fatalf("targets: victim %d attacker %d", rt.ents[v.rec].target, rt.ents[a.rec].target)
	}
	if rt.ents[v.rec].seed != 60 || rt.ents[a.rec].seed != 50 {
		t.Fatalf("melee bump: %d", rt.ents[v.rec].seed)
	}
	// A victim in ATTACK keeps its target but still gets the bump; an attacker
	// that already has a living target keeps it.
	other := &aiEnt{rec: 99}
	rt.ents[99] = other
	rt.ents[a.rec].target = 99
	rt.ents[v.rec].target = 0
	v.action = 0x1C
	cb.onHit(v, a, !noRetargetAction(v.action), 10)
	if rt.ents[v.rec].target != 0 || rt.ents[a.rec].target != 99 || rt.ents[v.rec].seed != 70 {
		t.Fatalf("exempt/filled: %d %d %d", rt.ents[v.rec].target, rt.ents[a.rec].target, rt.ents[v.rec].seed)
	}
	// Arrows bump by 5; the hero victim never retargets.
	v.action, a.ranged, v.hp = 0, 60, 500
	cb.arrowHit(&shot{shooter: a.rec}, v)
	if cb.ArrowHits != 1 || rt.ents[v.rec].seed != 75 {
		t.Fatalf("arrow bump: hits %d seed %d", cb.ArrowHits, rt.ents[v.rec].seed)
	}
}

func TestKnockdownDoublesAttackChanceAndDrawsVariant(t *testing.T) {
	cb, rt, _, v := hitSetup(t)
	cb.knockDown(v, [3]float32{}, 0)
	if v.action != rules.ActionKnockDn || rt.ents[v.rec].seed != 100 {
		t.Fatalf("action %#x seed %d", v.action, rt.ents[v.rec].seed)
	}
	// With KNOCKDN2/3 rows the variant is random(3): over many knock-downs all
	// three actions occur, identically for the same seed.
	rows := func(names ...string) *animation.Character {
		set := &animation.ActionSet{}
		for _, n := range names {
			set.Actions = append(set.Actions, &animation.Action{Row: resources.ActionRow{Movement: n}, HasClip: true})
		}
		return &animation.Character{Actions: set}
	}
	seen := map[int]int{}
	for i := 0; i < 60; i++ {
		v.action, v.lock, v.char = 0, 0, rows("KNOCKDN", "KNOCKDN2", "KNOCKDN3")
		cb.knockDown(v, [3]float32{}, 0)
		seen[v.action]++
	}
	if seen[0x40] == 0 || seen[0x41] == 0 || seen[0x42] == 0 || len(seen) != 3 {
		t.Fatalf("variants %v", seen)
	}
	v.char = rows("KNOCKDN", "KNOCKDN2") // only two rows: never 0x42
	for i := 0; i < 40; i++ {
		v.action = 0
		cb.knockDown(v, [3]float32{}, 0)
		if v.action == 0x42 {
			t.Fatal("0x42 without a row")
		}
	}
	v.class, v.action = rules.ClassSiege, 0
	cb.knockDown(v, [3]float32{}, 0)
	if v.action != 0 {
		t.Fatal("siege units are never knocked down")
	}
}

func TestVictimFacesAttacker(t *testing.T) {
	cb, _, a, v := hitSetup(t)
	v.act.heading = 90 // looking away from the attacker at x=50
	a.sw, a.action = &swing{action: 0x1C, hit: swingHS(0, 100), dmg: 2}, 0x1C
	cb.tick(33)
	if cb.Hits != 1 || math.Abs(float64(wrap180(v.act.heading-0))) > 1 && math.Abs(float64(wrap180(v.act.heading-180))) > 1 {
		t.Fatalf("heading %v hits %d", v.act.heading, cb.Hits)
	}
	if got := wrap180(v.act.heading - 180); math.Abs(float64(got)) > 1 {
		t.Fatalf("victim at x=80 should face +180 toward x=50, got %v", v.act.heading)
	}
}

func TestHeroStatsMirroredFromRecord(t *testing.T) {
	cb, _, _ := synthetic(t)
	h := cb.units[cb.hero]
	u, _ := cb.ps.mp.ents.Units.Get(int32(h.rec))
	u.Raw[0x155], u.Raw[0x157] = 14, 11
	u.Defense, u.Leadership, u.BaseMaxHP, u.MaxEnergy = 9, 20, 120, 40
	h.hp, h.ep = 30, 5
	cb.tick(33)
	if h.str != 14 || h.dex != 11 || h.def != 9 || h.lead != 20 || h.maxH != 120 || h.maxE != 40 || h.hp != 30 || h.ep != 5 {
		t.Fatalf("hero stats %+v", *h)
	}
	// Stronger hero, stronger hit.
	a := cb.units[cb.order[1]]
	v := cb.units[cb.order[2]]
	h.str = 7
	weak := cb.dc.MeleeDamage(cb.fighter(h, 100), cb.fighter(v, 0), 1, 0)
	_ = a
	h.str = 14
	if strong := cb.dc.MeleeDamage(cb.fighter(h, 100), cb.fighter(v, 0), 1, 0); strong <= weak {
		t.Fatalf("strength not used: %d vs %d", weak, strong)
	}
}

// ---- target policies ---------------------------------------------------------

type policyWorld struct {
	cb *combatSim
	rt *aiRuntime
}

func newPolicyWorld(t *testing.T, hps []int, dists []float32) (*policyWorld, *aiEnt) {
	cb, a, _ := synthetic(t)
	rt := &aiRuntime{ps: cb.ps, cb: cb, rng: rng.New(11), ents: map[int]*aiEnt{}, Executed: map[int]int{}}
	me := &aiEnt{rec: a.rec, act: a.act, nation: 1, hasRow: true, aiID: 1}
	rt.ents[a.rec] = me
	a.act.pos = [3]float32{}
	for i, hp := range hps {
		rec := 100 + i
		act := &missionActor{recno: int32(rec), pos: [3]float32{dists[i], 0, 0}}
		cu := &cunit{rec: rec, act: act, nation: 2, hp: hp, maxH: 100, radius: 15, height: 78, class: 1}
		cb.units[rec] = cu
		cb.order = append(cb.order, rec)
		rt.ents[rec] = &aiEnt{rec: rec, act: act, nation: 2, class: 1}
	}
	return &policyWorld{cb, rt}, me
}

func TestSearchRangeCapAndFilters(t *testing.T) {
	w, me := newPolicyWorld(t, []int{50, 50, 50}, []float32{150, 120, 5000})
	rt := w.rt
	// range < 200 keeps the 2 nearest candidates; out of range never found.
	if got := rt.Search(me.rec, "E", 130); got != 101 {
		t.Fatalf("nearest in 130: %d", got)
	}
	if got := rt.Search(me.rec, "E", 100); got != 0 {
		t.Fatalf("nothing within 100: %d", got)
	}
	if got := rt.Search(me.rec, "E", 0); got == 0 || got == 102 { // default 1600
		t.Fatalf("default range: %d", got)
	}
	for _, f := range []string{"EK", "EGC", "EC"} { // second letter has no effect
		if got := rt.Search(me.rec, f, 130); got != 101 {
			t.Fatalf("%s: %d", f, got)
		}
	}
	// i44 Q2 / section 6: the 'P' place test applies only when the place
	// exists; place 0 does not, so "EP" searches like "E" (was: finds nothing).
	if rt.Search(me.rec, "EP", 500) == 0 {
		t.Fatal("EP with a missing place must ignore the place")
	}
	w.cb.units[101].class = rules.ClassSiege
	rt.ents[101].class = rules.ClassSiege
	me.target = 0 // the keep pre-pass does not re-check class 8 (i44 Q2)
	if got := rt.Search(me.rec, "E", 130); got == 101 {
		t.Fatal("siege class is not an enemy target")
	}
}

func TestSearchLOSBlocks(t *testing.T) {
	w, me := newPolicyWorld(t, []int{50, 50}, []float32{100, 200})
	w.rt.los = func(a, b *aiEnt) bool { return b.rec != 100 }
	if got := w.rt.Search(me.rec, "E", 500); got != 101 {
		t.Fatalf("LOS-blocked nearest should be skipped: %d", got)
	}
}

func TestSearchStickiness96(t *testing.T) {
	w, me := newPolicyWorld(t, []int{50, 50}, []float32{300, 100})
	keep := 0
	const n = 4000
	for i := 0; i < n; i++ {
		// i44 section 6: the search clears and rewrites +0x2D7 itself, so the
		// target is set before every call (it was set once, which measured a
		// drifting target instead of the 96% keep).
		me.target = 100 // farther than 101 but still valid
		got := w.rt.Search(me.rec, "E", 1000)
		if got == 100 {
			keep++
		}
		if got != 100 || me.target != 100 {
			if me.target != 0 && me.target != got {
				t.Fatalf("after a miss target %d, want 0 or best %d", me.target, got)
			}
		}
	}
	// i44 section 6: 0.96 + 0.04*P(scan returns 100) = 0.96 + 0.04*0.49 =
	// 0.9796 with recno iteration order (was [0.94, 0.985]).
	if f := float64(keep) / n; f < 0.965 || f > 0.995 {
		t.Fatalf("sticky fraction %.3f", f)
	}
	me.target = 100
	w.cb.units[100].hp = 0 // dead target is dropped
	w.rt.ents[100].dead = true
	if got := w.rt.Search(me.rec, "E", 1000); got != 101 {
		t.Fatalf("dead target kept: %d", got)
	}
	if me.target != 0 && me.target != 101 {
		t.Fatalf("dead target replaced by %d", me.target)
	}
}

func TestSearchBehaviourPolicies(t *testing.T) {
	// The search keeps and writes +0x2D7 (i44 Q2); each call starts without a
	// target so only the selection modes are under test.
	search := func(rt *aiRuntime, me *aiEnt) int {
		me.target = 0
		return rt.Search(me.rec, "E", 1000)
	}
	// Candidates iterate by recno: the first is taken, a later better one wins
	// with 51%. WEAKEST with the weak unit first is deterministic.
	w, me := newPolicyWorld(t, []int{10, 90}, []float32{400, 100})
	me.behaviour = ai.BehaviourWeakest
	for i := 0; i < 50; i++ {
		if search(w.rt, me) != 100 {
			t.Fatal("WEAKEST must keep the weakest first candidate")
		}
	}
	w, me = newPolicyWorld(t, []int{90, 10}, []float32{100, 400}) // weak one second
	me.behaviour = ai.BehaviourWeakest
	weak := 0
	for i := 0; i < 2000; i++ {
		if search(w.rt, me) == 101 {
			weak++
		}
	}
	if f := float64(weak) / 2000; f < 0.45 || f > 0.57 {
		t.Fatalf("51%% re-roll fraction %.3f", f)
	}
	me.behaviour = ai.BehaviourNearest // the nearer one is first: always kept
	for i := 0; i < 50; i++ {
		if search(w.rt, me) != 100 {
			t.Fatal("NEAREST must keep the nearer first candidate")
		}
	}
	if behaviourMode(ai.BehaviourNearestArcher) != selClass || behaviourMode(ai.BehaviourNearestHigh) != selRanking {
		t.Fatal("behaviour mapping")
	}
	var _ = entities.Unit{}
}
