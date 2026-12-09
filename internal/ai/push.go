package ai

// PickSlot is 0x656DC0: among slots whose kind bit matches kindMask and that
// are neither occupied nor reserved, the one with the smallest squared XZ
// distance to (ux,uz). Returns -1 when none.
func PickSlot(slots []Slot, kindMask uint8, ux, uz float32) int {
	best, bd := -1, float32(0)
	for i, s := range slots {
		if s.Kind&kindMask == 0 || s.Occupant >= 1 || s.Reservation >= 1 {
			continue
		}
		dx, dz := s.X-ux, s.Z-uz
		d := dx*dx + dz*dz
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

// largeWeaponPush is task 15 (0x535020), type 1 only.
func largeWeaponPush(w World, u int) int {
	eng := w.TaskPara(u, 1)
	if w.EngineOf(u) < 1 && w.EngineValid(eng) {
		pref, other := slotKindM, slotKindF
		if w.TaskPara(u, 2) != 0 {
			pref, other = slotKindF, slotKindM
		}
		ux, _, uz := w.Pos(u)
		slots := w.EngineSlots(eng)
		slot := w.CachedSlot(u)
		if slot == -1 {
			slot = PickSlot(slots, pref, ux, uz)
			if slot < 0 {
				// TODO(ghidra h3 2.9): the +0x15E/+0x160 flag writes on the fallback are not decoded.
				slot = PickSlot(slots, other, ux, uz)
			}
			if slot >= 0 {
				w.Reserve(eng, slot, u)
				w.SetCachedSlot(u, slot)
			}
		}
		if slot < 0 {
			return 1
		}
		s := slots[slot]
		order(w, u, OrderMoveToTarget, 10, int(s.X), int(s.Y), int(s.Z), 0, 10000)
		dx, dz := s.X-ux, s.Z-uz
		r := w.PushReach()
		if dx*dx+dz*dz <= r*r {
			w.Occupy(u, eng, slot)
		}
		return 1
	}
	if w.Dist(u, eng) <= w.PushReach() {
		if w.EngineGone(eng) {
			w.ReleaseSlot(u)
		} else {
			w.UpdateEngineFromCrew(u, eng)
		}
		w.Queue(u).Clear()
	}
	return 1
}
