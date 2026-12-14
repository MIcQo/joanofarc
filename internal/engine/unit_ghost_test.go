package engine

import (
	"testing"

	"joanofarc/internal/entities"
	"joanofarc/internal/rendering"
)

// ghostRig adds a horse (body shape 2) at x for rider v and links them.
func ghostRig(t *testing.T, x float32) (*combatSim, *cunit, *cunit) {
	t.Helper()
	cb, a, v := synthetic(t)
	a.act.pos = [3]float32{1500, 0, 0} // clear of the horse's box
	hr := cb.ps.mp.ents.Units.Add(entities.Unit{NationID: 2})
	horse := &cunit{rec: int(hr), nation: 2, hp: 50, maxH: 50, radius: 15, stability: 100, special: "HORSE",
		anim: v.anim, act: &missionActor{recno: hr, pos: [3]float32{x, 0, 0}}, shape: horseBoxShape()}
	cb.units[int(hr)] = horse
	cb.order = append(cb.order, int(hr))
	groundRig(cb) // walk mesh under the units and the shipped foot cylinder
	putU16(cb.record(v).Raw[:], unitOffMount, uint16(hr))
	return cb, v, horse
}

// TestHDropGhostsMount: 0x48B460 action 0x4E makes the mount translucent for
// 3000 ms of game time; 0x5174E0 keeps it while another body overlaps it and
// ends it once the place is free; the soft alpha reference stays.
func TestHDropGhostsMount(t *testing.T) {
	cb, v, horse := ghostRig(t, 80) // on the rider's spot: blocked
	cb.hDrop(v)
	if on, _ := cb.ghostState(horse.rec); !on || horse.ghostAt != cb.clock+ghostMs {
		t.Fatalf("mount not ghosted: %v at %d", on, horse.ghostAt)
	}
	// Another body on the horse's spot blocks; its own rider does not.
	br := cb.ps.mp.ents.Units.Add(entities.Unit{NationID: 2})
	blk := &cunit{rec: int(br), nation: 2, hp: 50, maxH: 50, radius: 15, stability: 100,
		anim: v.anim, act: &missionActor{recno: br, pos: [3]float32{80, 0, 0}}, shape: footCylShape()}
	cb.units[int(br)] = blk
	cb.order = append(cb.order, int(br))
	for i := 0; i < 150; i++ { // 4950 ms, still overlapping
		cb.tick(33)
	}
	if !horse.ghost {
		t.Fatal("ghost ended while the place is blocked")
	}
	blk.act.pos[0] = 500
	cb.tick(33)
	if on, ghosted := cb.ghostState(horse.rec); on || !ghosted {
		t.Fatalf("free place: on %v ghosted %v", on, ghosted)
	}
}

// TestGhostFrameIndependence: with a free place the ghost ends at the first
// tick past 3000 ms at 2 ms and at 33 ms frames (within one frame).
func TestGhostFrameIndependence(t *testing.T) {
	end := func(step int) int {
		cb, v, horse := ghostRig(t, 300)
		cb.hDrop(v)
		for el := 0; el < 5000; el += step {
			if !horse.ghost {
				return el
			}
			cb.tick(step)
		}
		return -1
	}
	a, b := end(2), end(33)
	if a < ghostMs || a > ghostMs+2*2 || b < ghostMs || b > ghostMs+2*33 {
		t.Fatalf("ghost end %d ms at 2 ms frames, %d ms at 33 ms frames", a, b)
	}
}

// TestApplyGhostPlanes: body alpha 0xAA, attachments 0x60, transparent pass
// and soft alpha reference while on; only the soft reference once off.
func TestApplyGhostPlanes(t *testing.T) {
	ps := []rendering.RenderPlane{{Diffuse: [4]float32{1, 1, 1, 1}}, {}, {Diffuse: [4]float32{1, 1, 1, 1}}}
	applyGhost(ps, 2, true)
	if ps[0].Diffuse[3] != float32(0xAA)/255 || ps[1].Diffuse[3] != float32(0xAA)/255 ||
		ps[2].Diffuse[3] != float32(0x60)/255 || !ps[0].Transparent || !ps[2].Transparent {
		t.Fatalf("on: %+v", ps)
	}
	off := []rendering.RenderPlane{{Diffuse: [4]float32{1, 1, 1, 1}}}
	applyGhost(off, 1, false)
	if off[0].Transparent || off[0].Diffuse[3] != 1 || off[0].AlphaRef != rendering.AlphaRef(rendering.FlagSoftAlpha) {
		t.Fatalf("off: %+v", off[0])
	}
}

// TestGhostRiderDoesNotBlock: the fallen rider keeps its mount link in the
// port; standing on the horse's spot it must not keep the ghost on.
func TestGhostRiderDoesNotBlock(t *testing.T) {
	cb, v, horse := ghostRig(t, 300) // away from the hero (0) and unit 2 (50)
	v.act.pos = horse.act.pos
	cb.hDrop(v)
	for el := 0; el < 5000; el += 33 {
		cb.tick(33)
	}
	if horse.ghost {
		t.Fatal("rider on the horse's spot kept the ghost on")
	}
}

// 0x48B460 l.73-83 -> 0x482930(0): H_DROP clears the mount's rider link
// +0x1E6 and sets its +0x102; the rider keeps +0x1E2. While ghosted
// (collision kind 0) the horse does not block another rider's clearGround.
func TestHDropUnhooksMount(t *testing.T) {
	cb, v, horse := ghostRig(t, 80)
	hrRaw := cb.record(horse).Raw[:]
	putU16(hrRaw, unitOffRider, uint16(v.rec))
	cb.hDrop(v)
	if rdI16(hrRaw, unitOffRider) != 0 || rdI16(hrRaw, unitOffAIFlag) != 1 {
		t.Fatalf("mount +0x1E6 %d +0x102 %d", rdI16(hrRaw, unitOffRider), rdI16(hrRaw, unitOffAIFlag))
	}
	if rdI16(cb.record(v).Raw[:], unitOffMount) != horse.rec {
		t.Fatal("rider lost +0x1E2")
	}
	// Another unit standing on the ghosted horse: the horse does not block.
	putU16(cb.record(v).Raw[:], unitOffMount, 0)
	v.act.pos = horse.act.pos
	for _, o := range cb.units {
		if o != v && o != horse && o.act != nil {
			o.act.pos[0] = 5000 + float32(o.rec)*100
		}
	}
	if !cb.clearGround(v) {
		t.Fatal("ghosted horse blocks clearGround")
	}
	horse.ghost = false
	if cb.clearGround(v) {
		t.Fatal("solid horse does not block")
	}
}
