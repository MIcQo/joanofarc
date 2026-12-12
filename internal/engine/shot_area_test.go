package engine

import (
	"testing"

	"joanofarc/internal/physics"
	"joanofarc/internal/rules"
)

// 0x4FCC00 l.139-210 / 0x4EF090 l.180-245: a STC ground impact posts 0x40
// to the units within 150 (planar and |dz|) whose type mask carries
// TRIGGER_STONE_ATTACK (0x40); an unmounted victim takes the 0x509000
// knock-down. A unit without the bit, the shooter and a unit beyond 150 are
// untouched; no structure event is posted (units only).
func TestSiegeGroundImpactHitsUnitsOnly(t *testing.T) {
	cb, a, v := synthetic(t)
	a.ranged = 40
	v.act.unit.TriggerMask = 0x40
	a.act.unit.TriggerMask = 0x40
	sh := &shot{shooter: a.rec, origin: cb.pos(a), fam: physics.FamSTC}
	at := cb.pos(v)
	at[0] += 100
	hp := v.hp
	cb.shotLanded(sh, at)
	if v.hp >= hp || cb.AreaHits != 1 || !rules.InDownState(v.action) || cb.Knockdowns != 1 {
		t.Fatalf("STC impact: hp %d->%d hits %d action %#x knockdowns %d", hp, v.hp, cb.AreaHits, v.action, cb.Knockdowns)
	}
	if a.hp != 50 {
		t.Fatalf("shooter hit: %d", a.hp)
	}
	// Without TRIGGER_STONE_ATTACK the unit is not in the event's mask.
	cb2, a2, v2 := synthetic(t)
	a2.ranged = 40
	cb2.shotLanded(&shot{shooter: a2.rec, origin: cb2.pos(a2), fam: physics.FamSTC}, cb2.pos(v2))
	if v2.hp != 50 || cb2.AreaHits != 0 {
		t.Fatalf("mask 0 hit: hp %d hits %d", v2.hp, cb2.AreaHits)
	}
	// Beyond the 150 radius.
	cb3, a3, v3 := synthetic(t)
	a3.ranged = 40
	v3.act.unit.TriggerMask = 0x40
	far := cb3.pos(v3)
	far[0] += 151
	cb3.shotLanded(&shot{shooter: a3.rec, origin: cb3.pos(a3), fam: physics.FamSTC}, far)
	if v3.hp != 50 || cb3.AreaHits != 0 {
		t.Fatalf("151 away hit: hp %d", v3.hp)
	}
	// CAN posts nothing at the ground impact.
	cb4, a4, v4 := synthetic(t)
	a4.ranged = 40
	v4.act.unit.TriggerMask = 0x40
	cb4.shotLanded(&shot{shooter: a4.rec, origin: cb4.pos(a4), fam: physics.FamCAN}, cb4.pos(v4))
	if v4.hp != 50 {
		t.Fatalf("CAN impact hit a unit: %d", v4.hp)
	}
}

// EXPL ground impact posts 0x2000 to units too: the victim draws the deflect
// roll (one draw before the knock-down draws) and an unmounted one is
// knocked down.
func TestExplosiveGroundImpactHitsUnits(t *testing.T) {
	cb, a, v := synthetic(t)
	a.ranged = 40
	v.act.unit.TriggerMask = 0x2000
	before := *cb.rng
	cb.shotLanded(&shot{shooter: a.rec, origin: cb.pos(a), fam: physics.FamEXPL}, cb.pos(v))
	if v.hp >= 50 || !rules.InDownState(v.action) {
		t.Fatalf("EXPL impact: hp %d action %#x", v.hp, v.action)
	}
	if n := rngDraws(before, *cb.rng); n < 2 {
		t.Fatalf("draws %d: want the deflect roll plus the knock-down draws", n)
	}
}

// 0x75D540 l.225-229 with 0x4F8550: every victim has an equipment object, so
// an arrow draws rand(100) for the deflect test even for a unit with no
// equipped items (threshold 0: never deflects).
func TestArrowDeflectDrawEveryVictim(t *testing.T) {
	cb, a, v := synthetic(t)
	a.ranged = 40
	if cb.equipment(v) != nil {
		t.Fatal("victim has an equipment record")
	}
	before := *cb.rng
	cb.arrowHit(&shot{shooter: a.rec, origin: cb.pos(a)}, v)
	if rngDraws(before, *cb.rng) < 1 {
		t.Fatal("no deflect draw for a victim without equipment")
	}
	if v.hp >= 50 {
		t.Fatalf("arrow deflected with threshold 0: hp %d", v.hp)
	}
}

// 0x75D540 l.369-395 / l.511-540: the target writes follow any damaging hit
// with no death test, so a killing arrow still reaches onHit.
func TestKillingBlowStillWritesTargets(t *testing.T) {
	cb, a, v := synthetic(t)
	a.ranged = 40
	var got [][2]int
	cb.onHit = func(vv, aa *cunit, ranged bool, bump int) { got = append(got, [2]int{vv.rec, aa.rec}) }
	v.hp = 1
	cb.arrowHit(&shot{shooter: a.rec, origin: cb.pos(a)}, v)
	if cb.alive(v) {
		t.Fatal("victim survived a 1 HP hit")
	}
	if len(got) != 1 || got[0] != [2]int{v.rec, a.rec} {
		t.Fatalf("onHit on the killing arrow: %v", got)
	}
}
