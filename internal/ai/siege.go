package ai

import "math"

// Siege handlers of types 8 (CANNON, 0x533170), 14 (TREBUCHET, 0x533920),
// 9 (AUTOBOW) and 10 (BATTERING RAM, 0x533440) [C i34 1.2].

// siegeAng2 is the 65-degree elevation limit of the "S" / "E" searches.
const siegeAng2 = 0x41

// siegeCannon runs the cannon and trebuchet dispatchers: return in a hit
// action; has_slot("M") / has_slot("F") are tested as != 0 (so -1 counts as
// crewed); both 0 clear the queue; task 7 returns.
func siegeCannon(w World, aiID, u int) int {
	if w.InHitAction(u) {
		return 1
	}
	m, f := w.HasSlot(u, FilterMover), w.HasSlot(u, FilterFire)
	if m == 0 && f == 0 {
		w.Queue(u).Clear()
		return 1
	}
	task := w.Task(u)
	if task == TaskIdle {
		return 1
	}
	treb := aiID == AITrebuchet
	if m != 0 {
		switch task {
		case TaskRTSMoveTo:
			return rtsMoveTo(w, u) // 0x545EA0
		case TaskApproachPlace:
			return approachPlace(w, u) // 0x546050
		case TaskInternal:
			if treb {
				return rtsMoveTo(w, u) // 0x545EA0
			}
			return cannonInternal(w, u) // 0x543C10
		}
	}
	if f != 0 {
		switch task {
		case TaskSpecial, TaskRetreat:
			if treb {
				return trebEngage(w, u)
			}
			return cannonEngage(w, u)
		case TaskAttackPlace:
			if treb {
				return trebAttackPlace(w, u)
			}
			return cannonEngage(w, u)
		case TaskRTSAttackUnit:
			if treb {
				return trebRTSUnit(w, u)
			}
			return cannonRTSUnit(w, u)
		case TaskRTSAttackItem:
			if treb {
				return trebRTSItem(w, u)
			}
			return cannonRTSItem(w, u)
		}
	}
	return 1
}

// cannonRange is 1600, or 2500 when the engine weapon item class is 0xB.
func cannonRange(w World, u int) int {
	if w.EngineItemClass(u) == 0xB {
		return 2500
	}
	return 1600
}

// cannonEngage is 0x543800: the leader block has only the prio 2 follow
// order (no prio -2 order).
func cannonEngage(w World, u int) int {
	w.Search(u, FilterTarget, 0) // result unused [C]
	if w.Leader(u) > 0 && w.Search(u, FilterLeader, 1000) == 0 {
		teamOrder(w, u, OrderFollowFormation, 2, 0, 0, 0, 0, 10000)
		w.SetTarget(u, 0)
		return 1
	}
	return cannonBody(w, u, false)
}

// cannonInternal is task 19 0x543C10: the engage body without the leader
// block, idle tail MOVE_TO_TARGET(p1, p2, p3) and end inside 201.
func cannonInternal(w World, u int) int {
	w.Search(u, FilterTarget, 0) // result unused [C]
	return cannonBody(w, u, true)
}

func cannonBody(w World, u int, moveTail bool) int {
	R := cannonRange(w, u)
	if w.HasSlot(u, FilterFire) == 0 {
		return 1
	}
	tgt := w.SearchEx(u, FilterSiege, R, 0, 0, 0, siegeAng2)
	if tgt == 0 {
		tgt = w.SearchEx(u, FilterEnemy, R, 0, 0, 0, siegeAng2)
	}
	ec := w.SearchItem(u, FilterEnemySiegeTarget, 3000)
	if tgt != 0 || ec != 0 {
		w.SetMode(u, ModeAttack)
	} else {
		w.SetMode(u, ModeActive)
	}
	if isAttack(w, u) {
		if ec != 0 {
			turnItem(w, u, ec, 3)
			order(w, u, OrderShoot, 2, 2, ec, 0, 0, 1500)
			return 1
		}
		if tgt != 0 {
			if !w.TerrainBlocked(u, tgt) {
				turn(w, u, tgt, 3)
				return fire(w, u, 1, tgt)
			}
			w.SetMode(u, ModeActive)
		}
	}
	if isIdle(w, u) {
		if moveTail {
			return t2Finish(w, u, t2Cfg{tail: t2TailMove})
		}
		if w.TaskPara(u, 1) == 0 {
			if c := w.SearchItem(u, FilterEnemySiegeTarget, 4000); c > 0 {
				order(w, u, OrderApproachItem, 1, c, 800, 400, 0, 30000)
				return 1
			}
		}
		w.SetMode(u, ModeIdle)
	}
	return 1
}

// cannonRTSUnit is task 13 0x5442D0. The approach passes p2 = range2 - 2000
// (-400 for the cannon's 1600) and p3 = 2000 [C].
func cannonRTSUnit(w World, u int) int {
	t := w.TaskPara(u, 1)
	if w.InHitAction(u) || w.TargetGone(t, false) {
		w.EndTask(u)
		return 1
	}
	r2 := w.Range(u, 2)
	if int(w.Dist(u, t)) >= r2 {
		order(w, u, OrderApproachEnemy, 1, t, r2-2000, 2000, 0, 30000)
		return 1
	}
	w.SetMode(u, ModeAttack)
	if isAttack(w, u) {
		if !w.TerrainBlocked(u, t) {
			turn(w, u, t, 4)
			return fire(w, u, 1, t)
		}
		w.SetMode(u, ModeActive)
	}
	if isIdle(w, u) {
		order(w, u, OrderApproachEnemy, 1, t, r2-2000, 2000, 0, 30000)
	}
	return 1
}

// siegeItemHP is the HP read of 0x544690 / 0x5450B0: 999 unless the item
// is a gate (class 1) or a wall (class 4).
func siegeItemHP(w World, i int) int {
	switch w.ItemClass(i) {
	case 1, 4:
		return w.ItemHP(i)
	}
	return 999
}

func shootableItem(c int) bool { return c == 10 || c == 1 || c == 4 }

// roundAway is 0x590A20: round half away from zero.
func roundAway(v float64) int {
	if v < 0 {
		return -int(math.Floor(-v + 0.5))
	}
	return int(math.Floor(v + 0.5))
}

// cannonRTSItem is task 17 0x544690.
func cannonRTSItem(w World, u int) int {
	i := w.TaskPara(u, 1)
	if w.InHitAction(u) || w.TargetGone(i, true) {
		w.EndTask(u)
		return 1
	}
	if siegeItemHP(w, i) < 1 {
		w.EndTask(u)
		return 1
	}
	k := int(float64(int16(w.ItemSize(i))) / 2.0) // 0x9CF794 = 2.0
	r2 := w.Range(u, 2)
	if w.ItemDist(u, i) >= r2 {
		order(w, u, OrderApproachItem, 1, i, r2+k, 400, 0, 30000)
		return 1
	}
	w.SetMode(u, ModeAttack)
	if isAttack(w, u) {
		if !shootableItem(w.ItemClass(i)) {
			w.EndTask(u)
			return 1
		}
		// 0x544690 (dis 0x544895-0x544913): a = 0x653000 = ftol(heading_deg -
		// 0x5059B0 rel), i.e. the absolute bearing (dis 0x653023-0x653041:
		// fsubrl gives heading - (heading - bearing)); then
		// diff = round_half_away(frac(frac(a/360) - frac(heading/2π)) * 360),
		// SHOOT when diff < 2 || diff > 358, else TURN to a. The heading is
		// subtracted once (i53's "double subtraction" misread 0x653000 as the
		// relative angle). The port's RotationToItem is already the bearing
		// minus the heading (the port's TURN argument), so diff is that value
		// wrapped to 0..359 [H: the original truncates the absolute bearing,
		// the port the relative angle; they differ by < 1 degree].
		a := w.RotationToItem(u, i)
		diff := roundAway(math.Mod(float64(a), 360))
		if diff < 0 {
			diff += 360
		}
		if diff <= 1 || diff >= 359 {
			order(w, u, OrderShoot, 3, 2, i, 0, 0, 1500)
		} else {
			order(w, u, OrderTurn, 3, a, 0, 0, 0, turnTimeout)
		}
	}
	if isIdle(w, u) {
		order(w, u, OrderApproachItem, 1, i, r2+k, 400, 0, 30000)
	}
	return 1
}

// fire is 0x544C40: 40 % chance per think.
func fire(w World, u, mode, target int) int {
	if w.Rand(10) < 4 {
		order(w, u, OrderShoot, 2, mode, target, 0, 0, 1500)
	}
	return 1
}

// trebFire is 0x545D00: SHOOT 5000 ms, no roll.
func trebFire(w World, u, mode, target int) int {
	order(w, u, OrderShoot, 2, mode, target, 0, 0, 5000)
	return 1
}

// trebEngage is 0x543FD0: the "L" search runs but nothing follows; fixed
// range 1600, "E" with a 90-degree heading window, "EC" at 3200, shots
// without TURN or roll.
func trebEngage(w World, u int) int {
	w.Search(u, FilterTarget, 0) // result unused [C]
	if w.Leader(u) > 0 {
		w.Search(u, FilterLeader, 1000) // result unused [C]
	}
	if w.HasSlot(u, FilterFire) == 0 {
		return 1
	}
	tgt := w.SearchEx(u, FilterSiege, 1600, 0, 0, 0, siegeAng2)
	if tgt == 0 {
		tgt = w.SearchEx(u, FilterEnemy, 1600, 0, 0, 90, siegeAng2)
	}
	ec := w.SearchItem(u, FilterEnemySiegeTarget, 3200)
	if tgt != 0 || ec != 0 {
		w.SetMode(u, ModeAttack)
	}
	if tgt == 0 && ec == 0 {
		w.SetMode(u, ModeActive)
	}
	if isAttack(w, u) {
		if ec != 0 {
			order(w, u, OrderShoot, 2, 2, ec, 0, 0, 5000)
			return 1
		}
		if tgt != 0 {
			if !w.TerrainBlocked(u, tgt) {
				return trebFire(w, u, 1, tgt)
			}
			w.SetMode(u, ModeActive)
		}
	}
	if isIdle(w, u) {
		if w.TaskPara(u, 1) == 0 {
			if c := w.SearchItem(u, FilterEnemySiegeTarget, 4000); c > 0 {
				order(w, u, OrderApproachItem, 1, c, 800, 400, 0, 30000)
				return 1
			}
		}
		w.SetMode(u, ModeIdle)
	}
	return 1
}

// trebAttackPlace is task 1 0x545B80: "EP" at 0x4000 inside place p.
func trebAttackPlace(w World, u int) int {
	p := w.TaskPara(u, 1)
	e := w.SearchEx(u, "EP", 0x4000, 0, p, 0, siegeAng2)
	if e != 0 {
		w.SetMode(u, ModeAttack)
	} else {
		w.SetMode(u, ModeActive)
	}
	if isAttack(w, u) {
		if e != 0 {
			turn(w, u, e, 3)
			return trebFire(w, u, 1, e)
		}
		return 1
	}
	if isIdle(w, u) {
		w.SetMode(u, ModeIdle)
	}
	return 1
}

// trebRTSUnit is task 13 0x544500: acts only inside 3 * range4, never
// approaches.
func trebRTSUnit(w World, u int) int {
	t := w.TaskPara(u, 1)
	if w.InHitAction(u) || w.TargetGone(t, false) {
		w.EndTask(u)
		return 1
	}
	if int(w.Dist(u, t)) >= 3*w.Range(u, 4) {
		return 1
	}
	w.SetMode(u, ModeAttack)
	if isAttack(w, u) {
		if !w.TerrainBlocked(u, t) {
			turn(w, u, t, 4)
			return trebFire(w, u, 1, t)
		}
		w.SetMode(u, ModeActive)
	}
	return 1
}

// trebRTSItem is task 17 0x544AA0: no HP test, no approach.
func trebRTSItem(w World, u int) int {
	i := w.TaskPara(u, 1)
	if w.InHitAction(u) {
		w.EndTask(u)
		return 1
	}
	if w.ItemDist(u, i) >= 3*w.Range(u, 4) {
		return 1
	}
	w.SetMode(u, ModeAttack)
	if isAttack(w, u) {
		if !shootableItem(w.ItemClass(i)) {
			w.EndTask(u)
			return 1
		}
		turnItem(w, u, i, 4)
		order(w, u, OrderShoot, 3, 2, i, 0, 0, 1500)
	}
	return 1
}

// autobow is type 9 (0x533370): task 0 only (0x544CB0). A failed aim test
// clears the unit target (+0x2D7 = 0, the 0x6558D0 field).
func autobow(w World, u int) int {
	if w.Task(u) != TaskSpecial {
		return 1
	}
	w.SetBehaviour(u, BehaviourNearestArcher)
	e := w.SearchEx(u, FilterEnemy, 3000, 0, 0, 10, siegeAng2)
	if e != 0 {
		w.SetMode(u, ModeAttack)
	} else {
		w.SetMode(u, ModeActive)
	}
	if isAttack(w, u) && e != 0 {
		if math.Abs(float64(w.AimError(u, e))) < 10 {
			return Attack(w, AIAutobow, u, e)
		}
		w.SetTarget(u, 0)
	}
	return 1
}

// batterRam is type 10 (0x533440).
func batterRam(w World, u int) int {
	if w.Action(u) == ActionDie || w.InHitAction(u) {
		return 1
	}
	m, f := w.HasSlot(u, FilterMover), w.HasSlot(u, FilterFire)
	if m == 0 && f == 0 {
		w.Queue(u).Clear()
		return 1
	}
	switch task := w.Task(u); {
	case task == TaskRTSMoveTo || task == TaskInternal:
		if m == 0 {
			return 1
		}
		return rtsMoveTo(w, u) // 0x545EA0
	case task == TaskRTSAttackItem && f != 0:
		return ramItem(w, u)
	case task == TaskWander:
		return ramTrack(w, u)
	}
	return 1
}

// ramFace is the facing step of the ram bodies: without a pusher the ram
// only proceeds when the item lies within +-30 degrees (0x65F0F0); with one
// it turns (TURN prio 4). Returns false when the body returns.
func ramFace(w World, u, i int) bool {
	if w.HasSlot(u, FilterMover) == 0 {
		a := w.RelAngleItem(u, i)
		return a >= -30 && a <= 30
	}
	turnItem(w, u, i, 4)
	return true
}

// ramItem is task 17 0x5450B0 (gate / wall ramming).
func ramItem(w World, u int) int {
	i := w.TaskPara(u, 1)
	if w.TargetGone(i, true) {
		w.EndTask(u)
		return 1
	}
	w.SetMode(u, ModeIdle)
	hp, lim := 999, 0
	switch w.ItemClass(i) {
	case 1:
		if w.GateState(i) != 0 {
			return 1 // gate open
		}
		hp, lim = w.ItemHP(i), 300
	case 4:
		hp, lim = w.ItemHP(i), 400
	}
	if hp < 1 {
		w.EndTask(u)
		return 1
	}
	if w.ItemDist(u, i) < lim {
		if !ramFace(w, u, i) {
			return 1
		}
		w.SetMode(u, ModeAttack)
		return attackRam(w, u)
	}
	if w.HasSlot(u, FilterMover) != 0 {
		w.SetMode(u, ModeActive)
		order(w, u, OrderApproachItem, 1, i, 100, 100, 0, 30000)
	}
	return 1
}

// ramTrack is task 101 0x544E50: follow track p1 (MOVE_ON_TRACK) until gate
// g = task_para(3) is closed and within 300, then ram it.
func ramTrack(w World, u int) int {
	g := w.TaskPara(u, 3)
	w.SetMode(u, ModeIdle)
	move := func() int {
		w.SetMode(u, ModeActive)
		order(w, u, OrderMoveOnTrack, 1, w.TaskPara(u, 1), w.TaskPara(u, 2), 0, 0, 30000)
		return 1
	}
	if w.ItemClass(g) != 1 || w.GateState(g) != 0 {
		return move()
	}
	if w.ItemDist(u, g) > 299 {
		if w.HasSlot(u, FilterMover) == 0 {
			return 1
		}
		return move()
	}
	if !ramFace(w, u, g) {
		return 1
	}
	w.SetMode(u, ModeAttack)
	return attackRam(w, u)
}

// attackRam is 0x545380.
func attackRam(w World, u int) int {
	if w.HasSlot(u, FilterFire) != 0 && w.Rand(10) < 5 {
		combo(w, u, ComboA, 2, 0, comboTimeoutMs)
	}
	return 1
}
