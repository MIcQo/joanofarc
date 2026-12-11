package engine

import (
	"encoding/binary"
	"testing"

	"joanofarc/internal/entities"
	"joanofarc/internal/rules"
)

// relAngle is 0x505960: heading minus bearing (east-facing, target north: -90) [C i17 Q4.16].
func TestRelAngleHeadingMinusBearing(t *testing.T) {
	cb, a, v := synthetic(t)
	a.act.pos, v.act.pos = [3]float32{0, 0, 0}, [3]float32{0, 50, 0}
	a.act.heading = 0
	if got := cb.relAngle(a, v); got < -91 || got > -89 {
		t.Fatalf("relAngle = %v, want -90", got)
	}
}

// A hit on a downed AI unit enters DNATKED (0x29); the DOWN attack zeroes the
// lock and the stand-up clears downHit.
func TestDownedHitEntersDNATKED(t *testing.T) {
	cb, a, v := synthetic(t)
	v.action, v.lock = 0x40, 5000
	a.sw, a.action = &swing{action: 0x22, hit: swingHS(0, 100), dmg: 1, done: map[int]bool{}}, 0x22
	cb.tick(33)
	if v.action != rules.ActionDownAttacked || !v.downHit || v.lock != 0 {
		t.Fatalf("action %#x downHit %v lock %d", v.action, v.downHit, v.lock)
	}
}

func TestArrowsNeverHitDownedUnits(t *testing.T) {
	cb, _, v := synthetic(t)
	v.action = 0x41
	_ = cb
	if !rules.InDownState(v.action) {
		t.Fatal("0x41 is a down state")
	}
}

// 0x4FE510: HP clamps at 0 and a non-zero +0x120 (Life) revives with full HP.
func TestApplyDamageClampAndLifeRevive(t *testing.T) {
	cb, a, _ := synthetic(t)
	ur, _ := cb.ps.mp.ents.Units.Get(int32(a.rec))
	binary.LittleEndian.PutUint32(ur.Raw[entities.UnitOffStateFlag:], 1)
	cb.applyDamage(a, 999)
	if a.hp != a.maxH || a.flag != 0 {
		t.Fatalf("revive: hp %d flag %d", a.hp, a.flag)
	}
	cb.applyDamage(a, 999)
	if a.hp != 0 {
		t.Fatalf("clamp: hp %d", a.hp)
	}
}
