package engine

import (
	"math"
	"testing"
	"time"

	"joanofarc/internal/input"
	"joanofarc/internal/physics"
)

// The gate gets the mount's kind: a horse needs the rider's +0x173.
func TestMountGateUsesMountKind(t *testing.T) {
	if physics.MountAllowed(false, 2, 0, 1) || !physics.MountAllowed(false, 2, 1, 0) ||
		!physics.MountAllowed(false, 3, 0, 1) || physics.MountAllowed(false, 0, 1, 1) || physics.MountAllowed(true, 2, 1, 1) {
		t.Fatal("0x42A4D0 table")
	}
}

// liveHorse turns the nearest non-hero unit into a free horse beside the hero.
func liveHorse(t *testing.T, ps *playSession) *cunit {
	t.Helper()
	for _, rec := range ps.cb.order {
		cu := ps.cb.units[rec]
		if cu == nil || cu.hero || cu.act == nil {
			continue
		}
		cu.special = "HORSE"
		cu.act.pos = [3]float32{ps.pos[0] + 30, ps.pos[1], ps.pos[2]}
		cu.act.mover = nil
		return cu
	}
	t.Skip("no unit to ride")
	return nil
}

// Live path: INTERACT mounts a free horse in reach (gate by the horse kind),
// the back key moves backwards, the strafe keys turn the horse, and INTERACT
// on a standing horse dismounts.
func TestMountRideDismountLive(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	ps := eng.preview.play
	frames(eng, win, 1, 33*time.Millisecond)
	h := liveHorse(t, ps)
	u, _ := ps.mp.ents.Units.Get(ps.recno)
	if ps.mountInteract() && ps.mountOf(int(ps.recno)) != 0 {
		t.Log("hero table has H_IDLE: gate passed through the fallback")
	} else {
		putU32(u.Raw[:], unitOffHorseSet, 1)
		if !ps.mountInteract() {
			t.Fatalf("mount refused (refused %d)", ps.mstats.Refused)
		}
	}
	if ps.mountOf(int(ps.recno)) != h.rec || ps.mstats.Mounts != 1 {
		t.Fatal("not linked")
	}
	if m, _ := ps.mp.ents.Units.Get(int32(h.rec)); rdI16(m.Raw[:], unitOffRider) != int(ps.recno) {
		t.Fatal("horse +0x1E6 not set")
	}
	ps.cb.get(int(ps.recno)).action = 0
	start, hd := ps.pos, ps.heading
	r := float64(hd) * math.Pi / 180
	for i := 0; i < 30; i++ {
		ps.rideLocomote(input.Intent{Forward: -1}, 33)
	}
	dx, dy := float64(ps.pos[0]-start[0]), float64(ps.pos[1]-start[1])
	if along := dx*math.Cos(r) + dy*math.Sin(r); along > -20 {
		t.Fatalf("back did not move backwards: %v", along)
	}
	for i := 0; i < 3; i++ {
		ps.rideLocomote(input.Intent{Strafe: 1}, 33)
	}
	if ps.heading != hd { // only the mounted step's 0x43DAB0 turns the horse (ride_kj_test.go)
		t.Fatalf("a strafe intent turned the horse: %v", wrap180(ps.heading-hd))
	}
	for i := 0; i < 60; i++ {
		ps.rideLocomote(input.Intent{}, 33)
	}
	if !ps.mountInteract() || ps.mountOf(int(ps.recno)) != 0 || ps.mstats.Dismounts != 1 {
		t.Fatalf("dismount failed (refused %d, vel %v)", ps.mstats.Refused, ps.ride.vel)
	}
}

// The ride servo and the back issue are frame-length independent: the same
// 990 ms with 2 ms and 33 ms frames ends at the same pose.
func TestRideBackFrameIndependent(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	ps := eng.preview.play
	frames(eng, win, 1, 33*time.Millisecond)
	h := liveHorse(t, ps)
	ps.linkMount(int(ps.recno), h.rec)
	start, hd := ps.pos, ps.heading
	run := func(dt int) ([3]float32, float32) {
		ps.pos, ps.heading, ps.ride = start, hd, rideState{}
		for t := 0; t < 990; t += dt {
			ps.rideLocomote(input.Intent{Forward: -1}, dt)
		}
		return ps.pos, ps.heading
	}
	p2, h2 := run(2)
	p33, h33 := run(33)
	if math.Abs(float64(p2[0]-p33[0])) > 0.01 || math.Abs(float64(p2[1]-p33[1])) > 0.01 || math.Abs(float64(wrap180(h2-h33))) > 0.01 {
		t.Fatalf("2 ms %v %v vs 33 ms %v %v", p2, h2, p33, h33)
	}
}

// After a gallop the horse coasts on friction; once it is below the moving
// threshold the hero can dismount (no exact-zero test).
func TestDismountAfterGallop(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	ps := eng.preview.play
	frames(eng, win, 1, 33*time.Millisecond)
	h := liveHorse(t, ps)
	ps.linkMount(int(ps.recno), h.rec)
	ps.cb.get(int(ps.recno)).action = 0
	start := ps.pos
	for i := 0; i < 60; i++ { // 2 s: gallop
		ps.rideLocomote(input.Intent{Forward: 1}, 33)
	}
	if !ps.ride.gallop {
		t.Fatal("no gallop")
	}
	for i := 0; i < 90 && ps.ride.horseMoving(); i++ {
		ps.rideLocomote(input.Intent{}, 33)
	}
	if ps.ride.horseMoving() {
		t.Fatalf("still coasting after 3 s: %v", ps.ride.vel)
	}
	ps.pos = start // back on open ground for the side test
	if !ps.mountInteract() || ps.mountOf(int(ps.recno)) != 0 {
		t.Fatalf("dismount refused (vel %v, refused %d)", ps.ride.vel, ps.mstats.Refused)
	}
}
