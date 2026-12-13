package engine

import (
	"joanofarc/internal/format/mapmarker"
	gscript "joanofarc/internal/gameplay/script"
)

// gameHooks are the live-game services behind the six Q4.27 script built-ins
// (is_facing_enemy needs none). The play session fills them in.
type gameHooks struct {
	CanAttackDown func(u int) bool
	TrackEnds     func(track int) (first, last [3]float32, ok bool)
	MinimapIcon   func(name string) (enabled, present bool)
	Switch        func(arg int)
	DefaultWeapon func(u int)
	TeamCapacity  func(leader, members int) int
}

var _ gscript.GameHost = (*unitsHost)(nil)

func (h *unitsHost) UnitCanAttackDown(u int) bool {
	return h.Game.CanAttackDown != nil && h.Game.CanAttackDown(u)
}

func (h *unitsHost) TrackEnds(track int) (first, last [3]float32, ok bool) {
	if h.Game.TrackEnds == nil {
		return first, last, false
	}
	return h.Game.TrackEnds(track)
}

func (h *unitsHost) MinimapIconEnabled(name string) (enabled, present bool) {
	if h.Game.MinimapIcon == nil {
		return false, false
	}
	return h.Game.MinimapIcon(name)
}

func (h *unitsHost) SwitchControllable(arg int) {
	if h.Game.Switch != nil {
		h.Game.Switch(arg)
	}
}

func (h *unitsHost) TeamCapacity(leader, members int) (int, bool) {
	if h.Game.TeamCapacity == nil {
		return 0, false
	}
	return h.Game.TeamCapacity(leader, members), true
}

func (h *unitsHost) DefaultWeapon(u int) {
	if h.Game.DefaultWeapon != nil {
		h.Game.DefaultWeapon(u)
	}
}

// wireGameHooks connects the script host to the session (and the HUD's minimap
// markers). Called once the HUD exists; every hook tolerates a missing piece.
func (ps *playSession) wireGameHooks(sc *missionScript, hud *hudRuntime) {
	if sc == nil {
		return
	}
	sc.Game = gameHooks{
		CanAttackDown: func(u int) bool {
			if int32(u) == ps.recno {
				return ps.downAttackRow() != nil // 0x500D40(0x22) on the hero's table
			}
			cu := ps.cb.get(u)
			return cu != nil && ps.cb.clip(cu, "DOWNATK") != nil
		},
		TrackEnds: func(id int) (first, last [3]float32, ok bool) {
			if ps.ai == nil {
				return first, last, false
			}
			n := ps.ai.trackNodes(id)
			if len(n) == 0 {
				return first, last, false
			}
			return n[0], n[len(n)-1], true
		},
		MinimapIcon: func(name string) (bool, bool) {
			if hud == nil || hud.markers == nil {
				return false, false
			}
			return hud.enabled.Get(name), true
		},
		Switch:        func(arg int) { ps.switchHero(arg) },
		DefaultWeapon: func(u int) { ps.refreshEquipment(u) },
		TeamCapacity: func(leader, members int) int {
			if cu := ps.cb.get(leader); cu != nil {
				return ps.cb.troopCapacity(cu, members) // 0x448080 with the 0x17 enhancer
			}
			return 0x14
		},
	}
	ps.cb.switchHero = func(*cunit) { ps.switchHero(0) } // 0x7C6240: the dead non-JOAN main character
	if hud != nil {
		ps.onMap = func(p [3]float32) bool { return hud.minimapWindow(ps, p) }
	}
}

// switchHero is 0x432300(arg): every caller (the script built-in, the dead
// main character, the SWITCH CHARACTER key, the RTS exit) comes here. It
// resolves the target hero unit and records the request; the unit-record state
// is rebound by rebindState; the live controller (model, camera, HUD) needs a
// second hero actor and is not done [H, not done].
func (ps *playSession) switchHero(arg int) int {
	ps.SwitchRequests++
	sc := ps.mp.script
	if sc == nil || ps.cb == nil {
		return 0
	}
	target := ps.cb.switchTarget(arg, sc.SearchUnitByCode, ps.onMap)
	if target == 0 {
		return 0
	}
	ps.bowLeaveFor() // 0x432300 -> 0x42B6E0 (bow_aim.go)
	ps.SwitchTarget = target
	if ps.rebind != nil {
		ps.rebind(target)
	} else {
		ps.rebindState(target)
	}
	return target
}

// rebindState is the unit-record part of the rebind sequence 0x42F9C0 /
// 0x432300 [C i24 s7]: the controller id (WorldState.Main[1] = DAT_00A47C36),
// the old unit becomes AI driven (+0x102 = 1) and keeps its saved order record,
// the new unit is directly controlled (+0x102 = 0), its own order record is
// saved (+0x2A5 -> +0x2BE) and cleared (0x4E4520 with no order). The camera
// swing, HUD / portrait copy, minimap hero and the live hero actor (ps.recno,
// physics body, model) are NOT rebound [H, not done]: the port has a single
// hero body.
func (ps *playSession) rebindState(target int) {
	if ps.mp == nil || ps.mp.script == nil || ps.mp.ents == nil {
		return
	}
	ws := ps.mp.script.State()
	old := ws.Main[1]
	nu, ok := ps.mp.ents.Units.Get(int32(target))
	if !ok || old == target {
		return
	}
	const orderOff, orderLen, savedOff = 0x2A5, 0x19, 0x2BE
	nu.Raw[0x102], nu.Raw[0x103] = 0, 0 // directly controlled
	copy(nu.Raw[savedOff:savedOff+orderLen], nu.Raw[orderOff:orderOff+orderLen])
	clear(nu.Raw[orderOff : orderOff+orderLen])
	if ou, ok := ps.mp.ents.Units.Get(int32(old)); ok {
		ou.Raw[0x102], ou.Raw[0x103] = 1, 0 // AI driven
		saved := ou.Raw[savedOff : savedOff+orderLen]
		if !allZero(saved) || allZero(ou.Raw[orderOff:orderOff+orderLen]) {
			copy(ou.Raw[orderOff:orderOff+orderLen], saved)
		}
		ou.SyncFromRaw()
	}
	nu.SyncFromRaw()
	ws.Main[1] = target
}

func allZero(b []byte) bool {
	for _, c := range b {
		if c != 0 {
			return false
		}
	}
	return true
}

// refreshEquipment re-reads the unit's weapon reach after the script recreated
// its default weapon items (get_default_weapon).
func (ps *playSession) refreshEquipment(u int) {
	if ps.cb == nil {
		return
	}
	if cu := ps.cb.get(u); cu != nil {
		ps.cb.syncRecord(cu)
	}
}

// applyIcons copies the script's set_minimap_icon_display_enable values onto
// the HUD's marker set (the marker display byte of 0x65EC90).
func applyIcons(en mapmarker.Enabled, icons map[string]int) {
	for name, v := range icons {
		en.Set(name, v != 0)
	}
}
