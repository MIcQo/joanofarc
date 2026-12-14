package engine

import (
	"encoding/binary"
	"fmt"

	"joanofarc/internal/entities"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/ui"
)

// HUD target panel state (top-left enemy HP, icon and name). The setter is
// 0x6FE280(recno) (stores the target, the unit flag +0x37, the HP snapshot
// +0x2C and the stamp +0x38), called from the melee hit 0x5048B0 and the shot
// hit 0x5051E0 when the attacker is the controlled hero, and from the RTS
// attack-cursor hover 0x4450F0. The tick 0x6FD8B0 clears it 3000 ms after the
// last set and eases the shown HP toward the real HP by at most 40 per tick.
// Docs: i41 G3 step 2, i42 0x6FE280 row, h5-ui 0x6F9B60. The building
// variant 0x6FE340 is setItem (i62 Q2): hooked from the structure hit sites
// (Result.HUDTarget, the three handlers 0x48CAF0 / 0x493680 / 0x54FFD0 are in
// internal/gameplay/structure) and the RTS attack cursor (rts_cursor.go).
const (
	targetHoldMs = 3000
	targetEaseHP = 40
	targetTickMs = 33 // [H] the world tick of the port: one ease step per 33 ms
)

// hudTarget lives on the play session (the combat hooks reach it through ps).
type hudTarget struct {
	rec     int32 // +0x33, 0 = none (a unit recno, or an item recno when item)
	item    bool  // +0x37 == 0: the target is a structure item (setItem)
	shownHP int   // +0x2C
	stamp   int64 // +0x38, game clock of the last set
	acc     int   // sub-tick time
}

// set is 0x6FE280.
func (t *hudTarget) set(ps *playSession, rec int32) {
	t.stamp = ps.mm.clock
	if rec == 0 {
		t.rec, t.shownHP = 0, 0
		return
	}
	if t.rec == rec && !t.item { // the unit setter re-fires only from item mode
		return
	}
	if u, ok := ps.mp.ents.Units.Get(rec); ok {
		t.rec, t.shownHP, t.item = rec, int(u.HP), false
	}
}

// structOf is the valid structure of an item target (0x425D50 / 0x4853E0).
func (ps *playSession) structOf(rec int32) *structure.Structure {
	if ps == nil || ps.cb == nil {
		return nil
	}
	if s := ps.cb.structs.Get(int(rec)); s != nil && !s.Removed {
		return s
	}
	return nil
}

// hasSnapshot is the class test of 0x6FE340 / 0x6FD8B0: only a GATE (+0xC2)
// and a WALL (+0xC6) keep an HP snapshot and ease it [C i62 Q2.1].
func hasSnapshot(s *structure.Structure) bool {
	return s.Proto.Class == structure.ClassGate || s.Proto.Class == structure.ClassWall
}

// setItem is 0x6FE340(itemRecno): stamp on every call; 0 clears the record
// and the snapshot (item mode untouched); a new item (or a switch from unit
// mode) stores the recno, the HP of a GATE / WALL and enters item mode. Any
// other class (the TRUNK obstacle) keeps the previous +0x2C, a stale value
// that is reproduced on purpose [C i62 Q2.1].
func (t *hudTarget) setItem(ps *playSession, rec int32) {
	t.stamp = ps.mm.clock
	if rec == 0 {
		t.rec, t.shownHP = 0, 0
		return
	}
	if t.rec != rec || !t.item {
		s := ps.structOf(rec)
		if s == nil {
			return
		}
		t.rec, t.item = rec, true
		if hasSnapshot(s) {
			t.shownHP = int(s.HP)
		}
	}
}

// step is the target part of 0x6FD8B0.
func (t *hudTarget) step(ps *playSession, dtMs int) {
	if t.rec == 0 {
		t.acc = 0
		return
	}
	if ps.mm.clock-t.stamp > targetHoldMs {
		t.set(ps, 0)
		return
	}
	var real func() int
	if t.item {
		s := ps.structOf(t.rec)
		if s == nil || !hasSnapshot(s) {
			return // other classes are not eased
		}
		real = func() int { return int(s.HP) }
	} else {
		u, ok := ps.mp.ents.Units.Get(t.rec)
		if !ok {
			return
		}
		real = func() int { return int(u.HP) }
	}
	t.acc += dtMs
	for ; t.acc >= targetTickMs; t.acc -= targetTickMs {
		hp := real()
		switch {
		case t.shownHP == hp:
		case t.shownHP < hp:
			t.shownHP += min(hp-t.shownHP, targetEaseHP)
		case hp == 0:
			t.shownHP = 0
		default:
			t.shownHP -= min(t.shownHP-hp, targetEaseHP)
		}
	}
}

// targetHit is the hook of the melee / shot hit paths: the attacker is the
// controlled hero -> the victim becomes the HUD target (before the damage
// lands, so the bar snapshot is the pre-hit HP).
func (cb *combatSim) targetHit(a, v *cunit) {
	// A melee hit of the controlled hero (noteHeroHit) reaches here right
	// after its HP write: the counter tail of 0x509950 runs first.
	if cb.ps != nil && cb.ps.crit != nil && cb.ps.crit.meleeHit {
		cb.ps.crit.meleeHit = false
		cb.critTally(a, v)
	}
	if a != nil && v != nil && a.hero {
		cb.ps.target.set(cb.ps, int32(v.rec))
	}
}

// targetInfo is the panel model of 0x6F9B60, nil when there is no target.
func (ps *playSession) targetInfo() *ui.TargetInfo {
	t := &ps.target
	if t.rec == 0 {
		return nil
	}
	if t.item {
		return ps.itemTargetInfo()
	}
	if ps.mp == nil || ps.mp.ents == nil {
		return nil
	}
	u, ok := ps.mp.ents.Units.Get(t.rec)
	if !ok {
		return nil
	}
	info := &ui.TargetInfo{HP: t.shownHP, MaxHP: int(int32(binary.LittleEndian.Uint32(u.Raw[entities.UnitOffBaseMaxHP:])))}
	if sc := ps.scriptHost(); sc != nil {
		k := sc.UnitTypeInfo(unitTypeID(u)).Kind
		info.Building = k != 0 && k != 1 // 0x6F9B60: type +0x118 not in {0, 1} -> SBASE layout
		if sc.unitsHost != nil && sc.unitsHost.utypes != nil {
			if ut, ok := sc.unitsHost.utypes.ByID(unitTypeID(u)); ok {
				info.Icon = ui.TargetIcon(ut.Code)
				// [H] +0xB4 is the type's display name (the "name" column).
				info.Name = ut.Def.Raw["name"]
				if info.Name == "" {
					info.Name = ut.Code
				}
			}
		}
	}
	if lvl := entities.UnitLevel(u); lvl > 0 {
		info.Name += fmt.Sprintf(" (%d)", lvl) // " (" + 0x4E1360(level) + ")" [H: level digits]
	}
	return info
}

// itemTargetInfo is the item branch of 0x6F9B60 (i62 Q2.3): nil when the item
// is gone or its StructionType is 0 (the panel is skipped).
func (ps *playSession) itemTargetInfo() *ui.TargetInfo {
	s := ps.structOf(ps.target.rec)
	if s == nil || s.Proto.Struction <= 0 {
		return nil
	}
	// The divisor is the type HP (T+0x5E); GATE kind 3 uses the gate object's
	// max HP (+0xC6).
	max := s.Proto.HP
	if s.Proto.Struction == structure.StructGate {
		max = s.MaxHP
	}
	return &ui.TargetInfo{
		Item: true, Building: true, Icon: ui.ItemIcon(s.Proto.Struction),
		ItemW: ui.ItemBarWidth(int32(ps.target.shownHP), max),
	}
}

// structHit is the hit hook of the structure handlers: Result.HUDTarget is set
// by the handler when the attacker is the main character [C i62 Q2.2].
func (cb *combatSim) structHit(s *structure.Structure, r structure.Result) {
	if r.HUDTarget && cb.ps != nil {
		cb.ps.target.setItem(cb.ps, int32(s.ID))
	}
}
