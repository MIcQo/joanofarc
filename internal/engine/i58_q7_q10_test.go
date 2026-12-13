package engine

import (
	"testing"

	"joanofarc/internal/physics"
)

// i58 Q10 (0x6A45A0 l.773-793): a knocked body that runs into another unit
// passes its force on; flinch above 3000, knock-down from 6000.
func TestKnockChainBetweenBodies(t *testing.T) {
	for _, tc := range []struct {
		f      float32
		action int
		down   bool
	}{{2500, 0, false}, {4000, 0x23, false}, {7000, 0, true}} {
		var res [2]struct {
			action int
			active bool
		}
		for i, dt := range []int{2, 33} {
			cb, a, v := synthetic(t)
			a.act.pos[0] = 60 // overlaps v (x 80) once it moves: radii 15 + 15
			cb.applyKnock(a, [2]float32{1, 0}, tc.f, 0)
			for n := 0; n < 200/dt; n++ {
				cb.stepKnock(dt)
			}
			res[i].action, res[i].active = v.action, v.knock.Active()
			if tc.f > 2500 && v.knockF[0] != tc.f {
				t.Fatalf("f=%v dt=%d: victim force %v", tc.f, dt, v.knockF)
			}
			if tc.down && (v.action < 0x40 || v.action > 0x42) {
				t.Fatalf("dt=%d: no knock-down, action %#x", dt, v.action)
			}
			if !tc.down && v.action != tc.action {
				t.Fatalf("f=%v dt=%d: action %#x want %#x", tc.f, dt, v.action, tc.action)
			}
		}
		if res[0].action != res[1].action && !tc.down {
			t.Errorf("f=%v: frame-length dependent %v", tc.f, res)
		}
	}
}

// i58 Q7: the root-motion branch is skipped while turning, seated, on action
// 0x2A or dead (unless 0x3B).
func TestAIRootMotionGates(t *testing.T) {
	cb, a, _ := synthetic(t)
	rt := &aiRuntime{cb: cb}
	en := &aiEnt{rec: a.rec, act: a.act}
	a.action = 0x1C
	if rt.rootMotionGated(en) {
		t.Fatal("plain attack gated")
	}
	a.act.mover = &physics.Mover{Turning: true}
	if !rt.rootMotionGated(en) {
		t.Fatal("turning not gated")
	}
	a.act.mover = nil
	a.action = 0x2A
	if !rt.rootMotionGated(en) {
		t.Fatal("action 0x2A not gated")
	}
	a.action = 0x3B
	if rt.rootMotionGated(en) {
		t.Fatal("0x3B gated")
	}
	a.action = 0x1C
	rec := cb.record(a)
	rec.Raw[unitOffAttEngine] = 1
	if !rt.rootMotionGated(en) {
		t.Fatal("seated not gated")
	}
}
