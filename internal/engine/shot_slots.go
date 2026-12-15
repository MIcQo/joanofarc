package engine

import (
	"cmp"
	"encoding/binary"
	"math"
	"slices"

	"joanofarc/internal/entities"
	"joanofarc/internal/physics"
	"joanofarc/internal/savecompat"
)

// Shot recnos. Every shot in flight stands for one throw_item_array record
// (0xA48500, 0x6C bytes, created by 0x4EA700 from the SHTOUT arm of 0x7C7AB0
// in the same frame as its launch 0x431480 [C i51, FACTS i48 #6]). The array
// is the engine's dynarray: 0x5857A0 inserts into the most recently freed
// slot (free stack +0x25 > 0) or appends at ++count, 0x5858C0 pushes the freed
// recno [C FACTS i56 D32]. Readers such as 0x467C30 walk the recnos from the
// slot count down to 1, so the slot numbers fix their tie order.

// shotSlotArray is that recno space: count is the number of slots ever
// allocated (0x417AD0), free the LIFO stack of freed recnos.
type shotSlotArray struct {
	count int32
	free  []int32
}

// alloc is 0x5857A0: pop the last freed recno, else append.
func (a *shotSlotArray) alloc() int32 {
	if n := len(a.free); n > 0 {
		r := a.free[n-1]
		a.free = a.free[:n-1]
		return r
	}
	a.count++
	return a.count
}

// release is 0x5858C0: push the recno on the free stack.
func (a *shotSlotArray) release(r int32) {
	if r > 0 {
		a.free = append(a.free, r)
	}
}

// addShot registers a launched shot: it takes a slot (0x4EA700 -> 0x5857A0)
// and joins the flight list.
func (cb *combatSim) addShot(sh *shot) {
	sh.recno = cb.shotSlots.alloc()
	sh.launch = cb.launchStamp()
	sh.hitC, sh.hitR = cb.shotSphere(cb.units[sh.shooter], sh.fam)
	cb.shots = append(cb.shots, sh)
}

// launchStamp is the +0x14 value of a launch: the game clock DAT_00A500BA
// (engine Clock.GameTimeMS, sys+0x32), advanced before the update each frame
// and seeded with timeGetTime [C 0x499960].
func (cb *combatSim) launchStamp() uint32 {
	return uint32(cb.sysClock.GameTimeMS)
}

// dropShots removes every shot for which gone is true and frees the slots.
// Every throw-record delete of the original walks the recnos from the slot
// count down to 1: the per-frame pass 0x4913C0 (all five 0x4EA9C0 ->
// 0x5858C0 calls), the node unload 0x44CDD0 and the clear-all 0x4E9F10. So
// one pass pushes its freed recnos in descending order and the next insert
// pops the lowest of them.
func (cb *combatSim) dropShots(gone func(*shot) bool) {
	keep := cb.shots[:0]
	var freed []int32
	for _, s := range cb.shots {
		if gone(s) {
			freed = append(freed, s.recno)
			continue
		}
		keep = append(keep, s)
	}
	clear(cb.shots[len(keep):])
	cb.shots = keep
	slices.SortFunc(freed, func(a, b int32) int { return cmp.Compare(b, a) })
	for _, r := range freed {
		cb.shotSlots.release(r)
	}
}

// shotByRecno is the live shot in slot r, nil when the slot is free.
func (cb *combatSim) shotByRecno(r int) *shot {
	for _, s := range cb.shots {
		if int(s.recno) == r {
			return s
		}
	}
	return nil
}

// Throw-record fields (section 12, rec[0x6C]) [C i39 1.5, i40 5.1; types
// from the fillers 0x507FC0 / 0x498E90 / 0x5133E0].
const (
	throwOffRecno    = 0x00 // i32 own recno (0x4EA700)
	throwOffItem     = 0x08 // i32 flight item recno
	throwOffFamily   = 0x0C // i32 family 0..5
	throwOffLaunch   = 0x14 // u32 launch clock, 0 = not launched
	throwOffFinished = 0x24 // i16 finished flag (0x4E6FB0)
	throwOffAim      = 0x18 // f32 x3 planar launch vector, z 0
	throwOffAttacker = 0x2A // i32 attacker recno
	throwOffTL       = 0x32 // i32 lifetime ms
	throwOffDL       = 0x36 // i32 distance limit
	throwOffM        = 0x3A // f32 THROWI M
	throwOffMXD      = 0x3E // f32 (float)MXD
	throwOffMND      = 0x42 // f32 (float)MND
	throwOffTR       = 0x46 // f32 (float)TR
	throwOffFC       = 0x4A // f32 FC
	throwOffAV       = 0x4E // f32 AV
	throwOffGL       = 0x52 // f32 GL
)

// exportShotSlots is the section 12 writer 0x482EA0 over the shot records:
// slot count, one record per occupied slot and the free stack. The stale
// pointers +0x04, +0x26, +0x2E, +0x66 are written 0 (the reader 0x482E00
// forces them anyway). The port has no flight item per shot, so +0x08 and
// the sound handle +0x10 are 0; a reader deletes every launched record on
// its first 0x4913C0 sweep whatever +0x08 holds (body +0x04 is zero). A shot
// that hit something and waits for the sweep is written as the original's
// finished record: +0x24 = 1 with +0x08, +0x10, +0x2A, +0x2E zeroed
// (0x4E6FB0 -> 0x4551F0 [C i40 5.1]). A record restored from a save and not
// yet swept is written back as loaded.
func (cb *combatSim) exportShotSlots() *savecompat.ThrowItemArraySnapshot {
	n := int(cb.shotSlots.count)
	out := &savecompat.ThrowItemArraySnapshot{Slots: make([]savecompat.ThrowSlot, n)}
	for _, sh := range cb.shots {
		if sh.recno < 1 || int(sh.recno) > n {
			continue
		}
		var it savecompat.ThrowItem
		if sh.raw != nil {
			it.Raw = *sh.raw
			it.ZeroStale()
			out.Slots[sh.recno-1] = savecompat.ThrowSlot{Live: true, Item: it}
			continue
		}
		b := it.Raw[:]
		le := binary.LittleEndian
		le.PutUint32(b[throwOffRecno:], uint32(sh.recno))
		le.PutUint32(b[throwOffFamily:], uint32(int32(sh.fam)))
		le.PutUint32(b[throwOffLaunch:], sh.launch)
		if sh.dead {
			le.PutUint16(b[throwOffFinished:], 1)
		} else {
			le.PutUint32(b[throwOffAttacker:], uint32(int32(sh.shooter)))
		}
		if pr := sh.pr; pr != nil {
			for k := 0; k < 3; k++ {
				le.PutUint32(b[throwOffAim+4*k:], math.Float32bits(pr.Launch[k]))
			}
			p := pr.Params
			le.PutUint32(b[throwOffTL:], uint32(int32(p.TL)))
			le.PutUint32(b[throwOffDL:], uint32(int32(p.DL)))
			for _, f := range []struct {
				off int
				v   float32
			}{{throwOffM, p.M}, {throwOffMXD, p.MXD}, {throwOffMND, p.MND}, {throwOffTR, p.TR}, {throwOffFC, p.FC}, {throwOffAV, p.AV}, {throwOffGL, p.GL}} {
				le.PutUint32(b[f.off:], math.Float32bits(f.v))
			}
		}
		out.Slots[sh.recno-1] = savecompat.ThrowSlot{Live: true, Item: it}
	}
	free := make([]entities.FreeEntry, len(cb.shotSlots.free))
	for i, r := range cb.shotSlots.free {
		free[i] = entities.FreeEntry{Recno: r, Poison: entities.FreeListPoison}
	}
	out.FreeList = toCompatFreeList(free)
	return out
}

// loadShotSlots rebuilds the shot records from a loaded section 12 (ents
// holds the loaded arrays). The load 0x471010 first clears every record
// (0x4E9F10); the reader 0x482F70 restores the slots in order (live:
// 0x5857A0, empty: 0x584BD0) and then the free stack (0x585BB0); 0x482E00
// zeroes the body pointer +0x04. Each loaded record becomes a body-less shot:
// the unit loop 0x51E280 of the next frame still sees it through 0x467C30
// (when its flight item +0x08 is in the item array, at the item's +0x56),
// then that frame's sweep 0x4913C0 deletes it when launched (0x6AF310(0) ->
// 0x41B3F0(0) = 0 -> 0x4EA9C0), from the top recno down; a record never
// launched keeps its slot.
func (cb *combatSim) loadShotSlots(ents *entities.WorldEntities) {
	cb.shots = nil
	cb.shotSlots = shotSlotArray{}
	if ents == nil || ents.Projectiles == nil {
		return
	}
	slots, free := ents.Projectiles.Snapshot()
	cb.shotSlots.count = int32(len(slots))
	for _, f := range free {
		cb.shotSlots.free = append(cb.shotSlots.free, f.Recno)
	}
	le := binary.LittleEndian
	for i, e := range slots {
		if !e.Live {
			continue
		}
		raw := e.Value.Raw
		sh := &shot{
			recno: int32(i + 1), launch: le.Uint32(raw[throwOffLaunch:]), noBody: true, raw: &raw,
			shooter: int(int32(le.Uint32(raw[throwOffAttacker:]))), fam: int(int32(le.Uint32(raw[throwOffFamily:]))),
			pr: &physics.Projectile{},
		}
		// Invisible to 0x467C30 when finished (+0x24) or its item is gone
		// (0x425D50(+0x08)).
		sh.dead = le.Uint16(raw[throwOffFinished:]) != 0
		var item *entities.Item
		ok := false
		if ents.Items != nil {
			item, ok = ents.Items.Get(int32(le.Uint32(raw[throwOffItem:])))
		}
		if !ok {
			sh.dead = true
		} else {
			p := [3]float32{rdF32(item.Raw[:], itemOffPos), rdF32(item.Raw[:], itemOffPos+4), rdF32(item.Raw[:], itemOffPos+8)}
			if st := cb.ps.mp.stage; st != nil {
				p[0], p[1] = st.ToLocal(p[0], p[1])
			}
			sh.pr.Pos = p
		}
		cb.shots = append(cb.shots, sh)
	}
}
