package ui

import "testing"

func TestLevelBannerPhasesAndFrameIndependence(t *testing.T) {
	run := func(step int64, until int64) (BannerPhase, bool) {
		var b LevelBanner
		b.Start(5)
		for el := int64(0); el < until; el += step {
			b.Advance(step)
		}
		ph, _ := b.Phase()
		return ph, b.Active
	}
	for _, c := range []struct {
		at int64
		ph BannerPhase
	}{{100, BannerRamp}, {600, BannerHold1}, {2600, BannerHold1}, {2900, BannerSwap}, {3100, BannerHold2}, {5100, BannerHold2}, {5400, BannerFade}} {
		for _, step := range []int64{2, 33} {
			// land mid-phase: both step sizes overshoot by < step
			if ph, act := run(step, c.at); ph != c.ph || !act {
				t.Fatalf("t=%d step=%d: phase %v active %v, want %v", c.at, step, ph, act, c.ph)
			}
		}
	}
	if _, act := run(33, 7000); act {
		t.Fatal("banner must clear itself after the final fade")
	}
}

func TestLevelBannerDrawsSprites(t *testing.T) {
	var b LevelBanner
	f := newFake().add(TableMGEXP, "LEVELUP0", 200, 100, 0, 0)
	if len(BuildLevelBanner(f, Default, &b).Cmds) != 0 {
		t.Fatal("inactive banner draws nothing")
	}
	b.Start(3)
	b.Advance(250) // half ramp: scaled to 50 %
	c := BuildLevelBanner(f, Default, &b).Cmds
	if len(c) != 1 || c[0].DstW != 100 || c[0].X != 1024-100-50 {
		t.Fatalf("ramp draw %+v", c)
	}
}

// The level number is drawn with the MGEXP digit sprites l<d>_<n> at an 80 px pitch;
// LEVELn shifts left by digits*80 [C: i32 sec 2].
func TestLevelBannerDigitSprites(t *testing.T) {
	f := newFake().add(TableMGEXP, "LEVEL1", 200, 100, 0, 0).add(TableMGEXP, "l1_1", 80, 100, 0, 0).add(TableMGEXP, "l2_1", 80, 100, 0, 0)
	var b LevelBanner
	b.Start(12)
	b.Advance(LevelBannerRampMs + LevelBannerHoldMs + levelBannerSwapMs + 10) // second hold, scale 1
	var got = map[string]int{}
	for _, c := range BuildLevelBanner(f, Default, &b).Cmds {
		got[c.Sprite] = c.X
	}
	// units digit (2) at 1024-80, tens digit (1) at 1024-160; LEVEL1 at 1024-200 minus 2*80.
	if got["l2_1"] != 1024-80 || got["l1_1"] != 1024-160 || got["LEVEL1"] != 1024-200-160 {
		t.Fatalf("banner x positions %v", got)
	}
}

// 2 ms and 33 ms frames reach the same draw at the same elapsed time.
func TestLevelBannerDrawFrameIndependent(t *testing.T) {
	f := newFake().add(TableMGEXP, "LEVEL1", 200, 100, 0, 0).add(TableMGEXP, "l7_1", 80, 100, 0, 0)
	draw := func(step int64) string {
		var b LevelBanner
		b.Start(7)
		for el := int64(0); el < 3000; el += step {
			b.Advance(step)
		}
		b.elapsed = 2900 // exact comparison point
		return BuildLevelBanner(f, Default, &b).String()
	}
	if draw(2) != draw(33) {
		t.Fatal("banner draw depends on frame length")
	}
}
