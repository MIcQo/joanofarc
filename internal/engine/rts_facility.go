package engine

import (
	"math"

	"joanofarc/internal/entities"
	"joanofarc/internal/input"
	"joanofarc/internal/ui"
)

// RTS right-click kind 10: a barrack or workshop under the cursor (the
// classifier 0x44AC60 l.566-690 and the click 0x440B30 case 10 l.622-720)
// [C]. The order gives no task and no walk; the click opens the barrack
// screen 0x6C0310(1) or the workshop screen 0x6ED3E0(1).
//
// Facility pick 0x452610(point): facilities (array 0xA5D100) from the highest
// recno; a RECRUIT (class 3, vtable +0x24) or WORKSHOP (class 0x10, vtable
// +0x1C) whose owner place (+0x6D) box +0x3A holds the point (0x60D5F0,
// inclusive) wins (dis 0x452677-0x45268A). The point is the cursor ray hit
// of 0x452830; the port has the ground point only (input.Pick.Ground).
//
// The deciding unit is the first selected unit leading a squad (0x452570:
// +0x33 != 0); the classifier also needs at most one such unit selected
// (0x4524C0 < 2).
// RECRUIT needs the link +0x91 to be a facility and the list +0x79 set (both
// written only by barrack_set_recruit_list 0x654F10), the unit's nation
// equal to the place's (+0x26), can-recruit +0x97 == 1 (0x468410 default,
// set_can_recruit_flag 0x654BC0) and the unit within 512 of the place point
// +0x2A; without such a unit the controlled hero is tested on nation and
// +0x97 only, and the screen gets no leader (A48959 = 0). WORKSHOP needs the
// unit (none: no order at all), the nation and 512; fund mode +0x79 == 0
// opens it (WEAPON00), else the unit must be the highest-recno ALENCON
// (0x5270B0 -> 0x51FD50) within 1024 of the place point (IRON01 / WOOD01).
// The click repeats the tests and also needs the unit's level +0x104 > 3.

// rtsFacilityReach is _DAT_009CFCC8 = 512.0.
const rtsFacilityReach = 512

// rtsFacilityHit is one kind-10 verdict.
type rtsFacilityHit struct {
	fac    *liveFacility
	leader int32 // A48959 (barrack) / A4856D (workshop); 0 = none
	cursor rtsFacilityCursor
}

// rtsFacilityCursor is the RTSICON cursor the classifier sets (+0x495).
type rtsFacilityCursor int

const (
	facCursorBarracks rtsFacilityCursor = 0xF  // BARR01
	facCursorWeapon   rtsFacilityCursor = 0x10 // WEAPON00
	facCursorIron     rtsFacilityCursor = 0x11 // IRON01
	facCursorWood     rtsFacilityCursor = 0x12 // WOOD01
)

// rtsFacilityAt is 0x452610 over the live facilities: pt is stage-local.
func (ps *playSession) rtsFacilityAt(pt [3]float32) *liveFacility {
	sc := ps.mp.script
	if sc == nil || sc.fac == nil {
		return nil
	}
	w := ps.rtsWorldPoint(pt)
	for i := len(sc.fac.list) - 1; i >= 0; i-- {
		f := sc.fac.list[i]
		if f.Class != facClassRecruit && f.Class != facClassWorkshop {
			continue
		}
		p, ok := sc.ents.Places.Get(int32(f.Place))
		if !ok || f.Place == 0 {
			continue
		}
		in := true
		for k := 0; k < 3; k++ {
			if w[k] < rdF32(p.Raw[:], placeOffBox+4*k) || w[k] > rdF32(p.Raw[:], placeOffBox+12+4*k) {
				in = false
			}
		}
		if in {
			return f
		}
	}
	return nil
}

// rtsWorldPoint adds the stage origin to a stage-local point.
func (ps *playSession) rtsWorldPoint(p [3]float32) [3]float32 {
	if st := ps.mp.stage; st != nil {
		return [3]float32{p[0] + st.Origin[0], p[1] + st.Origin[1], p[2]}
	}
	return p
}

// rtsSquadUnit is 0x4524C0 / 0x452570 over the selection: the count of
// valid squad leaders and the first one (0 = none).
func (ps *playSession) rtsSquadUnit(sel []int32) (n int, first int32) {
	for _, rec := range sel {
		info, ok := ps.RTSUnit(rec)
		if !ok || !info.Leader {
			continue
		}
		if n == 0 {
			first = rec
		}
		n++
	}
	return n, first
}

// rtsFacilityCheck runs the kind-10 tests on facility f; click adds the
// level > 3 test of 0x440B30. ok false: no kind 10; stop true: no order at
// all (the workshop branch without a squad unit returns 0 from 0x44AC60).
func (ps *playSession) rtsFacilityCheck(f *liveFacility, sel []int32, click bool) (hit rtsFacilityHit, ok, stop bool) {
	sc := ps.mp.script
	if f == nil || sc == nil {
		return hit, false, false
	}
	p, okp := sc.ents.Places.Get(int32(f.Place))
	if !okp || f.Place == 0 {
		return hit, false, false
	}
	nation := rdI32(p.Raw[:], 0x26)
	ppos := [3]float32{rdF32(p.Raw[:], placeOffPos), rdF32(p.Raw[:], placeOffPos+4), rdF32(p.Raw[:], placeOffPos+8)}
	dist := func(rec int32) (float64, bool) {
		info, ok := ps.RTSUnit(rec)
		if !ok {
			return 0, false
		}
		w := ps.rtsWorldPoint(info.Pos)
		dx, dy, dz := float64(w[0]-ppos[0]), float64(w[1]-ppos[1]), float64(w[2]-ppos[2])
		return math.Sqrt(dx*dx + dy*dy + dz*dz), true
	}
	nationOf := func(rec int32) (int, bool) {
		u, ok := sc.ents.Units.Get(rec)
		if !ok {
			return 0, false
		}
		return int(u.NationID), true
	}
	levelOK := func(rec int32) bool {
		if !click {
			return true
		}
		info, ok := ps.RTSUnit(rec)
		return ok && info.Level > 3
	}
	n, unit := ps.rtsSquadUnit(sel)
	if n >= 2 && !click { // 0x4524C0 < 2 is a classifier test only
		return hit, false, false
	}
	hit.fac = f
	switch f.Class {
	case facClassRecruit:
		// 0x440B30 case 10: 0x44CF80(+0x91) == 0 and +0x79 != 0 (the list
		// object barrack_set_recruit_list allocates through 0x468790).
		if f.link == 0 || sc.fac.get(f.link) == nil || !sc.State().Facilities[f.Recno].RecruitList {
			return hit, false, false
		}
		canRecruit := 1
		if v, set := sc.State().Misc.CanRecruit[int(int16(f.Recno))]; set {
			canRecruit = v
		}
		hit.cursor = facCursorBarracks
		if unit == 0 {
			hero := ps.recno
			if nat, ok := nationOf(hero); ok && nat == nation && canRecruit == 1 {
				return hit, true, false
			}
			return hit, false, false
		}
		nat, ok := nationOf(unit)
		if !ok || nat != nation || canRecruit != 1 {
			return hit, false, false
		}
		if d, ok := dist(unit); ok && d <= rtsFacilityReach && levelOK(unit) {
			hit.leader = unit
			return hit, true, false
		}
	case facClassWorkshop:
		if unit == 0 {
			return hit, false, true
		}
		nat, ok := nationOf(unit)
		if !ok || nat != nation {
			return hit, false, false
		}
		d, ok := dist(unit)
		if !ok || d > rtsFacilityReach || !levelOK(unit) || f.ws == nil {
			return hit, false, false
		}
		hit.leader = unit
		if f.ws.FundMode == PayNormal {
			hit.cursor = facCursorWeapon
			return hit, true, false
		}
		if al := sc.highestUnitOfType("ALENCON"); al == 0 || al != unit {
			return hit, false, false
		}
		if d, ok := dist(unit); !ok || d >= workshopAlencon {
			return hit, false, false
		}
		hit.cursor = facCursorWood
		if f.ws.FundMode == PayIron {
			hit.cursor = facCursorIron
		}
		return hit, true, false
	}
	return hit, false, false
}

// RTSFacility is input.RTSFacilityWorld: the kind-10 classification of the
// ground point under the cursor.
func (ps *playSession) RTSFacility(pt [3]float32, sel []int32) (int32, input.FacilityVerdict) {
	f := ps.rtsFacilityAt(pt)
	if f == nil {
		return 0, input.FacilityNone
	}
	_, ok, stop := ps.rtsFacilityCheck(f, sel, false)
	switch {
	case stop:
		return 0, input.FacilityStop
	case ok:
		return int32(f.Recno), input.FacilityOpen
	}
	return 0, input.FacilityNone
}

// rtsFacilityOpen is the click 0x440B30 case 10: the tests again (with the
// level) on the facility the classifier stored, then the screen opens.
func (ps *playSession) rtsFacilityOpen(o input.OrderRequest) bool {
	sc := ps.mp.script
	if sc == nil || sc.fac == nil {
		return false
	}
	f := sc.fac.get(int(o.Target))
	hit, ok, _ := ps.rtsFacilityCheck(f, o.Units, true)
	if !ok {
		return false
	}
	req := facilityOpen{}
	if sc.fac.open != nil {
		req = *sc.fac.open
	}
	if f.Class == facClassRecruit {
		req.Barrack, req.Leader = f.Recno, hit.leader
	} else {
		req.Workshop = f.Recno
	}
	sc.fac.open = &req
	return true
}

// highestUnitOfType is 0x5270B0(code) -> 0x51FD50: the highest live recno of
// the unit type (0 = none).
func (m *missionScript) highestUnitOfType(code string) int32 {
	if m.utypes == nil || m.ents == nil {
		return 0
	}
	t, ok := m.utypes.ByCode(code)
	if !ok {
		return 0
	}
	var rec int32
	m.ents.Units.ForEachLive(func(r int32, u *entities.Unit) {
		if unitTypeID(u) == t.ID {
			rec = r
		}
	})
	return rec
}

// rtsGroundCursor is the cursor of 0x44AC60 over the ground: the facility
// cursor (+0x495 = 0xF..0x12) when kind 10 applies, none when the workshop
// branch stops the order, else the move cursor.
func (ps *playSession) rtsGroundCursor(pt [3]float32) ui.RTSOrder {
	f := ps.rtsFacilityAt(pt)
	if f == nil {
		return ui.OrderMove
	}
	hit, ok, stop := ps.rtsFacilityCheck(f, ps.rts.Selection(), false)
	switch {
	case stop:
		return ui.OrderNone
	case !ok:
		return ui.OrderMove
	}
	switch hit.cursor {
	case facCursorWeapon:
		return ui.OrderWeapon
	case facCursorIron:
		return ui.OrderIron
	case facCursorWood:
		return ui.OrderWood
	}
	return ui.OrderBarracks
}
