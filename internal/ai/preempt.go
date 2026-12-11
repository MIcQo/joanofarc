package ai

// PreemptState is what 0x4BB3E0 reads of the unit and its running order.
type PreemptState struct {
	Action   int    // unit +0x215
	Airborne bool   // unit +0x213 == 1
	ClipDone bool   // the running clip has no time left
	Deadline uint32 // running order deadline (+0x3A)
	Now      uint32 // game clock
}

// CanPreempt is 0x4BB3E0(order, unit) [C i42 2.1]: whether the running order
// id may be replaced by a strictly higher-priority queue head.
func CanPreempt(id int, s PreemptState) bool {
	in := func(set ...int) bool {
		for _, a := range set {
			if s.Action == a {
				return true
			}
		}
		return false
	}
	switch id {
	case 0:
		return true
	case OrderComboAttack, OrderDownAttack: // 0x4C0C40, 0x4C0D40
		return !in(0x1C, 0x49)
	case OrderShoot: // 0x4C0D90
		return !in(0x30, 0x32, 0x33, 0x34, 0x36, 0x38, 0x39)
	case OrderJump: // 0x4C0F30
		return !s.Airborne || s.ClipDone
	case OrderBlock: // 0x4C0EE0
		return !in(0x2B, 0x2D)
	case OrderMove: // 0x4C0F90
		return !in(9, 0x0A, 0x0B)
	case OrderShift, OrderMoveToTarget, OrderMoveToRelative, OrderMoveOnTrack,
		OrderApproachEnemy, OrderApproachItem, OrderApproachPlace, OrderFollowFormation,
		OrderFollowUnit, OrderSpecialMovement:
		return true
	case OrderTurn: // 0x433A90 [S: +0x3A is the order's own deadline]
		return s.Deadline < s.Now
	case OrderIdle, OrderGateOpen, OrderRecruit: // 0x4C1090, 0x4C10F0, 0x4C1150
		return s.Deadline < s.Now || s.ClipDone
	case OrderEnergyAttack: // 0x4C0C90
		return !in(0x1E, 0x1F, 0x20, 0x21)
	case OrderRushAttack: // 0x43BBC0
		return s.Action != 0x53
	}
	return false
}
