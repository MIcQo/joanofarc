package engine

import (
	"encoding/binary"

	"joanofarc/internal/entities"
	"joanofarc/internal/input"
	"joanofarc/internal/ui"
)

// Card world rectangle [H]: DAT_00A48868..74 is a runtime value the image does
// not initialise, so the "world" is taken as everything outside the 800 x 600
// inventory area, the same limit the ground drop uses (i29 1.6).
const cardWorldW, cardWorldH = 800, 600

// cardSwitch is the unit switch of 0x6F7780 [C: i29 1.1]: with nothing held, a
// left press in the world rect on a unit whose ranking +0x104 is above 3
// makes the card show that unit and forces the inventory page (the
// 0x42FF90 test is not read [H]).
func (h *hudRuntime) cardSwitch(ps *playSession, press bool) {
	c := &h.card
	if !press || c.inv.Holding() || ps == nil || ps.pv == nil || ps.mp == nil {
		return
	}
	if c.mx < cardWorldW && c.my < cardWorldH {
		return
	}
	_, pick := ps.screenPick(&input.Frame{CursorX: c.winX, CursorY: c.winY})
	if pick.Unit == nil {
		return
	}
	t, ok := ps.mp.ents.Units.Get(pick.Unit.Recno)
	if !ok || int32(binary.LittleEndian.Uint32(t.Raw[entities.UnitOffTier:])) <= 3 {
		return
	}
	c.shown = pick.Unit.Recno
	c.right = ui.RightInventory
	c.inv = ui.InvState{HoverIdx: -1, MovedMs: c.movedMs}
}
