package rules

// Combat rule formulas recovered in docs/ghidra/g5-combat-ai.md. All pure
// functions; callers own state. Parity behaviour only.

// CombatConsts holds the gameplay constants used below (resources.Gameplay).
type CombatConsts struct {
	EgAtkMP, EgAtkHP int // percentages of max EP / max HP [C 0x437997, 0x4379E2]
	TFallF, VFallF   int
	FFallR, ArrFall  int
	FellDur, InvcDur int
	ChainPro         int
	MaxCom           int
	DefFall          float32 // DEF_FALL (0.2)
}

// EnergyAttackCost returns (EP, HP) cost of an energy attack (action 0x1E):
// ep = ftol(epConsume * (maxEP*EGATK_MP/100) / 100), hp = ftol(maxHP*EGATK_HP/100)
// with float32 intermediates [C 0x437910]. epConsume starts at 100.
func EnergyAttackCost(c CombatConsts, maxEP, maxHP, epConsume int) (ep, hp int) {
	base := float32(maxEP*c.EgAtkMP) / 100.0
	ep = int(float32(epConsume) * base / 100.0)
	hp = int(float32(maxHP*c.EgAtkHP) / 100.0)
	return
}

// CanEnergyAttack is the player/auto precondition: EP >= costEP and strictly
// HP > costHP [C 0x437910]. (Other gates: can-act, +0x213, +0x23F lockout.)
func CanEnergyAttack(ep, hp, costEP, costHP int) bool {
	return ep >= costEP && hp > costHP
}

// ScriptCanEnergyAttack mirrors can_energy_attack (0x652C10): hostile-to-player
// units always succeed; others need EP >= costEP and HP > 3*costHP.
func ScriptCanEnergyAttack(hostileToPlayer bool, ep, hp, costEP, costHP int) bool {
	return hostileToPlayer || (ep >= costEP && hp > 3*costHP)
}

// EnergyAttackFree reports whether the order-20 executor (0x4BCA60) charges
// nothing: units hostile to the main character pay no EP/HP.
func EnergyAttackFree(hostileToPlayer bool) bool { return hostileToPlayer }

// RushCost is the rush (action 0x53, order 21 0x4BCDB0) EP cost: the action
// row's ENERGY_PT, scaled by epConsume/100 (integer) when the unit has an
// equipment object [C].
func RushCost(energyPt, epConsume int, hasEquipment bool) int {
	if hasEquipment {
		return epConsume * energyPt / 100
	}
	return energyPt
}

// CanRush: cost <= EP and (0x500D40) row ENERGY_PT < EP strictly.
func CanRush(ep, cost, energyPt int) bool { return cost <= ep && energyPt < ep }

// ClampStability mirrors 0x4FEA80.
func ClampStability(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

// StabilityAfterMelee applies the melee hit formula [C 0x75D540]. force and
// vforce default to 3000/500 when the attacker has no hit script.
func StabilityAfterMelee(c CombatConsts, stability, force, vforce int) int {
	if force+vforce < c.TFallF && vforce < c.VFallF && c.FFallR != 0 {
		return ClampStability(stability - (force+vforce)/c.FFallR)
	}
	return 0
}

// StabilityAfterArrow: stability - ARR_FALL.
func StabilityAfterArrow(c CombatConsts, stability int) int {
	return ClampStability(stability - c.ArrFall)
}

// StabilityRegen runs at most once per 1000 ms while stability < 100
// [C 0x52C490]. knockedDown means action in {0x40,0x41,0x42,0x29}.
func StabilityRegen(c CombatConsts, stability int, knockedDown bool, defense int) int {
	if knockedDown {
		return ClampStability(int((float32(stability) + (float32(defense)*c.DefFall+1.0)*10.0)))
	}
	return ClampStability(int(float32(stability+1) + 10.0*c.DefFall))
}

// StabilityRegenDue reports the once-per-second gate.
func StabilityRegenDue(stability int, stamp, now uint32) bool {
	return stability < 100 && now-stamp >= 1000
}

// FellLock is the stand-up lock set when entering KNOCKDN/2/3 or H_DROP:
// FELL_DUR/5 + random(FELL_DUR) [C 0x501190]. rng(n) returns [0,n).
func FellLock(c CombatConsts, rng func(n int) int) int {
	return c.FellDur/5 + rng(c.FellDur)
}

// InvincibilityOnKnockdown: entering 0x40/0x41/0x42/0x4E, a unit with tier
// (+0x104) >= 4 gets timer = max(timer, INVC_DUR) [C 0x501190]. Tier >= 4, not
// the S09 "+0x82" index.
func InvincibilityOnKnockdown(c CombatConsts, tier int, timer int32) int32 {
	if tier >= 4 && timer < int32(c.InvcDur) {
		return int32(c.InvcDur)
	}
	return timer
}

// TickInvincibility decrements the +0x1DD timer by the frame delta (ms).
func TickInvincibility(timer, deltaMs int32) int32 {
	timer -= deltaMs
	if timer < 0 {
		return 0
	}
	return timer
}

// ChainAllowed mirrors 0x438820: elapsed <= (CHAINPRO/1000*duration)/combo,
// combo being the signed-byte combo level. combo has no upper cap (byte wrap).
func ChainAllowed(c CombatConsts, elapsed, duration float32, combo int8) bool {
	if combo == 0 {
		return false
	}
	return elapsed <= (float32(c.ChainPro)/1000.0*duration)/float32(combo)
}

// NextCombo increments the signed-byte combo counter with no cap (wraps).
func NextCombo(combo int8) int8 { return combo + 1 }

// CommandPoints are XP-fed and capped at MAX_COM; never spent and never
// regenerated over time (COM_LIM/COM_TIME/COM_CONS are dead) [C Q4.6].
type CommandPoints struct {
	Cur, Max int
}

// AddXP mirrors 0x5229A0: only for the main character outside controller mode 4.
func (p *CommandPoints) AddXP(xp int, mainChar bool, controllerMode int) {
	if !mainChar || controllerMode == 4 {
		return
	}
	p.Cur += xp
	if p.Cur >= p.Max {
		p.Cur = p.Max
	}
}

// Refill is mission init (0x456960) and the debug command add_command_point.
func (p *CommandPoints) Refill() { p.Cur = p.Max }

// Shift direction codes -> action ids [C 0x4BF780].
const (
	ActionMoveL = 0x0E
	ActionMoveR = 0x0F
	ActionMoveB = 0x10
	ActionJumpB = 0x15
)

// ShiftAction maps a SHIFT code (1..4) to an action id; ok=false otherwise.
func ShiftAction(code int) (action int, ok bool) {
	switch code {
	case 1:
		return ActionMoveL, true
	case 2:
		return ActionMoveR, true
	case 3:
		return ActionMoveB, true
	case 4:
		return ActionJumpB, true
	}
	return 0, false
}

// UnitRange is get_unit_range (0x65B280) keyed by unit-type class (type +2).
// kind 1..4; anything else returns 0. exists=false returns 0.
func UnitRange(class, kind int) int {
	table := map[int][4]int{
		1: {800, 1600, 2500, 0},
		2: {600, 1200, 2500, 0},
		3: {600, 800, 2500, 0},
		4: {1000, 2000, 2500, 0},
		5: {250, 1200, 1600, 0},
		6: {250, 1400, 1800, 0},
		8: {400, 1600, 1600, 3200},
	}
	row, ok := table[class]
	if !ok || kind < 1 || kind > 4 {
		return 0
	}
	return row[kind-1]
}

// HitReactionAction picks the victim reaction from the relative angle in
// degrees (-180..180) [C 0x75D540 appendix].
func HitReactionAction(a float32) int {
	switch {
	case a >= -45 && a <= 45:
		return 0x23 // ATTACKED
	case a >= -135 && a < -45:
		return 0x27
	case a > 45 && a < 135:
		return 0x28
	}
	return 0x26 // BATTKED (behind)
}

// ThinkDue mirrors the AI cadence of 0x49D810 for a normal unit
// (ForceThink == 0): no think while the order queue is non-empty; otherwise
// when nextThink+interval < clock. A zero nextThink must first be staggered
// by the caller to clock+random(500) (use StaggeredFirstThink).
func ThinkDue(queueCount int, nextThink uint32, intervalMs, clock uint32) bool {
	if queueCount != 0 {
		return false
	}
	return nextThink+intervalMs < clock
}

// StaggeredFirstThink returns the initial +0x29D stamp: clock + random(500).
func StaggeredFirstThink(clock uint32, rng func(n int) int) uint32 {
	return clock + uint32(rng(500))
}

// NativeAIType reports whether the dispatcher 0x5467B0 handles the AI type;
// 16..18 fall back to the script-object virtual call.
func NativeAIType(t int) bool { return t >= 1 && t <= 15 }

// MaxCom default fallbacks are data driven (MAX_COM=2000 in GAMEPLAY).
// TODO(ghidra g5 Q4.10): think interval (type +0x121) and AI id (+0x125)
// key names in unit.res are unresolved.
