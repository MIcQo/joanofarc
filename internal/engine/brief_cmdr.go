package engine

import (
	"joanofarc/internal/entities"
	"joanofarc/internal/ui"
)

// Objective menu page 4, the commanders (ui/brief_cmdr.go has the layout):
// open 0x728A90 -> 0x728390, input 0x7277A0, draw 0x725870 / 0x727740 [C].
//
// Not ported: the preview of the selected commander. 0x729200 / 0x729590
// build an actor +0x159 (the type's level model, its weapon items on their
// bones, F_IDLE) in the scene +0x151, and 0x4D48F0 renders the camera +0x155
// (viewport (571,203)-(886,449), 0x613CA0(8.0, 520.0, 520.0)) between the
// two 2-D passes of the menu: over the BG_F / BG_E / BG_M backdrop that
// 0x725870 queued and under the IMG_F frame of 0x727740. The port's
// rendering.Scene draws every SubView before the one 2-D flush (scene.go,
// "sub_views" then "ui_2d"), so a view queued here would sit under the
// opaque backdrop; a 2-D flush ahead of the sub views is needed first.

// commanderTierMin is the rank gate of 0x728A90 (cmp +0x104, 4; jl): GENERAL
// and KING.
const commanderTierMin = 4

// scenarioGeneralsRebuild is the list part of 0x728A90: 0x4CDDC0 empties the
// scenario general list (+0x235, count +0x275) and every valid unit from the
// highest recno down with rank +0x104 >= 4 is appended by 0x4CDD40 (at most
// 31). It replaces whatever add_scenario_general put there.
func scenarioGeneralsRebuild(sc *missionScript) {
	m := &sc.State().Misc
	for i := 0; i < m.GeneralCount && i < len(m.Generals); i++ {
		m.Generals[i] = 0
	}
	m.GeneralCount = 0
	var recs []int32
	sc.ents.Units.ForEachLive(func(rec int32, u *entities.Unit) {
		if rdI32(u.Raw[:], entities.UnitOffTier) >= commanderTierMin {
			recs = append(recs, rec)
		}
	})
	for i := len(recs) - 1; i >= 0; i-- {
		if id := int(int16(recs[i])); id > 0 && m.GeneralCount < len(m.Generals) {
			m.Generals[m.GeneralCount] = id
			m.GeneralCount++
		}
	}
}

// commanders is the open 0x728A90 and the unit data 0x728390 / 0x725870
// read: the general list is rebuilt, then every entry that is valid, has
// +0x30 == 0 and belongs to FRENCH, ENGLISH or MERCEN becomes a row source,
// in list order, with its name +0x3D and the members of its team +0x33
// (count +2, recnos from +3) that are valid and not the commander itself.
// The menu pauses the mission, so the snapshot stays what the original reads
// each frame.
func (h *hudRuntime) commanders(sc *missionScript) []ui.Commander {
	if sc == nil || sc.unitsHost == nil || sc.ents == nil {
		return nil
	}
	scenarioGeneralsRebuild(sc)
	sides := map[int]ui.CmdrSide{ // 0x4B91A0 / 0x4B67E0 on the three names
		sc.NationID("FRENCH"):  ui.CmdrFrench,
		sc.NationID("ENGLISH"): ui.CmdrEnglish,
		sc.NationID("MERCEN"):  ui.CmdrMercen,
	}
	var heroNation int16
	hero := false
	if h.ps != nil {
		if hu, ok := sc.ents.Units.Get(h.ps.recno); ok {
			heroNation, hero = hu.NationID, true
		}
	}
	m := &sc.State().Misc
	var out []ui.Commander
	for i := 0; i < m.GeneralCount && i < len(m.Generals); i++ {
		rec := m.Generals[i]
		u, ok := sc.ents.Units.Get(int32(rec))
		if !ok || u.Raw[unitOffStripGate] != 0 {
			continue
		}
		side, ok := sides[int(u.NationID)]
		if !ok {
			continue
		}
		c := ui.Commander{
			Name: cString(u.Raw[unitOffLongName : unitOffLongName+0x40]),
			Side: side,
			// 0x5094D0(commander, main character): the main character
			// exists, has a nation and 0x4B6860 holds.
			Hostile: hero && heroNation != 0 && sc.Hostile(int(u.NationID), int(heroNation)),
		}
		if u.Sub33 != nil {
			c.HasTeam = true
			c.TeamCount = int(int8(u.Sub33[teamOffCount]))
			for _, mr := range teamList(u.Sub33[:]) {
				mu, ok := sc.ents.Units.Get(int32(mr))
				if !ok || mr == rec {
					continue
				}
				t := ui.CmdrTroop{HP: int(mu.HP), MaxHP: int(mu.BaseMaxHP), Level: entities.UnitLevel(mu)}
				if sc.utypes != nil {
					if ut, ok := sc.utypes.ByID(unitTypeID(mu)); ok {
						t.Type = ut.Def.Code
					}
				}
				c.Troops = append(c.Troops, t)
			}
		}
		out = append(out, c)
	}
	return out
}
