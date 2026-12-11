// Package ai implements the native AI handlers of joan.exe (dispatcher
// 0x5467B0 and its 15 handler families) from docs/ghidra/h3-ai.md and
// g5-combat-ai.md. It depends only on the small World interface so it can be
// unit-tested without the engine; the engine implements World later.
package ai

// Task ids (unit +0x2A5).
const (
	TaskSpecial         = 0
	TaskAttackPlace     = 1
	TaskRecruitTroop    = 3
	TaskHelpTroop       = 4
	TaskFlee            = 5
	TaskDefendPlace     = 6
	TaskIdle            = 7
	TaskScout           = 9
	TaskFollowUnit      = 10
	TaskRetreat         = 11
	TaskRTSMoveTo       = 12
	TaskRTSAttackUnit   = 13
	TaskApproachPlace   = 14
	TaskLargeWeaponPush = 15
	TaskRTSAttackItem   = 17
	TaskDefendUnit      = 18
	TaskInternal        = 19
	TaskWander          = 101 // citizen: wander inside radius p3 around (p1,p2)
)

// Order ids (queue executors, g5 section E).
const (
	OrderComboAttack     = 1
	OrderShoot           = 2
	OrderBlock           = 4
	OrderShift           = 6
	OrderMoveToTarget    = 7
	OrderMoveToRelative  = 8
	OrderMoveOnTrack     = 9
	OrderTurn            = 10
	OrderIdle            = 11
	OrderApproachEnemy   = 12
	OrderApproachItem    = 13
	OrderApproachPlace   = 14
	OrderFollowFormation = 15
	OrderFollowUnit      = 16
	OrderJump            = 3
	OrderMove            = 5
	OrderGateOpen        = 17
	OrderRecruit         = 18
	OrderDownAttack      = 19
	OrderEnergyAttack    = 20
	OrderRushAttack      = 21
	OrderSpecialMovement = 0x16
)

// Attack modes set by set_mode (0x6515D0).
type Mode int

const (
	ModeIdle Mode = iota
	ModeActive
	ModeAttack
)

// Action ids used by the AI rules.
const (
	ActionDie     = 0x2A
	ActionDownAtk = 0x22
)

// Native AI handler ids (rules.AIIDByName).
const (
	AIHumanLightInfantry = 1
	AIHumanLightGeneral  = 2
	AISpecialGeneral     = 3
	AIHumanHeavyInfantry = 4
	AIHumanHeavyGeneral  = 5
	AIArcher             = 6
	AIArcherGeneral      = 7
	AICannon             = 8
	AIAutobow            = 9
	AIBatterRam          = 10
	AICampHorse          = 11
	AICart               = 12
	AICitizen            = 13
	AITrebuchet          = 14
	AIPig                = 15
)

// Search filter letters (0x503680).
const (
	FilterEnemy     = "E"
	FilterTarget    = "T"
	FilterLeader    = "L"
	FilterEnemyGate = "EGC"
	// TODO(ghidra h3 8.4): semantics of 'K' (class 0x12 only vs everything but) unverified.
	FilterEnemyStruct      = "EK"
	FilterSiege            = "S"
	FilterEnemySiegeTarget = "EC"
	FilterMover            = "M"
	FilterFire             = "F"
)

// Combo strings (0x9D7DD4...).
const (
	ComboA    = "A"
	ComboAA   = "AA"
	ComboAAA  = "AAA"
	ComboAAB  = "AAB" // 0x9D7DD8, type 2 (0x538340)
	ComboAAAA = "AAAA"
	ComboAAAB = "AAAB"
	ComboB    = "B"
)

// Behaviour strings passed to set_unit_attack_behaviour.
const (
	BehaviourNearest       = "NEAREST"
	BehaviourWeakest       = "WEAKEST"
	BehaviourNearestArcher = "NEAREST_ARCHER"
	BehaviourNearestHigh   = "NEAREST_HIGH_PRIORITY"
)

// BehaviourFor returns the behaviour string set by each handler's preamble.
func BehaviourFor(aiID int) string {
	switch aiID {
	case AIArcher, AIArcherGeneral, AICannon, AIAutobow, AIBatterRam, AITrebuchet:
		return BehaviourWeakest
	}
	return BehaviourNearest
}
