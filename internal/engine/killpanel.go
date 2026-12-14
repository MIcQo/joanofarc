package engine

import (
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/ui"
)

// killPanelModel feeds the kill / goal-counter panel (0x6DF180) from the
// script state: KillIface holds 1 + the counter type of each open slot
// (start_kill_interface / _2), the limits come from set_kill_citizen_limit
// / _2 (0x65E7D0 -> +0xA, 0x65E880 -> +0xE) and the live counters are the
// globals the draw reads per type.
func killPanelModel(ws *gscript.WorldState) *ui.KillPanel {
	m := &ui.KillPanel{Cut: ws.Cut.Active}
	limits := [2]int{ws.KillLimit, ws.KillLimit2}
	for i, v := range ws.KillIface {
		if v == 0 {
			continue
		}
		s := ui.KillSlot{Open: true, Type: v - 1, Target: limits[i]}
		switch s.Type {
		case ui.KillCitizens:
			s.Cur = ws.CitizenKilled // DAT_00A5918D
		case ui.KillFemaleCitizens:
			s.Cur = ws.Misc.FCitizenKilled // DAT_00A59199
		case ui.KillHouses:
			s.Cur = ws.Misc.HouseBurnt // DAT_00A591A5
		case ui.KillTimer:
			s.Cur = ws.CountTime[0] // DAT_00A59171, ms
		case ui.KillSaved:
			s.Cur = ws.CitizenSaved // DAT_00A591C8
		case ui.KillGold:
			s.Cur = ws.GoldCratesGot // DAT_00A591B6
		}
		m.Slots[i] = s
	}
	return m
}
