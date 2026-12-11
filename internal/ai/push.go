package ai

import "math"

// PickSlot is 0x656DC0: among slots whose kind bit matches kindMask and that
// are neither occupied nor reserved, the one with the smallest squared integer
// xy distance to (ux,uy): the slot and unit positions are ftol-truncated first
// [C i23 section 6]. Returns -1 when none.
func PickSlot(slots []Slot, kindMask uint8, ux, uy float32) int {
	best, bd := -1, int64(0)
	for i, s := range slots {
		if s.Kind&kindMask == 0 || s.Occupant >= 1 || s.Reservation >= 1 {
			continue
		}
		dx, dy := int64(s.X)-int64(ux), int64(s.Y)-int64(uy)
		d := dx*dx + dy*dy
		if best < 0 || d < bd {
			best, bd = i, d
		}
	}
	return best
}

const (
	slotKindM uint8 = 1
	slotKindF uint8 = 2
)

// idleAction is 0x508AB0: the actions in which a crew member may attach.
func idleAction(a int) bool {
	return (a >= 1 && a <= 6) || a == 8 || a == 0x43 || a == 0x59 || a == 0x5A
}

// attachFacingDeg is the largest heading error at which 0x657670 seats the
// unit; above it the unit's heading is snapped and the seat waits a think.
const attachFacingDeg = 2.0

// attachCrew is 0x657670(u, engine, kind, reach) [C i34 1.4]: only in an idle
// action; every slot of the kind without an occupant (reservations are not
// tested) inside reach (planar) is tried in order: a unit facing more than 2
// degrees off engineHeading + slotDir has its heading snapped and the loop
// goes on; a facing unit takes the slot. Returns whether it was seated.
func attachCrew(w World, u, eng int, kind uint8, reach float32) bool {
	if !idleAction(w.Action(u)) {
		return false
	}
	ux, uy, _ := w.Pos(u)
	eh := w.Heading(eng)
	for i, s := range w.EngineSlots(eng) {
		if s.Kind&kind == 0 || s.Occupant >= 1 {
			continue
		}
		dx, dy := uy-s.Y, ux-s.X
		if dx*dx+dy*dy > reach*reach {
			continue
		}
		want := eh + s.Dir
		if math.Abs(float64(wrapDeg(w.Heading(u)-want))) > attachFacingDeg {
			w.SetHeading(u, want)
			continue
		}
		w.Occupy(u, eng, i)
		return true
	}
	return false
}

// wrapDeg maps an angle in degrees to (-180, 180].
func wrapDeg(d float32) float32 {
	r := float32(math.Mod(float64(d), 360))
	if r > 180 {
		r -= 360
	} else if r <= -180 {
		r += 360
	}
	return r
}

// largeWeaponPush is task 15 (0x535020), type 1 only [C i34 1.4].
func largeWeaponPush(w World, u int) int {
	eng := w.TaskPara(u, 1)
	r := w.PushReach()
	if w.EngineOf(u) < 1 {
		if !w.EngineValid(eng) {
			return 1
		}
		pref, other := slotKindM, slotKindF
		if w.TaskPara(u, 2) != 0 {
			pref, other = slotKindF, slotKindM
		}
		ux, uy, _ := w.Pos(u)
		kind := pref
		slot := w.CachedSlot(u)
		if slot == -1 {
			slot = PickSlot(w.EngineSlots(eng), pref, ux, uy)
			w.SetCachedSlot(u, slot) // cached also when negative
			if slot >= 0 {
				w.Reserve(eng, slot, u)
			}
		}
		if slot < 0 && w.CachedSlot(u) == -1 {
			// Fallback to the other kind; task_para(2) (+0x2AE) is rewritten
			// so the next think prefers it.
			kind = other
			slot = PickSlot(w.EngineSlots(eng), other, ux, uy)
			w.SetCachedSlot(u, slot)
			if other == slotKindF {
				w.SetTaskPara(u, 2, 1)
			} else {
				w.SetTaskPara(u, 2, 0)
			}
			if slot >= 0 {
				w.Reserve(eng, slot, u)
			}
		}
		if slot < 0 {
			return 1
		}
		slots := w.EngineSlots(eng)
		if slot >= len(slots) {
			return 1
		}
		s := slots[slot]
		order(w, u, OrderMoveToTarget, 10, int(s.X), int(s.Y), int(s.Z), 0, 10000)
		attachCrew(w, u, eng, kind, r)
		return 1
	}
	// Seated: d is the planar distance to the own slot (-1 engine gone).
	if d := w.SlotDist(u); d <= r {
		if e := w.EngineOf(u); w.EngineGone(e) {
			w.ReleaseSlot(u)
		}
	} else {
		w.DismissCrew(eng, w.SeatIndex(u))
	}
	w.Queue(u).Clear()
	return 1
}
