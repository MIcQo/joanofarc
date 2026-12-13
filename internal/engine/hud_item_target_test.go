package engine

import (
	"testing"

	"joanofarc/internal/gameplay/structure"
)

func itemTestSession() (*playSession, *structure.Structure, *structure.Structure) {
	set := structure.NewSet()
	gate := structure.New(5, &structure.Proto{Class: structure.ClassGate, Struction: structure.StructGate, HP: 100}, [3]float32{}, 0, 0)
	gate.HP, gate.MaxHP = 300, 400
	trunk := structure.New(6, &structure.Proto{Class: structure.ClassObstacle, Struction: structure.StructTrunk, HP: 10}, [3]float32{}, 0, 0)
	set.Add(gate)
	set.Add(trunk)
	return &playSession{cb: &combatSim{structs: set}}, gate, trunk
}

// 0x6FE340: GATE snapshots the HP, the TRUNK obstacle keeps the stale value,
// item 0 clears; the panel width uses the gate max HP for GATE kind 3 and the
// type HP otherwise (bar scale 78).
func TestSetItemSnapshotAndStale(t *testing.T) {
	ps, _, _ := itemTestSession()
	ps.target.setItem(ps, 5)
	if !ps.target.item || ps.target.rec != 5 || ps.target.shownHP != 300 {
		t.Fatalf("gate set: %+v", ps.target)
	}
	info := ps.targetInfo()
	if info == nil || !info.Item || info.Icon != "GATE" || info.ItemW != 58 { // 300/400*78 = 58.5
		t.Fatalf("gate panel %+v", info)
	}
	ps.target.setItem(ps, 6) // obstacle: stale HP 300 kept, /10 * 78 overflows the sprite
	if ps.target.rec != 6 || ps.target.shownHP != 300 {
		t.Fatalf("trunk set: %+v", ps.target)
	}
	if info := ps.targetInfo(); info == nil || info.Icon != "TRUNK" || info.ItemW != int(int16(int32(float32(300)/10*78))) {
		t.Fatalf("trunk panel %+v", info)
	}
	ps.target.setItem(ps, 0)
	if ps.target.rec != 0 || ps.target.shownHP != 0 || !ps.target.item {
		t.Fatalf("clear: %+v", ps.target)
	}
	ps.target.setItem(ps, 6)
	if info := ps.targetInfo(); info == nil || info.ItemW != 0 {
		t.Fatalf("fresh trunk shows no bar: %+v", info)
	}
	ps.target.setItem(ps, 99) // invalid item: unchanged
	if ps.target.rec != 6 {
		t.Fatalf("invalid item changed the target: %+v", ps.target)
	}
}

// Ease +-40 for GATE items only, identical for 2 ms and 33 ms frames; timeout
// 3000 ms after the last set.
func TestItemTargetEaseFrameIndependent(t *testing.T) {
	for _, dt := range []int{2, 33} {
		ps, gate, trunk := itemTestSession()
		ps.target.setItem(ps, 5)
		gate.HP = 100 // damage lands after the snapshot
		for ms := 0; ms < 66; ms += dt {
			ps.mm.clock += int64(dt)
			ps.target.step(ps, dt)
		}
		if ps.target.shownHP != 220 {
			t.Fatalf("dt %d: shown %d want 220", dt, ps.target.shownHP)
		}
		for ms := 66; ms <= 3100; ms += dt {
			ps.mm.clock += int64(dt)
			ps.target.step(ps, dt)
		}
		if ps.target.rec != 0 {
			t.Fatalf("dt %d: item target must clear after 3000 ms", dt)
		}
		// an obstacle is never eased
		ps.target.setItem(ps, 6)
		ps.target.shownHP = 77
		trunk.HP = 1
		for ms := 0; ms < 200; ms += dt {
			ps.mm.clock += int64(dt)
			ps.target.step(ps, dt)
		}
		if ps.target.shownHP != 77 {
			t.Fatalf("dt %d: obstacle eased to %d", dt, ps.target.shownHP)
		}
	}
}

// structHit sets the panel only when the handler flagged the main character.
func TestStructHitHook(t *testing.T) {
	ps, gate, _ := itemTestSession()
	cb := ps.cb
	cb.ps = ps
	cb.structHit(gate, structure.Result{})
	if ps.target.rec != 0 {
		t.Fatal("no flag, no target")
	}
	cb.structHit(gate, structure.Result{HUDTarget: true})
	if ps.target.rec != 5 || !ps.target.item {
		t.Fatalf("flagged hit: %+v", ps.target)
	}
}

func TestOverheadNameText(t *testing.T) {
	if got := overheadNameText("French Archer Captain", 5); got != "French Archer Captain (5)" {
		t.Fatal(got)
	}
	var f overheadFlags
	if !f.nameOn() {
		t.Fatal("names default on")
	}
	f.toggle()
	if f.nameOn() {
		t.Fatal("F11 hides names")
	}
}
