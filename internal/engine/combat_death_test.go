package engine

import (
	"math"
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/animation"
	"joanofarc/internal/entities"
	"joanofarc/internal/rules"
)

// The death launch of 0x7C6240: (cos, sin) of the bearing killer -> victim
// times the force of the killer's current hit script (3000 / 500 without
// one), three times that for a victim in H_DROP, none for THROWN.
func TestDeathImpulseForceAndDirection(t *testing.T) {
	kill := func(action int, hit *animation.HitScript) *cunit {
		cb, a, v := synthetic(t)
		if hit != nil {
			a.sw = &swing{action: 0x1C, hit: hit, done: map[int]bool{}}
		}
		v.action, v.hp = action, 0
		if !cb.afterDamage(v, a) {
			t.Fatal("victim did not die")
		}
		return v
	}
	v := kill(0, nil)
	if !v.knock.Active() || v.knockF != [3]float32{3000, 0, 500} || v.action != rules.ActionDie {
		t.Fatalf("default launch: active %v force %v action %#x", v.knock.Active(), v.knockF, v.action)
	}
	// The killer stands at x 50 and the victim at x 80: the launch is along +X.
	if math.Abs(float64(v.knockDir[0]-1)) > 1e-3 || math.Abs(float64(v.knockDir[1])) > 1e-3 {
		t.Fatalf("direction %v", v.knockDir)
	}
	hs := &animation.HitScript{}
	hs.AttackForce, hs.VerticalAttackForce = 1200, 300
	if v := kill(0, hs); v.knockF != [3]float32{1200, 0, 300} {
		t.Fatalf("hit script force %v", v.knockF)
	}
	if v := kill(0x4E, hs); v.knockF != [3]float32{3600, 0, 900} {
		t.Fatalf("H_DROP force %v", v.knockF)
	}
	if v := kill(0x3B, hs); v.knock.Active() || v.deathKnock != nil {
		t.Fatal("a THROWN victim takes no launch")
	}
}

// The corpse travels the same distance at 2 ms and 33 ms frames.
func TestDeathImpulseFrameLength(t *testing.T) {
	run := func(dt int) float32 {
		cb, a, v := synthetic(t)
		v.hp = 0
		cb.afterDamage(v, a)
		for ms := 0; ms < 330; ms += dt {
			cb.stepKnock(dt)
		}
		return cb.pos(v)[0]
	}
	a, b := run(2), run(33)
	if a <= 80 || math.Abs(float64(a-b)) > 0.05 {
		t.Fatalf("travel 2 ms %.3f vs 33 ms %.3f", a, b)
	}
}

// Undying hold (+0x114 == 1): HP 1, the invincibility timer at its maximum,
// +0x114 / +0x116 = -1, no DIE and no launch; a second kill is a normal death.
func TestUndyingHoldSkipsDeath(t *testing.T) {
	cb, a, v := synthetic(t)
	vr := cb.record(v)
	wrI32(vr.Raw[:], unitOffNoDelete, 1)
	v.hp = 0
	if !cb.afterDamage(v, a) {
		t.Fatal("the death routine did not run")
	}
	if v.hp != 1 || v.invinc != math.MaxInt32 || v.died || !cb.alive(v) || v.action == rules.ActionDie || v.knock.Active() {
		t.Fatalf("hold: hp %d invinc %d died %v action %#x knock %v", v.hp, v.invinc, v.died, v.action, v.knock.Active())
	}
	if got := rdI32(vr.Raw[:], unitOffNoDelete); got != -1 {
		t.Fatalf("+0x114 = %d, want -1", got)
	}
	if !rules.Invulnerable(v.invinc, 0x1C) {
		t.Fatal("the held unit must refuse normal hits")
	}
	v.hp = 0
	cb.afterDamage(v, a)
	if !v.died || v.action != rules.ActionDie {
		t.Fatalf("second death: died %v action %#x", v.died, v.action)
	}
}

// On the real mission the held unit is given task 7 with the priority of its
// current task plus one (0x4E4520(7, prio + 1, 0, 0, 0, 0)).
func TestUndyingHoldGivesIdleTask(t *testing.T) {
	t.Parallel()
	ps := bootPlayTest(t, BootOptions{})
	settle(ps)
	var v *cunit
	for _, rec := range ps.cb.order {
		if cu := ps.cb.units[rec]; cu != nil && !cu.hero && cu.act != nil && ps.cb.alive(cu) && ps.cb.record(cu) != nil {
			v = cu
			break
		}
	}
	if v == nil {
		t.Fatal("no AI unit")
	}
	vr := ps.cb.record(v)
	wrI32(vr.Raw[:], unitOffNoDelete, 1)
	vr.Raw[unitOffTaskPrio] = 9
	v.flag, v.hp = 0, 0
	ps.cb.syncRecord(v)
	ps.cb.afterDamage(v, ps.heroCU())
	if v.hp != 1 || rdI32(vr.Raw[:], unitOffNoDelete) != -1 {
		t.Fatalf("hold: hp %d +0x114 %d", v.hp, rdI32(vr.Raw[:], unitOffNoDelete))
	}
	if id, prio := rdI32(vr.Raw[:], entities.UnitOffTask), int(int8(vr.Raw[unitOffTaskPrio])); id != ai.TaskIdle || prio != 10 {
		t.Fatalf("task %d prio %d, want %d / 10", id, prio, ai.TaskIdle)
	}
	for i := 0; i < 30; i++ {
		ps.tick(33)
	}
	if !ps.cb.alive(v) || v.died {
		t.Fatal("the held unit died afterwards")
	}
}
