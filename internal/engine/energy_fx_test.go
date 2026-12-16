package engine

import (
	"testing"
	"time"

	"joanofarc/internal/animation"
)

// TestMission1EnergyAttackFXCleanup reproduces the post-use blinking glare
// bug after Joan's energy attack (JOAN_ATK_ENERGY_A) in Mission 1:
//  1. spawnSlot passes em.LockType as Follow (0x41A2A0 +0x2D = +0x1CD,
//     0x4991E0 param_7): 1 for Joan_Energy1 / Joan_B, 3 for Joan_B1.
//  2. When the camera looks away (!inView) after the attack begins, expired
//     emitters (EndMs != 0 && EndMs < nowMs) must NOT freeze in the 10-second
//     lazy-update path of PSystem.Tick; they must drain their particles and
//     be removed cleanly so no frozen glare blinks when the camera turns back.
//  3. When inView stays true, all energy attack emitters spawn, emit glare
//     particles, and completely clean up once EndMs + LifeTime has elapsed.
func TestMission1EnergyAttackFXCleanup(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	ps := eng.preview.play
	frames(eng, win, 2, 33*time.Millisecond)
	fx := ps.fx()
	if fx == nil {
		t.Fatal("nil particleFX")
	}

	row := ps.heroRow(animation.ActionKey{Position: "STAND", Movement: "ENGATK"})
	if row == nil {
		t.Fatal("no ENGATK row for JOAN")
	}

	// Phase 1: Camera away (!inView) after triggering energy attack.
	// Before the fix, Joan_Energy1 / converge / B1 froze in the 10-second
	// lazy branch past EndMs and stayed alive with live glare particles.
	before := len(fx.systems)
	ps.heroStart(row, 0x1E)
	after := len(fx.systems)
	if after-before != 3 {
		t.Fatalf("expected 3 energy attack emitters (Joan_Energy1, converge, B1), got %d", after-before)
	}
	wantFollow := map[string]uint8{"Joan_Energy1": 1, "converge": 1, "B1": 3}
	for i := before; i < after; i++ {
		s := fx.systems[i].sys
		if wf, ok := wantFollow[s.Def.Name]; ok && s.Follow != wf {
			t.Fatalf("emitter %q Follow = %d, want %d (0x41A2A0 LockType)", s.Def.Name, s.Follow, wf)
		}
	}

	// Step 80 frames (~2.64s, well past max EndMs 1200ms + LifeTime 1000ms)
	// while camera remains away (!inView).
	frames(eng, win, 80, 33*time.Millisecond)
	for _, s := range fx.systems {
		if s.tag == "" && (s.sys.Def.Name == "Joan_Energy1" || s.sys.Def.Name == "converge" || s.sys.Def.Name == "B1") {
			t.Fatalf("energy attack emitter %q lingered after EndMs while !inView (live=%d quads=%v end=%d now=%d)",
				s.sys.Def.Name, s.sys.Live(), s.sys.HasQuads(), s.sys.EndMs, fx.nowMs)
		}
	}

	// Phase 2: Camera on Joan (inView == true). Verify glare particles spawn
	// and then completely clean up.
	ps.cam.Mode = 0
	ps.pv.pose.PivotX, ps.pv.pose.PivotY, ps.pv.pose.PivotZ, ps.pv.pose.Distance = ps.pos[0], ps.pos[1], ps.pos[2], 250
	frames(eng, win, 2, 33*time.Millisecond)
	ps.heroStart(row, 0x1E)

	sawLive, sawFade, sawCore := false, false, false
	for f := 0; f < 180; f++ {
		ps.pv.pose.PivotX, ps.pv.pose.PivotY, ps.pv.pose.PivotZ, ps.pv.pose.Distance = ps.pos[0], ps.pos[1], ps.pos[2], 250
		frames(eng, win, 1, 16*time.Millisecond)
		for _, s := range fx.systems {
			if s.tag == "" && (s.sys.Def.Name == "Joan_Energy1" || s.sys.Def.Name == "converge") && s.sys.Live() > 0 {
				sawLive = true
				if s.sys.Def.Name == "converge" {
					planes := fx.modelParticles(nil, s.sys)
					// The byte fade can reach transparent black before expiry.
					for _, q := range s.sys.Seqs {
						if !q.Def.IsSmo {
							continue
						}
						for _, p := range q.Slots() {
							if !p.Alive() {
								continue
							}
							if p.RGBA == ([4]uint8{}) {
								sawFade = true
							}
						}
					}
					if len(planes) > 0 {
						sawCore = true
					}
					for _, pl := range planes {
						if pl.Diffuse == ([4]float32{}) {
							t.Fatalf("frame %d submits faded core as default white", f)
						}
					}
				}
			}
		}
	}
	if !sawFade || !sawCore {
		t.Fatalf("core visible=%v faded=%v", sawCore, sawFade)
	}
	if !sawLive {
		t.Fatal("expected live glare particles during in-view energy attack")
	}
	for _, s := range fx.systems {
		if s.tag == "" && (s.sys.Def.Name == "Joan_Energy1" || s.sys.Def.Name == "converge" || s.sys.Def.Name == "B1") {
			t.Fatalf("energy attack emitter %q lingered after in-view attack (live=%d end=%d now=%d)",
				s.sys.Def.Name, s.sys.Live(), s.sys.EndMs, fx.nowMs)
		}
	}
}
