package engine

import (
	"encoding/binary"

	"joanofarc/internal/entities"
	"joanofarc/internal/input"
	"joanofarc/internal/ui"
)

// Card world rectangle: 0x4B0930(0) (from 0x6037F0) copies the static table
// 0xA016A0 to 0xA48858, so DAT_00A48868..74 is (0,0)-(1023,767): every press
// on the screen passes the 0x5940F0 test [C: i52]. The card's own buttons
// (0x6218C0, tested first) consume their presses.

// cardSwitch is the unit switch of 0x6F7780 [C: i29 1.1]: with nothing held, a
// left press in the world rect on a unit whose ranking +0x104 is above 3
// makes the card show that unit; the inventory page is forced (0x6F7F20(1))
// only when the unit is not a party hero (0x42FF90 == 0, 0x6F7780
// l.99-106; [H] heroTypeCodes stands in for the run-time table 0x9F861C).
// It reports whether the press switched the unit (0x6F7780 returns 1).
func (h *hudRuntime) cardSwitch(ps *playSession, press bool) bool {
	c := &h.card
	if !press || c.inv.Holding() || ps == nil || ps.pv == nil || ps.mp == nil {
		return false
	}
	_, pick := ps.screenPick(&input.Frame{CursorX: c.winX, CursorY: c.winY})
	if pick.Unit == nil {
		return false
	}
	t, ok := ps.mp.ents.Units.Get(pick.Unit.Recno)
	if !ok || int32(binary.LittleEndian.Uint32(t.Raw[entities.UnitOffTier:])) <= 3 {
		return false
	}
	c.shown = pick.Unit.Recno
	if cardForcesInventory(ps.mp.script, t) {
		c.right = ui.RightInventory
	}
	c.inv = ui.InvState{HoverIdx: -1, MovedMs: c.movedMs}
	return true
}

// cardForcesInventory is the 0x42FF90 test of 0x6F7780 l.99-106: the
// inventory page is forced (0x6F7F20(1)) only for a unit that is not a party
// hero.
func cardForcesInventory(sc *missionScript, t *entities.Unit) bool {
	return sc == nil || heroTypeIndex(unitCode(sc, t)) < 0
}
