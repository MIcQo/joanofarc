package engine

import (
	"joanofarc/internal/animation"
	"joanofarc/internal/rules"
)

// The live halves of can_rush_attack 0x652B00 and can_energy_attack 0x652C10
// past their hostile-to-hero shortcut, shared by the script built-ins
// (gscript.AttackGateHost) and the AI (aiRuntime.CanRush /
// CanEnergyAttack).

// attackRow is 0x416DC0(action) on the unit's animation object (+0x2F1):
// the row of the movement, nil for a unit without one. The controlled hero
// reads its own action table (heroRow, as the CanAttackDown hook does).
func (ps *playSession) attackRow(u int, movement string) *animation.Action {
	if int32(u) == ps.recno {
		return ps.heroRow(animation.ActionKey{Position: "STAND", Movement: movement})
	}
	cu := ps.cb.get(u)
	if cu == nil {
		return nil
	}
	return ps.cb.clip(cu, movement)
}

// rushGate is 0x652B00 past the shortcut: the RUSH row (0x416DC0(0x53))
// exists and is open, COMBOAVAIL 'Y' (0x416ED0) or a RUSH_ATTACK entry of
// the unit's skill table taken (0x50D320(0xC)).
func (ps *playSession) rushGate(u int) bool {
	if ps.cb == nil {
		return false
	}
	row := ps.attackRow(u, "RUSH")
	return row != nil && (rowAvailable(row) || ps.skillTakenAnyOf(int32(u), skillRushAttack))
}

// energyGate is 0x652C10 past the shortcut (dis 0x652C85-0x652D6C): EP
// +0x145 >= the EP cost and HP +0x135 > 3 * the HP cost (the costs of
// rules.EnergyAttackCost over 0x523700, 0x523320 and 0x497E10(0x15)), then
// the ENGATK row (0x416DC0(0x1E)) exists and is open: COMBOAVAIL 'Y' or the
// learned count of the unit's ENERGY_ATTACK entry 0x50D3D0(0xD, 0) >= 1.
func (ps *playSession) energyGate(u int) bool {
	if ps.cb == nil {
		return false
	}
	cb := ps.cb
	cu := cb.get(u)
	if cu == nil {
		return false
	}
	ep, hp := rules.EnergyAttackCost(cb.cc, cb.effMaxE(cu), cb.effMaxH(cu), cb.epConsume(cu))
	if !rules.ScriptCanEnergyAttack(false, cu.ep, cu.hp, ep, hp) {
		return false
	}
	row := ps.attackRow(u, "ENGATK")
	return row != nil && (rowAvailable(row) || ps.skillValueOf(int32(u), skillEnergyAttack) >= 1)
}
