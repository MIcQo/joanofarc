package engine

import (
	"testing"

	"joanofarc/internal/audio"
	"joanofarc/internal/resources"
)

func TestInWaterLastRegionAndStrictZ(t *testing.T) {
	regs := []resources.WaterRegion{
		{X: 100, Y: 100, Z: 10, Width: 200, Length: 200},
		{X: 100, Y: 100, Z: 50, Width: 20, Length: 20}, // later slot wins inside its box
	}
	if !inWater(regs, [3]float32{100, 100, 49}) || inWater(regs, [3]float32{100, 100, 50}) {
		t.Fatal("strictly below the last region z")
	}
	if !inWater(regs, [3]float32{150, 100, 5}) || inWater(regs, [3]float32{150, 100, 10}) || inWater(regs, [3]float32{400, 0, -9}) {
		t.Fatal("outer region / outside")
	}
}

func TestRangedSoundGate(t *testing.T) {
	if audio.RangedSoundGate("", "", false) || !audio.RangedSoundGate("CANNON", "", false) ||
		!audio.RangedSoundGate("", "Normal Range Weapon", false) || audio.RangedSoundGate("CANNON", "", true) ||
		!audio.RangedSoundGate("", "normal crossbow weapon", true) {
		t.Fatal("gate")
	}
}

func TestExplosiveReactionMountedFall(t *testing.T) {
	cb, a, v := synthetic(t)
	r := cb.record(v)
	r.Raw[unitOffMount] = 1
	cb.explosiveReaction(v, cb.pos(a), 0) // clear ground: H_DROP
	if v.action != 0x4E {
		t.Fatalf("action %#x want H_DROP", v.action)
	}
	v.action = 0
	a.act.pos = cb.pos(v) // another body overlaps: flinch instead
	cb.explosiveReaction(v, cb.pos(a), 0)
	if v.action != 0x23 {
		t.Fatalf("blocked probe action %#x want flinch", v.action)
	}
}

func TestRebindStateSwapsControl(t *testing.T) {
	cb, a, v := synthetic(t)
	ps := cb.ps
	h := &unitsHost{ents: ps.mp.ents}
	ps.mp.script = &missionScript{unitsHost: h, changes: map[int32]bool{}}
	h.State().Main[1] = a.rec
	ra, rv := cb.record(a), cb.record(v)
	rv.Raw[0x2A5] = 7
	ra.Raw[0x2BE] = 9
	ps.rebindState(v.rec)
	if h.State().Main[1] != v.rec || ra.Raw[0x102] != 1 || rv.Raw[0x102] != 0 {
		t.Fatal("controller / AI flags")
	}
	if rv.Raw[0x2BE] != 7 || rv.Raw[0x2A5] != 0 || ra.Raw[0x2A5] != 9 {
		t.Fatal("order records")
	}
}
