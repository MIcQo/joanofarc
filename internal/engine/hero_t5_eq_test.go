package engine

import (
	"math"
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/entities"
	"joanofarc/internal/input"
	"joanofarc/internal/physics"
	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

// A knock-back hop of the hero runs through stepBodyAlone (the hero cannot
// move while reacting): the height at every common timestamp (multiples of
// 66 ms) is the same at 2 ms and 33 ms frames, not only the peak.
func TestHeroHopStepBodyAloneFrameLengthEquivalence(t *testing.T) {
	run := func(dt int) []float32 {
		cb, _, _ := synthetic(t)
		ps := cb.ps
		ps.cb = cb
		ps.mp.stage = &world.Stage{}
		ps.body = physics.Body{OnGround: true}
		cb.knockBack(cb.units[cb.hero], [3]float32{-10, 0, 0}, 3000, 4000, 1)
		var zs []float32
		for ms := dt; ms <= 660; ms += dt {
			ps.stepBodyAlone(dt)
			if ms%66 == 0 {
				zs = append(zs, ps.body.Z)
			}
		}
		return zs
	}
	a, b := run(2), run(33)
	if len(a) != 10 || len(b) != 10 {
		t.Fatalf("samples %d %d", len(a), len(b))
	}
	peak := float32(0)
	for i := range a {
		if math.Abs(float64(a[i]-b[i])) > 1e-4 {
			t.Fatalf("t=%dms: %v vs %v", (i+1)*66, a[i], b[i])
		}
		peak = max(peak, a[i])
	}
	if peak < 0.05 {
		t.Fatalf("no hop: %v", peak)
	}
}

// The rush chord (forward double tap within 300 ms) arms on the same
// simulated gap at 2 ms and 33 ms frame lengths.
func TestRushChordWindowFrameLength(t *testing.T) {
	arm := func(dt, gapMs int) bool {
		cb, _, _ := synthetic(t)
		ps := cb.ps
		ps.cb = cb
		cb.clock = 1000 // 0 is the unset stamp of the first tap
		tap := func() {
			var f input.Frame
			f.Pressed[input.ActMoveForward] = true
			ps.heroControls(&f, dt)
		}
		tap()
		for ms := 0; ms < gapMs; ms += dt {
			cb.clock += uint32(dt)
		}
		tap()
		return ps.rushUntil != 0
	}
	for _, dt := range []int{2, 33} {
		if !arm(dt, 264) {
			t.Fatalf("dt %d: 264 ms gap must arm", dt)
		}
		if arm(dt, 330) {
			t.Fatalf("dt %d: 330 ms gap must not arm", dt)
		}
	}
}

// An arrow's flight does not depend on the frame length: same position at
// every common timestamp.
func TestArrowFlightFrameLengthEquivalence(t *testing.T) {
	run := func(dt int) [][3]float32 {
		cb, _, _ := synthetic(t)
		cb.arw = resources.ProjectileParams{TL: 3000, DL: 5000, M: 0.1, MXD: 5000, FC: 40, GL: 1, AV: 8000}
		cb.shots = nil
		cb.launchArrow(cb.units[cb.hero], [3]float32{0, 3000, 100})
		if len(cb.shots) != 1 {
			t.Fatal("no arrow")
		}
		var out [][3]float32
		sh := cb.shots[0]
		for ms := dt; ms <= 660; ms += dt {
			cb.stepShots(dt)
			if ms%66 == 0 {
				out = append(out, sh.pr.Pos)
			}
		}
		return out
	}
	a, b := run(2), run(33)
	if len(a) != 10 || len(b) != 10 {
		t.Fatalf("samples %d %d", len(a), len(b))
	}
	for i := range a {
		for k := 0; k < 3; k++ {
			if math.Abs(float64(a[i][k]-b[i][k])) > 0.5 {
				t.Fatalf("t=%dms axis %d: %v vs %v", (i+1)*66, k, a[i], b[i])
			}
		}
	}
	if a[9][1] < 100 {
		t.Fatalf("the arrow did not fly: %v", a[9])
	}
}

// LARGE_WEAPON_PUSH crew slots: world positions from the engine pose, one
// reservation per unit, occupation and release keep the arrays and the unit
// links consistent.
func TestSiegeCrewSlotsReserveOccupyRelease(t *testing.T) {
	cb, eng, crew, _ := crewFixture(t, "BATTERING_RAM", "M", "F")
	ps := cb.ps
	rt := &aiRuntime{ps: ps, cb: cb, ents: map[int]*aiEnt{}, hero: cb.hero}
	rt.ents[eng.rec] = &aiEnt{rec: eng.rec, act: eng.act}
	for _, c := range crew {
		rt.ents[c.rec] = &aiEnt{rec: c.rec, act: c.act}
	}
	// start from empty slots
	arr := ps.mp.script.Side().Attach[eng.rec]
	for i := range arr.Occ {
		arr.Occ[i] = 0
	}
	eng.act.pos = [3]float32{100, 200, 0}
	eng.act.heading = 90 // the slot offset (10,0) turns to (0,10)
	slots := rt.EngineSlots(eng.rec)
	if len(slots) != 2 || slots[0].Kind != 1 || slots[1].Kind != 2 {
		t.Fatalf("slots %+v", slots)
	}
	if slots[0].X != 100 || slots[0].Y != 210 || slots[1].Y != 220 {
		t.Fatalf("slot positions %+v %+v", slots[0], slots[1])
	}
	u := crew[0].rec
	rt.Reserve(eng.rec, 0, u)
	rt.Reserve(eng.rec, 1, u) // the old candidate's reservation is freed
	if arr.Res[0] != 0 || arr.Res[1] != u {
		t.Fatalf("reservations %v", arr.Res)
	}
	rt.Occupy(u, eng.rec, 1)
	if arr.Occ[1] != u || arr.Res[1] != 0 || rt.EngineOf(u) != eng.rec {
		t.Fatalf("occupy: %+v engine %d", arr, rt.EngineOf(u))
	}
	if crew[0].act.heading != 90+0 {
		t.Fatalf("crew faces the engine: %v", crew[0].act.heading)
	}
	rt.ReleaseSlot(u) // 0x535020: the unit's link only, the engine's arrays stay
	if arr.Occ[1] != u || rt.EngineOf(u) != 0 || rt.CachedSlot(u) != -1 {
		t.Fatalf("release: %+v", arr)
	}
	if !rt.EngineValid(eng.rec) {
		t.Fatal("a live engine with slots is valid")
	}
	er, _ := ps.mp.ents.Units.Get(int32(eng.rec))
	er.HP = 0
	if rt.EngineValid(eng.rec) || !rt.EngineGone(eng.rec) {
		t.Fatal("a dead engine is gone")
	}
	_ = ai.Slot{}
	_ = entities.Unit{}
}

// 0x430480 l.93-125: ctl+0x82 is refreshed on every frame with a key press,
// so another key pressed between the two forward taps cancels the tap, and
// a forward press together with a strafe press still records forward.
func TestRushTapCancelledByOtherKey(t *testing.T) {
	run := func(mid input.Action, first ...input.Action) bool {
		cb, _, _ := synthetic(t)
		ps := cb.ps
		ps.cb = cb
		cb.clock = 1000
		press := func(a ...input.Action) {
			var f input.Frame
			for _, k := range a {
				f.Pressed[k] = true
			}
			ps.heroControls(&f, 33)
			cb.clock += 66
		}
		press(first...)
		if mid != 0 {
			press(mid)
		}
		press(input.ActMoveForward)
		return ps.rushUntil != 0
	}
	if !run(0, input.ActMoveForward) {
		t.Fatal("plain double tap must arm")
	}
	if run(input.ActUseEPItem, input.ActMoveForward) {
		t.Fatal("a key press between the taps must cancel")
	}
	if !run(0, input.ActMoveForward, input.ActStrafeRight) {
		t.Fatal("forward with strafe on the first frame records forward (key 4 first)")
	}
	if run(0, input.ActMoveBack) {
		t.Fatal("back then forward is no forward tap")
	}
}
