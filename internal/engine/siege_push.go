package engine

import (
	"encoding/binary"
	"math"
	"strings"

	"joanofarc/internal/ai"
	"joanofarc/internal/entities"
	"joanofarc/internal/gameplay/script"
	"joanofarc/internal/resources"
)

// LARGE_WEAPON_PUSH crew slots [C i23 section 6]. The slot table of an engine
// comes from its unit.res attach points (offset X, Y, Z, facing, role M / F /
// B); the occupant and reservation arrays live in the script side state under
// the engine's recno (the original keeps them at +0x378 / +0x37C). A slot's
// world position is the engine pose applied to the offset and truncated to
// integers (ftol); a free slot is one whose occupant and reservation are < 1.

// Crew-unit fields of the attach state (+0x380 cached slot, +0x384 engine,
// +0x388 slot index).
const (
	unitOffAttCache  = 0x380
	unitOffAttEngine = 0x384
	unitOffAttIndex  = 0x388
)

// slotKind maps the attach Usage letter to the role mask: M pusher 1, F
// operator 2, B either 3.
func slotKind(usage string) uint8 {
	switch strings.ToUpper(strings.TrimSpace(usage)) {
	case "M":
		return 1
	case "F":
		return 2
	case "B":
		return 3
	}
	return 0
}

// engineDef is the unit.res definition of an engine's type.
func (rt *aiRuntime) engineDef(w int) (resources.UnitDef, bool) {
	sc := rt.ps.mp.script
	r := rt.rec(w)
	if sc == nil || r == nil {
		return resources.UnitDef{}, false
	}
	t, ok := sc.utypes.ByID(int(int16(binary.LittleEndian.Uint16(r.Raw[entities.UnitOffType:]))))
	if !ok {
		return resources.UnitDef{}, false
	}
	return t.Def, true
}

// attachArrays is the occupant / reservation state of an engine.
func (rt *aiRuntime) attachArrays(w, n int) *script.AttachSlots {
	s := rt.ps.mp.script.Side()
	if s.Attach == nil {
		s.Attach = map[int]*script.AttachSlots{}
	}
	a := s.Attach[w]
	if a == nil {
		a = &script.AttachSlots{}
		s.Attach[w] = a
	}
	for len(a.Occ) < n {
		a.Occ, a.Res = append(a.Occ, 0), append(a.Res, 0)
	}
	return a
}

// slotWorld is the engine pose applied to slot i's offset, truncated to
// integers: RotZ(heading) then translate [C 0x657110/0x657240/0x657370].
func (rt *aiRuntime) slotWorld(w int, ap resources.UnitAttachPoint) (x, y, z float32) {
	en := rt.get(w)
	p := rt.stagePos(en)
	var o [2]float32
	if rt.ps.mp.stage != nil {
		o = rt.ps.mp.stage.Origin
	}
	th := float64(0)
	if en.act != nil {
		th = float64(en.act.heading) * math.Pi / 180
	}
	sn, cs := math.Sincos(th)
	px, py := float64(ap.X), float64(ap.Y)
	x = float32(int(float32(px*cs-py*sn) + o[0] + p[0]))
	y = float32(int(float32(px*sn+py*cs) + o[1] + p[1]))
	z = float32(int(ap.Z + p[2]))
	return
}

// EngineValid is 0x656B50: a live record of a type with crew slots.
func (rt *aiRuntime) EngineValid(w int) bool {
	d, ok := rt.engineDef(w)
	return ok && len(d.AttachPoints) > 0 && !rt.EngineGone(w)
}

// EngineOf is 0x656AF0: the engine a unit crews (0 none).
func (rt *aiRuntime) EngineOf(u int) int {
	if r := rt.rec(u); r != nil {
		return rdI32(r.Raw[:], unitOffAttEngine)
	}
	return 0
}

// EngineGone: no record, or a dead one.
func (rt *aiRuntime) EngineGone(w int) bool {
	r := rt.rec(w)
	return r == nil || r.HP < 1
}

// unitOffAttCan is the engine's +0x38C crew-slot-present flag (i16).
const unitOffAttCan = 0x38C

// HasSlot is 0x656BB0 (is_all_attached) [C i8 4.1]: -1 when the engine
// record is gone (existence only, 0x428B70); 0 when +0x38C is 0, the type has
// no slots, or a slot of the kind (mask M 1 / F 2 against the slot's usage)
// is empty; an occupant whose record is gone or that crews another engine
// (+0x384) is cleared from the slot and the reservation, giving 0; 1 when
// every slot of the kind is crewed. A kind that is neither M nor F matches no
// slot and gives 1. Slots are visited from the last one down.
func (rt *aiRuntime) HasSlot(u int, kind string) int {
	r := rt.rec(u)
	if r == nil {
		return -1
	}
	mask := uint8(0)
	if kind != "" {
		switch kind[0] {
		case 'M':
			mask = 1
		case 'F':
			mask = 2
		}
	}
	d, ok := rt.engineDef(u)
	if rdI16(r.Raw[:], unitOffAttCan) == 0 || !ok || len(d.AttachPoints) < 1 {
		return 0
	}
	arr := rt.attachArrays(u, len(d.AttachPoints))
	for i := len(d.AttachPoints) - 1; i >= 0; i-- {
		if slotKind(d.AttachPoints[i].Usage)&mask == 0 {
			continue
		}
		o := arr.Occ[i]
		if o < 1 {
			return 0
		}
		if or := rt.rec(o); or == nil || rdI32(or.Raw[:], unitOffAttEngine) != u {
			arr.Occ[i], arr.Res[i] = 0, 0
			return 0
		}
	}
	return 1
}

// EngineSlots lists the engine's slots with world positions and the
// occupant / reservation state.
func (rt *aiRuntime) EngineSlots(w int) []ai.Slot {
	d, ok := rt.engineDef(w)
	if !ok || len(d.AttachPoints) == 0 || rt.ps.mp.script == nil {
		return nil
	}
	arr := rt.attachArrays(w, len(d.AttachPoints))
	out := make([]ai.Slot, len(d.AttachPoints))
	for i, ap := range d.AttachPoints {
		x, y, z := rt.slotWorld(w, ap)
		out[i] = ai.Slot{Kind: slotKind(ap.Usage), Occupant: arr.Occ[i], Reservation: arr.Res[i], X: x, Y: y, Z: z, Dir: ap.Dir}
	}
	return out
}

// CachedSlot is the unit's +0x380 (-1 none).
func (rt *aiRuntime) CachedSlot(u int) int {
	if r := rt.rec(u); r != nil {
		return rdI32(r.Raw[:], unitOffAttCache)
	}
	return -1
}

func (rt *aiRuntime) SetCachedSlot(u, i int) {
	if r := rt.rec(u); r != nil {
		wrI32(r.Raw[:], unitOffAttCache, i)
	}
}

// Reserve is 0x656DC0's tail: the slot is reserved for u and the previous
// candidate's reservation is freed.
func (rt *aiRuntime) Reserve(w, slot, u int) {
	d, ok := rt.engineDef(w)
	if !ok || slot < 0 || slot >= len(d.AttachPoints) {
		return
	}
	arr := rt.attachArrays(w, len(d.AttachPoints))
	for i := range arr.Res {
		if arr.Res[i] == u {
			arr.Res[i] = 0
		}
	}
	arr.Res[slot] = u
}

// Occupy is the arrival of 0x657670: the unit takes the slot, faces the
// engine heading plus the slot facing, and its hand slot A takes a new item
// of the slot's weapon type (type +0x1BD[slot]) or nothing (dis 0x6579F6:
// 0x50A480(item or 0, 2, 0, 0)).
func (rt *aiRuntime) Occupy(u, w, slot int) {
	d, ok := rt.engineDef(w)
	r := rt.rec(u)
	if !ok || r == nil || slot < 0 || slot >= len(d.AttachPoints) {
		return
	}
	arr := rt.attachArrays(w, len(d.AttachPoints))
	arr.Occ[slot], arr.Res[slot] = u, 0
	wrI32(r.Raw[:], unitOffAttEngine, w)
	wrI32(r.Raw[:], unitOffAttIndex, slot)
	item := 0
	if h := rt.ps.mp.script.unitsHost; h != nil && h.items != nil {
		if id := h.items.IDByCode(strings.TrimSpace(d.AttachPoints[slot].Weapon)); id != 0 {
			item = h.NewItem(id)
		}
	}
	rt.cb.setHand(u, 0, item)
	if en, e := rt.get(u), rt.get(w); en.act != nil && e.act != nil {
		en.act.heading = e.act.heading + d.AttachPoints[slot].Dir
		en.act.place()
	}
}

// ReleaseSlot is the crew release of 0x535020 for a unit seated at a dead or
// missing engine (dq 0x535020 l.119-145, dis 0x53546B / 0x5354DB): only the
// unit's own link goes (+0x388 = +0x384 = 0, +0x380 = -1; the engine's slot
// arrays are not written), then the hand slot A is emptied (rearm).
func (rt *aiRuntime) ReleaseSlot(u int) {
	r := rt.rec(u)
	if r == nil {
		return
	}
	wrI32(r.Raw[:], unitOffAttCache, -1)
	wrI32(r.Raw[:], unitOffAttEngine, 0)
	wrI32(r.Raw[:], unitOffAttIndex, 0)
	rt.rearm(u)
}

// rearm is the pair 0x50A480(0, 0, 0, 0) + 0x65B9B0 of 0x535020 and of the
// bribe 0x4E8500 (dis 0x4E87A0): hand slot A is emptied, then the unit's own
// weapons are re-equipped.
func (rt *aiRuntime) rearm(u int) {
	rt.cb.dropHandA(u)
	rt.cb.redrawWeapons(u, false)
}

// releaseSlotLink clears the unit's crew link (+0x380/+0x384/+0x388) and
// its slot in both arrays of the engine, as the bribe 0x4E8500 (dq l.68-76)
// and the RTS crew order 0x44F750 (dq l.502-521) do for a valid engine.
func (rt *aiRuntime) releaseSlotLink(u int) {
	r := rt.rec(u)
	if r == nil {
		return
	}
	if w, i := rdI32(r.Raw[:], unitOffAttEngine), rdI32(r.Raw[:], unitOffAttIndex); w != 0 {
		if arr := rt.ps.mp.script.Side().Attach[w]; arr != nil && i >= 0 && i < len(arr.Occ) && arr.Occ[i] == u {
			arr.Occ[i], arr.Res[i] = 0, 0
		}
	}
	wrI32(r.Raw[:], unitOffAttCache, -1)
	wrI32(r.Raw[:], unitOffAttEngine, 0)
	wrI32(r.Raw[:], unitOffAttIndex, 0)
}

// SeatIndex is the crew unit's +0x388.
func (rt *aiRuntime) SeatIndex(u int) int {
	if r := rt.rec(u); r != nil {
		return rdI32(r.Raw[:], unitOffAttIndex)
	}
	return 0
}

// SlotDist is 0x65DDB0: the planar distance from u to the world position of
// the slot it occupies, -1 when the engine is gone or the index is out of
// range [C i34 1.4].
func (rt *aiRuntime) SlotDist(u int) float32 {
	w, i := rt.EngineOf(u), rt.SeatIndex(u)
	d, ok := rt.engineDef(w)
	if !ok || rt.EngineGone(w) || i < 0 || i >= len(d.AttachPoints) {
		return -1
	}
	sx, sy, _ := rt.slotWorld(w, d.AttachPoints[i])
	ux, uy, _ := rt.Pos(u)
	return float32(math.Hypot(float64(ux-sx), float64(uy-sy)))
}

// DismissCrew is 0x657CC0(engine, slot) with slot >= 0 [C i34 1.4, dq
// 0x657CC0]: the slot's occupant keeps its heading, loses its crew link
// (+0x384 = 0, +0x388 = 0, +0x380 = -1) and stops (0x508B90(0, 1)); the
// engine's occupant and reservation are cleared, the unit state +0x21D (the
// crew pose word) is zeroed and 0x65B9B0 re-equips the unit's weapons. This
// form has no 0x50A480(0, 0, 0, 0): a slot weapon still in hand slot A
// stays there (only the all-slots form, slot < 0, empties the hand first).
func (rt *aiRuntime) DismissCrew(w, slot int) {
	d, ok := rt.engineDef(w)
	if !ok || slot < 0 || slot >= len(d.AttachPoints) || rt.ps.mp.script == nil {
		return
	}
	arr := rt.attachArrays(w, len(d.AttachPoints))
	if o := arr.Occ[slot]; o > 0 {
		if r := rt.rec(o); r != nil {
			wrI32(r.Raw[:], unitOffAttCache, -1)
			wrI32(r.Raw[:], unitOffAttEngine, 0)
			wrI32(r.Raw[:], unitOffAttIndex, 0)
			putU16(r.Raw[:], unitOffAnimSpec, 0)
		}
		rt.StopUnit(o)
		rt.cb.redrawWeapons(o, false)
	}
	arr.Occ[slot], arr.Res[slot] = 0, 0
}

// Heading is the unit heading in degrees.
func (rt *aiRuntime) Heading(u int) float32 { return rt.heading(rt.get(u)) }

// SetHeading turns an actor at once (the attach heading snap, 0x50ABD0).
func (rt *aiRuntime) SetHeading(u int, deg float32) {
	if en := rt.get(u); en.act != nil {
		a := en.act
		set := func(d float32) { a.heading = d; a.place() }
		d := float32(math.Mod(float64(deg)+720, 360))
		if rt.ps != nil {
			rt.ps.setBodyHeading(u, d, set) // 0x4FF870: a mount turns first [S i65 7]
		} else {
			set(d)
		}
	}
}

// PushReach is REACH_DT (DAT_A3CC28 = 15).
func (rt *aiRuntime) PushReach() float32 { return reachDT }
