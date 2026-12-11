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
	}{{100, BannerRamp}, {600, BannerHold1}, {2600, BannerHold1}, {2900, BannerSwap}, {3300, BannerHold2}, {5300, BannerHold2}, {5700, BannerFade}} {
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
	f := newFake().add(TableMainGame, "LEVELUP0", 200, 100, 0, 0)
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
