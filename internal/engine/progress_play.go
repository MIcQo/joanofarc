package engine

import (
	"strings"

	"joanofarc/internal/entities"
	"joanofarc/internal/rules"
	"joanofarc/internal/ui"
)

// controllerModeRTS is DAT_00A5B9F8 == 4: the RTS controller, where XP does not
// feed the command points.
const controllerModeRTS = 4

// defaultMaxCom is GAMEPLAY.RES MAX_COM.
const defaultMaxCom = 2000

// wireProgress installs the XP / level-up reactions of 0x5229A0 and 0x522C40
// on the script host [C: docs/ghidra/i10-messages-levelup.md Q2]:
//   - XP of the controlled hero feeds the command points (+amount, capped at
//     MAX_COM, not in RTS mode) and plays the "EXPUP" sound;
//   - a level-up of the controlled hero plays the "LEVELUP" sound (0x494810, a
//     3-D sound by name, never a message) and refills the combat stats that
//     mirror the record's HP/EP;
//   - a level-up of a non-controlled hero in control mode 4 posts the CHARMOVE
//     attention pop-up, which is also logged (kind 1).
//
// No level-up or XP line ever goes to the message log.
func (ps *playSession) wireProgress(sc *missionScript, hud *hudRuntime) {
	maxCom := defaultMaxCom
	if ps.cb != nil && ps.cb.cc.MaxCom > 0 {
		maxCom = ps.cb.cc.MaxCom
	}
	// 0x41C810 sets DAT_00A5B9F0 = P+0x40 after the first script pass (0 in a
	// new game, carried after NEXT MISSION); 0x456960 (refill to MAX_COM) is
	// only the debug console's add_command_point (0x454C80).
	ps.cmd = rules.CommandPoints{Cur: int(sc.Carry.profile().CommandPoints), Max: maxCom}
	if ps.cb != nil {
		ps.cb.grantXP = sc.AddExperience // kill XP -> record XP, command points, level-up
	}
	prevXP, prevLU := sc.OnXP, sc.OnLevelUp
	sc.OnXP = func(u, xp int) {
		main := int32(u) == ps.recno
		mode := 0
		if ps.rts != nil && ps.rts.Active {
			mode = controllerModeRTS
		}
		ps.cmd.AddXP(xp, main, mode)
		if main {
			ps.audio.playCodeAt("EXPUP", ps.pos)
			if hud != nil {
				hud.xp.Push(xp) // 0x5229A0 l.49: +XP odometer 0x6FE520 [C i58 Q1]
			}
		}
		if prevXP != nil {
			prevXP(u, xp)
		}
	}
	sc.OnLevelUp = func(u, gained int) {
		clock := uint32(sc.Clock())
		if hud != nil {
			clock = uint32(hud.e.Clock.GameTimeMS) // the clock the HUD arrow reads (DAT_00A500BA)
		}
		markLevelUp(sc, u, clock) // 0x522C40: +0x130 = 1, +0x131 = clock
		if int32(u) == ps.recno {
			ps.audio.playCodeAt("LEVELUP", ps.pos)
			if hud != nil {
				hud.banner.Start(unitLevelOf(sc, u)) // 0x703680
			}
			if ps.cb != nil {
				if cu := ps.cb.get(u); cu != nil {
					cu.hp, cu.ep = cu.maxH, cu.maxE // 0x4FE510(max) / 0x4FE5D0(max)
				}
			}
		} else if hud != nil {
			hud.levelUpNotice(sc, u)
		}
		if !sc.LevelUpQuiet {
			ps.levelUpFX(u) // flash.txt on the unit (particles_hooks.go)
		}
		if prevLU != nil {
			prevLU(u, gained)
		}
	}
}

// levelUpNotice is the attention pop-up of a non-controlled hero in control
// mode 4 ("%1s has advanced to level %2d ..."): CHARMOVE|3 when the unit
// type's sex byte +0x117 (first letter of unit.res Sex, 0x525080 l.216) is
// 'F', else CHARMOVE|2 [C: 0x522C40 l.51-63 -> 0x4DE5C0 / 0x4DE580; i52].
func (h *hudRuntime) levelUpNotice(sc *missionScript, rec int) {
	u, ok := sc.ents.Units.Get(int32(rec))
	if !ok || u.Raw[entities.UnitOffTier] != controllerModeRTS {
		return
	}
	name := string(u.Raw[0x3D:])
	if i := strings.IndexByte(name, 0); i >= 0 {
		name = name[:i]
	}
	if len(name) > 32 {
		name = name[:32]
	}
	row := 2
	if levelUpFemale(sc, u) {
		row = 3
	}
	text := ui.Format(h.assets.String("CHARMOVE", row), name, entities.UnitLevel(u))
	h.post(ui.LogAttention, "", text)
}

// unitLevelOf is the current level of unit rec (0 when unknown).
func unitLevelOf(sc *missionScript, rec int) int {
	if u, ok := sc.ents.Units.Get(int32(rec)); ok {
		return int(entities.UnitLevel(u))
	}
	return 0
}

// levelUpFemale is the 0x522C40 test unit type +0x117 == 'F'.
func levelUpFemale(sc *missionScript, u *entities.Unit) bool {
	if sc == nil || sc.utypes == nil {
		return false
	}
	id := int(u.Raw[entities.UnitOffType]) | int(u.Raw[entities.UnitOffType+1])<<8
	t, ok := sc.utypes.ByID(id)
	if !ok {
		return false
	}
	sex := strings.TrimSpace(t.Def.Raw["sex"])
	return sex != "" && sex[0] == 'F'
}
