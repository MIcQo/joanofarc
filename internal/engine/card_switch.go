package engine

import (
	"encoding/binary"

	"joanofarc/internal/entities"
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
// l.99-106; heroTypeCodes is the static table 0x9F861C [C i56 row 3]).
// The unit is picked by 0x6FFD90 (this = 0xA4D618, the HUD), which is not a
// world pick: it tests the hero-strip portraits (ui.HeroPortraitAt), so only
// a press on a strip portrait switches the card [C: 0x6FFD90, dis 0x6F7B1A].
// It reports whether the press switched the unit (0x6F7780 returns 1).
func (h *hudRuntime) cardSwitch(ps *playSession, press bool) bool {
	c := &h.card
	if !press || c.inv.Holding() || ps == nil || ps.mp == nil || ps.mp.ents == nil {
		return false
	}
	rec, ok := ps.stripPick(c.mx, c.my)
	if !ok {
		return false
	}
	t, ok := ps.mp.ents.Units.Get(rec)
	if !ok || int32(binary.LittleEndian.Uint32(t.Raw[entities.UnitOffTier:])) <= 3 {
		return false
	}
	c.shown = rec
	if cardForcesInventory(ps.mp.script, t) {
		c.right = ui.RightInventory
	}
	c.inv = ui.InvState{HoverIdx: -1, MovedMs: c.movedMs}
	return true
}

// stripPick is 0x6FFD90: the strip hero whose portrait holds the canvas
// point; a slot whose unit is gone (0x428B70 != 0) is skipped.
func (ps *playSession) stripPick(x, y int) (int32, bool) {
	slots := ps.holdSlots()
	for k, rec := range slots {
		if _, ok := ps.mp.ents.Units.Get(int32(rec)); ok && ui.HeroPortraitHit(ui.Default, len(slots), k, x, y) {
			return int32(rec), true
		}
	}
	return 0, false
}

// cardForcesInventory is the 0x42FF90 test of 0x6F7780 l.99-106: the
// inventory page is forced (0x6F7F20(1)) only for a unit that is not a party
// hero.
func cardForcesInventory(sc *missionScript, t *entities.Unit) bool {
	return sc == nil || heroTypeIndex(unitCode(sc, t)) < 0
}
