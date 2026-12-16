package engine

import (
	"log/slog"
	"math"
	"testing"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

// Live-scenario test for Item 5: picking up weapons, armor, gold, and
// consumables (red potion both stored and drunk immediately) plays the
// "PICKUP" SFX at the picker's position (0x49DA30 -> 0x494810), while a
// refused food pickup does not play it.
func TestPickupPlaysSFXForWeaponsArmorGoldConsumables(t *testing.T) {
	_, ps := bootPlay(t, 1, false)
	runTicks(ps, 10)
	sc := ps.mp.script
	items := sc.unitsHost.items

	tab := newSoundRows(
		resources.SoundRow{SoundCode: "PICKUP", WaveFile: "pickup"},
	)
	dev := platform.NewFakeDevice()
	rt := newAudioRuntime(platform.NewMixer(dev, true), tab, nil, anyBank{}, nil, rng.New(1), slog.Default())
	ps.audio = rt

	o := ps.mp.stage.Origin
	worldPos := [3]float32{o[0] + ps.pos[0], o[1] + ps.pos[1], ps.pos[2]}

	cases := []struct {
		name      string
		code      string
		hurtHero  bool
		wantPlay  bool
		foodAllow bool
	}{
		{"weapon", "JOAN_SWORD", false, true, false},
		{"armor", "JOAN_ARMOR_LV1", false, true, false},
		{"gold", "GOLDCOIN", false, true, false},
		{"consumable_stored", "SMALLRED", false, true, false},
		{"consumable_drunk", "SMALLRED", true, true, false},
		{"food_refused", "S7_FOOD0", false, false, false},
		{"food_allowed", "S7_FOOD0", false, true, true},
	}

	hero := ps.heroCU()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			id := items.IDByCode(tc.code)
			if id == 0 {
				t.Fatalf("item %q not found in item.res", tc.code)
			}
			sc.State().FoodCanBePicked = tc.foodAllow
			if tc.hurtHero {
				hero.hp = 1
			} else {
				hero.hp = ps.cb.effMaxH(hero)
			}
			before := len(dev.Starts)
			rec := sc.spawnFloorItem(id, 1, 1, worldPos, 0, 0)
			if rec == 0 {
				t.Fatalf("failed to spawn %q", tc.code)
			}
			ps.pickupScan()
			got := len(dev.Starts) - before
			if tc.wantPlay && got != 1 {
				t.Fatalf("%s: expected 1 PICKUP SFX start, got %d", tc.code, got)
			}
			if !tc.wantPlay && got != 0 {
				t.Fatalf("%s: expected 0 PICKUP SFX starts when refused, got %d", tc.code, got)
			}
			// Clean up refused item so it does not interfere with later subtests.
			if !tc.wantPlay {
				sc.DeleteItem(rec)
				delete(sc.floor, int32(rec))
			}
		})
	}
}

// Live-scenario test for Item 6: skinned (.AM1) ground items loop their
// "default" animation clip from spawnClock (0x42F210 -> 0x5ABE30(..., 1, 0, 0)),
// while rigid (.SMO) ground items stay at their static floor pose (0x4903B0 is
// empty; there is no artificial yaw += omega * dt spin).
func TestGroundItemAnimLoopsDefaultClip(t *testing.T) {
	_, ps := bootPlay(t, 1, false)
	runTicks(ps, 10)
	sc := ps.mp.script
	items := sc.unitsHost.items
	wo := ps.pv.objs
	o := ps.mp.stage.Origin

	// Spawn a skinned .AM1 item (SMALLRED) and a rigid .SMO item (ENGLISH_ARROW)
	// far enough from the hero that pickupScan does not consume them.
	am1Pos := [3]float32{o[0] + ps.pos[0] + 500, o[1] + ps.pos[1], ps.pos[2]}
	smoPos := [3]float32{o[0] + ps.pos[0] - 500, o[1] + ps.pos[1], ps.pos[2]}

	redID := items.IDByCode("SMALLRED")
	arwID := items.IDByCode("ENGLISH_ARROW")
	if redID == 0 || arwID == 0 {
		t.Fatalf("missing items: SMALLRED=%d ENGLISH_ARROW=%d", redID, arwID)
	}
	redRec := sc.spawnFloorItem(redID, 1, 1, am1Pos, 0, 0)
	arwRec := sc.spawnFloorItem(arwID, 1, 1, smoPos, 0, 0)
	if redRec == 0 || arwRec == 0 {
		t.Fatal("failed to spawn floor items")
	}
	spawnClock := sc.floor[int32(redRec)].spawnClock

	sampleAt := func(clock uint32) (am1Pal [][16]float32, smoModel [16]float32) {
		ps.mm.clock = int64(clock)
		planes := wo.groundItemPlanes(nil)
		for _, pl := range planes {
			if pl.Name != "item" {
				continue
			}
			if len(pl.Bones) > 0 && am1Pal == nil {
				am1Pal = append([][16]float32(nil), pl.Bones...)
			}
			if len(pl.Bones) == 0 && math.Abs(float64(pl.Model[12]-(smoPos[0]-o[0]))) < 1 {
				smoModel = pl.Model
			}
		}
		return am1Pal, smoModel
	}

	pal0, smo0 := sampleAt(spawnClock)
	if len(pal0) == 0 {
		t.Fatal("SMALLRED (.AM1) produced no skinned planes")
	}
	palMid, smoMid := sampleAt(spawnClock + 250)
	if len(palMid) != len(pal0) {
		t.Fatalf("palette length changed: %d vs %d", len(palMid), len(pal0))
	}

	// Verify the .AM1 bone palette actually animates over time (not frozen at rest pose).
	maxDiff := 0.0
	for b := range pal0 {
		for k := 0; k < 16; k++ {
			if d := math.Abs(float64(palMid[b][k] - pal0[b][k])); d > maxDiff {
				maxDiff = d
			}
		}
	}
	if maxDiff < 1e-3 {
		t.Fatalf("SMALLRED .AM1 ground item bone palette did not animate over 250 ms (maxDiff=%v)", maxDiff)
	}

	// Verify looping: sampling at spawnClock + clipDuration + 250 matches spawnClock + 250.
	m := wo.model("smallred.am1", "item")
	if m == nil || wo.anims[m] == nil {
		t.Fatal("expected loaded clip library for smallred.am1")
	}
	clip, ok := wo.anims[m].lib.Clip("default")
	if !ok || clip.DurationMs() <= 0 {
		t.Fatalf("expected positive-duration default clip for smallred.am1, got ok=%v dur=%v", ok, clip.DurationMs())
	}
	dur := uint32(math.Round(float64(clip.DurationMs())))
	palWrap, smoWrap := sampleAt(spawnClock + dur + 250)
	wrapDiff := 0.0
	for b := range palMid {
		for k := 0; k < 16; k++ {
			if d := math.Abs(float64(palWrap[b][k] - palMid[b][k])); d > wrapDiff {
				wrapDiff = d
			}
		}
	}
	if wrapDiff > 1e-2 {
		t.Fatalf("SMALLRED default clip did not loop cleanly at dur=%d ms (wrapDiff=%v)", dur, wrapDiff)
	}

	// Verify rigid .SMO ground item does NOT spin in place.
	if smo0 != smoMid || smo0 != smoWrap {
		t.Fatalf("rigid .SMO item model transform changed over time: %v -> %v -> %v", smo0, smoMid, smoWrap)
	}
}
