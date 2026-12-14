package engine

import (
	"encoding/binary"
	"math"
	"testing"
	"time"

	"joanofarc/internal/entities"
	"joanofarc/internal/physics"
	"joanofarc/internal/savecompat"
)

// Section 12 round trip of the shot recnos: the writer 0x482EA0 stores the
// slot count, the live records and the free stack; the load clears the live
// shots (0x4E9F10), restores the slots and free stack (0x482F70) and the
// first 0x4913C0 pass frees every launched record from the top recno down,
// leaving a never-launched record (+0x14 == 0) in its slot.
func TestShotSlotsSaveLoadRoundTrip(t *testing.T) {
	fsys, _ := saveTestFS(t)
	s := bringUp(t, fsys, 1)
	cb, a, _ := synthetic(t)
	cb.sysClock.GameTimeMS = 1000 // DAT_00A500BA at the launches
	var shots []*shot
	for i := 0; i < 5; i++ {
		sh := &shot{pr: &physics.Projectile{Pos: [3]float32{float32(i), 0, 0}, Launch: [3]float32{7, 8, 0}}, shooter: a.rec, fam: physics.FamSTM}
		sh.pr.Params.TL, sh.pr.Params.DL, sh.pr.Params.GL = 4000, 2500, 1
		cb.addShot(sh)
		shots = append(shots, sh)
	}
	shots[4].launch = 0                                                           // slot 5 never launched
	cb.dropShots(func(sh *shot) bool { return sh == shots[1] || sh == shots[3] }) // frees 4 then 2
	s.throwsOut = cb.exportShotSlots
	// A flight item in the item array (world position +0x56).
	it := entities.Item{Class: 11} // base record only
	itemPos := [3]float32{123, 456, 7}
	for k, f := range itemPos {
		binary.LittleEndian.PutUint32(it.Raw[itemOffPos+4*k:], math.Float32bits(f))
	}
	item := s.m.ents.Items.Add(it)
	out, err := s.SaveBytes(time.Unix(1_700_000_000, 0), "shots", false)
	if err != nil {
		t.Fatal(err)
	}
	sf, err := savecompat.ParseSAV(out, savecompat.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	th := sf.Sections[11].Throws
	if th == nil || len(th.Slots) != 5 {
		t.Fatalf("section 12 slots %+v", th)
	}
	for i, live := range []bool{true, false, true, false, true} {
		if th.Slots[i].Live != live {
			t.Fatalf("slot %d live %v", i+1, th.Slots[i].Live)
		}
	}
	r3 := th.Slots[2].Item.Raw[:]
	le := binary.LittleEndian
	if le.Uint32(r3[throwOffRecno:]) != 3 || le.Uint32(r3[throwOffLaunch:]) != 1000 || int(le.Uint32(r3[throwOffAttacker:])) != a.rec ||
		le.Uint32(r3[throwOffFamily:]) != physics.FamSTM || le.Uint32(r3[throwOffTL:]) != 4000 || le.Uint32(r3[throwOffDL:]) != 2500 {
		t.Fatalf("record 3 fields % x", r3[:0x3A])
	}
	if len(th.FreeList) != 2 || th.FreeList[0].Recno != 4 || th.FreeList[1].Recno != 2 {
		t.Fatalf("free stack %+v, want 4, 2", th.FreeList)
	}

	s2 := bringUp(t, fsys, 1)
	cb2, a2, _ := synthetic(t)
	cb2.addShot(&shot{pr: &physics.Projectile{}, shooter: a2.rec}) // live before the load: cleared
	s2.throwsIn = cb2.loadShotSlots
	// Record 1 names a flight item that the saved item array holds: it is
	// visible to 0x467C30 at the item's +0x56 until the first sweep.
	binary.LittleEndian.PutUint32(th.Slots[0].Item.Raw[throwOffItem:], uint32(item))
	if _, err := s2.Load(sf); err != nil {
		t.Fatal(err)
	}
	if len(cb2.shots) != 3 {
		t.Fatalf("%d restored records, want 3 (the pre-load shot is cleared)", len(cb2.shots))
	}
	for _, sh := range cb2.shots {
		if !sh.noBody {
			t.Fatalf("slot %d has a body", sh.recno)
		}
		if vis := !sh.dead; vis != (sh.recno == 1) {
			t.Fatalf("slot %d visible %v", sh.recno, vis)
		}
	}
	if cb2.shots[0].pr.Pos != itemPos || cb2.shots[0].shooter != a.rec {
		t.Fatalf("restored record 1 at %v shooter %d, want %v / %d", cb2.shots[0].pr.Pos, cb2.shots[0].shooter, itemPos, a.rec)
	}
	// The first sweep deletes launched 3 then 1 (5 was never launched).
	cb2.stepShots(33)
	if len(cb2.shots) != 1 || cb2.shots[0].recno != 5 {
		t.Fatalf("after the first sweep: %d records", len(cb2.shots))
	}
	// Free stack: saved [4 2], then 3 and 1: pops 1, 3, 2, 4, then slot 6.
	for _, want := range []int32{1, 3, 2, 4, 6} {
		sh := &shot{pr: &physics.Projectile{}, shooter: a2.rec}
		cb2.addShot(sh)
		if sh.recno != want {
			t.Fatalf("after load: slot %d, want %d", sh.recno, want)
		}
	}
}

// A hit record keeps its slot until the next sweep (0x4E6FB0 in physics,
// deletion in the following frame's 0x4913C0) and is written as finished;
// a record that came to rest stays visible to 0x467C30 until that sweep.
func TestShotSlotSweepTiming(t *testing.T) {
	rt, cb, a, v := projRig(t)
	fly := &shot{pr: &physics.Projectile{Pos: [3]float32{70, 0, 30}, Velocity: [3]float32{-30, 0, 0}}, shooter: v.rec}
	cb.addShot(fly) // slot 1: v's arrow crosses a at x 50 this step
	rest := &shot{pr: &physics.Projectile{Pos: [3]float32{50, 300, 0}}, shooter: v.rec}
	cb.addShot(rest) // slot 2: parked, comes to rest in this frame's physics
	cb.stepShots(33)
	rest.pr.Landed = true // the body's at-rest flag set by this physics step
	if !fly.dead {
		t.Fatalf("arrow did not hit a")
	}
	if len(cb.shots) != 2 {
		t.Fatalf("%d records after the hit frame, want 2 (both wait for the sweep)", len(cb.shots))
	}
	out := cb.exportShotSlots()
	r1 := out.Slots[0].Item.Raw[:]
	if !out.Slots[0].Live || binary.LittleEndian.Uint16(r1[throwOffFinished:]) != 1 || binary.LittleEndian.Uint32(r1[throwOffAttacker:]) != 0 {
		t.Fatalf("hit record not written as finished: % x", r1[:0x2E])
	}
	// Next frame's AI think: the hit record is invisible, the resting one is not.
	if got := rt.NearestHostileProjectile(a.rec, 1000); got != 2 {
		t.Fatalf("visible record %d, want the resting 2", got)
	}
	// A launch in that frame (before the sweep) cannot reuse slot 1 or 2.
	n := &shot{pr: &physics.Projectile{Pos: [3]float32{0, 900, 0}}, shooter: v.rec}
	cb.addShot(n)
	if n.recno != 3 {
		t.Fatalf("pre-sweep launch slot %d, want 3", n.recno)
	}
	cb.stepShots(33) // the sweep frees 2 then 1
	if got := rt.NearestHostileProjectile(a.rec, 1000); got == 2 || got == 1 {
		t.Fatalf("swept record %d still visible", got)
	}
	m := &shot{pr: &physics.Projectile{}, shooter: v.rec}
	cb.addShot(m)
	if m.recno != 1 {
		t.Fatalf("post-sweep launch slot %d, want 1", m.recno)
	}
}

// A removed unit's shots stay in flight (no unit delete touches
// throw_item_array); on contact a shot whose attacker is gone is consumed
// without an event (0x514C40 l.40-45).
func TestRemovedShooterKeepsShot(t *testing.T) {
	cb, a, v := synthetic(t)
	ps := cb.ps
	ps.cb = cb
	ps.mp.actors = []*missionActor{a.act, v.act}
	sh := &shot{pr: &physics.Projectile{Pos: [3]float32{60, 0, 0}}, shooter: a.rec}
	cb.addShot(sh)
	ps.removeMissionActor(a.act)
	if len(cb.shots) != 1 || cb.shots[0] != sh {
		t.Fatal("the removed shooter's shot was dropped")
	}
	hp, seed := v.hp, cb.rng.Seed()
	cb.arrowHit(sh, v)
	if v.hp != hp {
		t.Fatal("a shot of a gone attacker did damage")
	}
	if cb.rng.Seed() != seed {
		t.Fatal("a gone attacker's unit hit drew the deflect roll (0x514C40 returns before any event)")
	}
	// Control: with the attacker present the deflect roll is drawn.
	sh2 := &shot{pr: &physics.Projectile{Pos: [3]float32{60, 0, 0}}, shooter: v.rec}
	cb.addShot(sh2)
	w := cb.units[cb.hero]
	cb.arrowHit(sh2, w)
	if cb.rng.Seed() == seed {
		t.Fatal("control hit drew nothing")
	}
}

// A shot launched before the first combat tick (combat clock still 0) is
// stamped with the game clock DAT_00A500BA, which the original seeds with
// timeGetTime and never shows 0, so the sweep 0x4913C0 deletes it and frees
// its slot.
func TestShotBeforeFirstCombatTickIsSwept(t *testing.T) {
	cb, a, _ := synthetic(t)
	if cb.clock != 0 {
		t.Fatalf("combat clock %d before the first tick", cb.clock)
	}
	sh := &shot{pr: &physics.Projectile{}, shooter: a.rec}
	cb.addShot(sh)
	if sh.launch != uint32(cb.sysClock.GameTimeMS) || sh.launch == 0 {
		t.Fatalf("launch stamp %d, want the game clock %d", sh.launch, cb.sysClock.GameTimeMS)
	}
	sh.pr.Landed = true // came to rest in the physics step
	cb.stepShots(33)
	if len(cb.shots) != 0 {
		t.Fatal("the record was not swept: its slot leaks")
	}
	n := &shot{pr: &physics.Projectile{}, shooter: a.rec}
	cb.addShot(n)
	if n.recno != 1 {
		t.Fatalf("slot %d, want the freed 1", n.recno)
	}
}
