package engine

import (
	"encoding/binary"
	"fmt"

	"joanofarc/internal/entities"
	"joanofarc/internal/ui"
)

// HUD target panel state (top-left enemy HP, icon and name). The setter is
// 0x6FE280(recno) (stores the target, the unit flag +0x37, the HP snapshot
// +0x2C and the stamp +0x38), called from the melee hit 0x5048B0 and the shot
// hit 0x5051E0 when the attacker is the controlled hero, and from the RTS
// attack-cursor hover 0x4450F0. The tick 0x6FD8B0 clears it 3000 ms after the
// last set and eases the shown HP toward the real HP by at most 40 per tick.
// Docs: i41 G3 step 2, i42 0x6FE280 row, h5-ui 0x6F9B60. The building
// variant 0x6FE340 (gates, walls, towers) is not ported.
const (
	targetHoldMs = 3000
	targetEaseHP = 40
	targetTickMs = 33 // [H] the world tick of the port: one ease step per 33 ms
)

// hudTarget lives on the play session (the combat hooks reach it through ps).
type hudTarget struct {
	rec     int32 // +0x33, 0 = none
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
	if t.rec == rec {
		return
	}
	if u, ok := ps.mp.ents.Units.Get(rec); ok {
		t.rec, t.shownHP = rec, int(u.HP)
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
	u, ok := ps.mp.ents.Units.Get(t.rec)
	if !ok {
		return
	}
	t.acc += dtMs
	for ; t.acc >= targetTickMs; t.acc -= targetTickMs {
		hp := int(u.HP)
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
	if a != nil && v != nil && a.hero {
		cb.ps.target.set(cb.ps, int32(v.rec))
	}
}

// targetInfo is the panel model of 0x6F9B60, nil when there is no target.
func (ps *playSession) targetInfo() *ui.TargetInfo {
	t := &ps.target
	if t.rec == 0 || ps.mp == nil || ps.mp.ents == nil {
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
