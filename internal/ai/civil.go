package ai

import "math"

// pushOut moves v 'by' further from zero (positive +by, negative -by); zero
// stays zero (i60 4.3, 0x4216D0 sibling check).
func pushOut(v, by int) int {
	switch {
	case v < 0:
		return v - by
	case v > 0:
		return v + by
	}
	return 0
}

func wander(w World, u, push, timeout int) {
	dx := pushOut(w.Rand(200)-100, push)
	dy := pushOut(w.Rand(200)-100, push)
	dz := pushOut(w.Rand(200)-100, push)
	order(w, u, OrderMoveToRelative, -1, dx, dy, dz, 0, timeout)
}

// citizen is 0x533810 (type 13).
func citizen(w World, u int) int {
	w.SetState(u, "DEFAULT")
	switch w.Task(u) {
	case TaskSpecial:
		citizenIdle(w, u)
	case TaskFollowUnit:
		followUnit(w, u, 20000)
	case TaskApproachPlace:
		approachPlace(w, u)
	case TaskWander:
		citizenWander(w, u)
	}
	return 1
}

func citizenIdle(w World, u int) {
	e := w.Search(u, FilterEnemy, 600)
	if e != 0 {
		ux, uy, _ := w.Pos(u)
		ex, ey, _ := w.Pos(e)
		// [C i14 Q8.7] num = self.y-enemy.y, den = self.x-enemy.x, atan (not
		// atan2, so cos >= 0); p1 = sin*r, p2 = cos*r (0x7B2404 sin, 0x7B24B4 cos).
		// The subtraction runs in x87 precision (i34 1.3).
		ang := math.Atan((float64(uy) - float64(ey)) / (float64(ux) - float64(ex)))
		// 0x545647 draws the third parameter first, then the planar magnitude [C i17 Q4.17].
		dz := pushOut(w.Rand(400)-400, 100)
		r := w.Rand(400)
		dx := ftol(math.Sin(ang) * float64(r))
		dy := ftol(math.Cos(ang) * float64(r))
		q := w.Queue(u)
		q.Clear()
		if w.Rand(5) <= 3 {
			order(w, u, OrderMoveToRelative, -1, dx, dy, dz, 0, 2000)
		} else {
			order(w, u, OrderSpecialMovement, 20, 1, 0, 1, 0, 2000)
		}
		return
	}
	if w.Rand(100) >= 90 {
		dx := pushOut(w.Rand(200)-100, 80)
		dy := pushOut(w.Rand(200)-100, 80)
		dz := pushOut(w.Rand(200)-100, 80)
		order(w, u, OrderMoveToRelative, -1, dx, dy, dz, 0, 5000)
	}
}

// followUnit (p2 = angle offset in degrees from the followed unit's heading, p3 = 200 radius) is 0x545900 (citizen) / 0x545430 (cart, timeout 5000) [C i38
// 2.4]: the "T" search runs in both cases; far from the followed unit
// (d >= 401) the order is priority 5 and the target is cleared, near it the
// order is priority -1 and only when there is no target.
func followUnit(w World, u, timeout int) {
	p1, p2 := w.TaskPara(u, 1), w.TaskPara(u, 2)
	if p2 == 0 {
		p2 = 180
	}
	d := w.Dist(u, p1)
	t := w.Search(u, FilterTarget, 0)
	if d < 401 {
		if t == 0 {
			order(w, u, OrderFollowUnit, -1, p1, p2, 200, 0, timeout)
		}
		return
	}
	order(w, u, OrderFollowUnit, 5, p1, p2, 200, 0, timeout)
	w.SetTarget(u, 0)
}

// citizenWander is 0x545A60 (task 101): no test on p3; with p3 == 0 both
// offsets are 0 and the unit goes to (p1, p2) [C i38 2.4].
func citizenWander(w World, u int) {
	if w.Rand(100) < 90 {
		return
	}
	p1, p2, p3 := w.TaskPara(u, 1), w.TaskPara(u, 2), w.TaskPara(u, 3)
	r1, r2 := w.Rand(2*p3), w.Rand(2*p3)
	order(w, u, OrderMoveToTarget, -1, p1+(r1-p3), p2+(r2-p3), 0, 0, 30000)
}

// cart is 0x5336E0 (type 12).
func cart(w World, u int) int {
	if !w.CanProcessInCutScene(u) && w.CutSceneActive() {
		return 1
	}
	switch w.Task(u) {
	case TaskFollowUnit:
		followUnit(w, u, 5000)
	case TaskApproachPlace:
		approachPlace(w, u)
	case TaskRTSMoveTo:
		rtsMoveTo(w, u)
	}
	return 1
}

// campHorse is 0x5335E0 (type 11): rears away when an enemy is close.
func campHorse(w World, u int) int {
	if w.Action(u) != ActionDie && !w.InHitAction(u) && w.Search(u, FilterEnemy, 100) != 0 && w.Rand(100) > 70 {
		order(w, u, OrderSpecialMovement, 7, 2, 0, 1, 0, 10000)
	}
	return 1
}

// pig is 0x533B10 (type 15).
func pig(w World, u int) int {
	if w.InHitAction(u) {
		w.SetState(u, "CAMP")
		wander(w, u, 50, 5000)
		return 1
	}
	if e := w.Search(u, FilterEnemy, 100); e != 0 && w.Rand(100) >= 81 {
		w.SetState(u, "CAMP")
		wander(w, u, 50, 5000)
		return 1
	}
	if f := w.Search(u, FilterFire, 100); f != 0 && w.Rand(100) >= 96 {
		w.SetState(u, "CAMP")
		wander(w, u, 50, 5000)
		return 1
	}
	if w.Rand(100) >= 80 {
		wander(w, u, 50, 5000)
	}
	return 1
}

// shared task handlers (all families).

// retreat is 0x545D50 (task 11) [C i31 3]: APPROACH_PLACE prio 99 with the
// team flag set; at the place or with p3 < 1 the unit's effects are reset
// the unit is killed with set_unit_dead (0x656410: HP 0, 10 s corpse fade, no
// collision or shadow, deleted by 0x51E280; no death clip or script event
// [C i59 Q2]), stops (0x657610), the task ends (0x652370) and
// 0x6619D0(u, 11, 99, 0, 0, 0, 0) gives RETREAT again with place 0 and p3 0
// (0x545D50, i50). The re-given task never runs: dead units do not think.
func retreat(w World, u int) int {
	p1, p3 := w.TaskPara(u, 1), w.TaskPara(u, 3)
	teamOrder(w, u, OrderApproachPlace, 99, p1, 30000)
	if w.PlaceReached(p1, u) || p3 < 1 {
		w.SetUnitDead(u)
		w.StopUnit(u)
		w.EndTask(u)
		w.GiveTask(u, TaskRetreat, 99, 0, 0, 0, 0)
	}
	return 1
}

// approachPlace is 0x546050 (task 14) [C i31 3]: timeout 3000 ms, team flag
// from task parameter 2.
func approachPlace(w World, u int) int {
	issueN(w, u, OrderApproachPlace, 1, w.TaskPara(u, 2) != 0, []int{w.TaskPara(u, 1), 3000})
	return 1
}

// rtsMoveTo is 0x545EA0 (task 12) [C i31 3, i34 1.8]: done when
// abs(trunc(p3 - z)) <= 30 and the planar distance is within the radius.
func rtsMoveTo(w World, u int) int {
	if w.InHitAction(u) {
		w.EndTask(u)
		return 1
	}
	x, y, z := w.TaskPara(u, 1), w.TaskPara(u, 2), w.TaskPara(u, 3)
	order(w, u, OrderMoveToTarget, 99, x, y, z, 0, 20000)
	rad := ReachDT
	if w.BigReach(u) || w.Class(u) == 8 {
		rad *= 5
	}
	px, py, pz := w.Pos(u)
	dz := int(float32(z) - pz)
	if dz < 0 {
		dz = -dz
	}
	dx, dy := float32(x)-px, float32(y)-py
	r := float32(rad)
	if dz <= 30 && dy*dy+dx*dx <= r*r {
		w.EndTask(u)
	}
	return 1
}

// rtsAttack is RTS_ATTACK_UNIT (13, 0x535870) / RTS_ATTACK_ITEM (17, 0x535A20).
func rtsAttack(w World, aiID, u, task int) int {
	if task == TaskRTSAttackItem {
		return rtsAttackItem(w, aiID, u)
	}
	t := w.TaskPara(u, 1)
	if w.InHitAction(u) || w.TargetGone(t, false) {
		w.EndTask(u)
		return 1
	}
	if w.Dist(u, t) >= 200 {
		order(w, u, OrderApproachEnemy, 1, t, 100, 100, 0, 30000)
		return 1
	}
	w.SetMode(u, ModeAttack)
	turn(w, u, t, 4)
	return Attack(w, aiID, u, t)
}

// isBoxItem is 0x65B6A0: the item exists (0x425D50) and its class +0x4E is
// 10 (BOX).
func isBoxItem(w World, i int) bool { return !w.TargetGone(i, true) && w.ItemClass(i) == 10 }

// rtsAttackItem is RTS_ATTACK_ITEM of the melee types: 0x535A20 (type 1),
// 0x538140 (type 2) and 0x53A9D0 (type 3) end the task on a hit action
// (0x6512D0) or unless the item is an existing BOX (0x65B6A0, 0x425D50);
// 0x53C960 (type 4) and 0x53F4C0 (type 5) skip that test. Then all five:
// ItemDist (0x653060) > 149 -> APPROACH_ITEM(13) prio 1 (item, 100, 50)
// 30000 ms; else mode ATTACK (0x6515D0) and, in ATTACK (0x651590), end the
// task unless the item is a BOX, else TURN(10) prio 4 to the item (0x653000)
// and the type's attack 0x546970 (0x535C20, 0x538340, 0x53ABD0, 0x53CB10,
// 0x53F670); not in ATTACK, a mode > ATTACK (0x651550) re-posts the approach.
func rtsAttackItem(w World, aiID, u int) int {
	i := w.TaskPara(u, 1)
	if w.InHitAction(u) {
		w.EndTask(u)
		return 1
	}
	if aiID <= AISpecialGeneral && !isBoxItem(w, i) {
		w.EndTask(u)
		return 1
	}
	if w.ItemDist(u, i) > 149 {
		order(w, u, OrderApproachItem, 1, i, 100, 50, 0, 30000)
		return 1
	}
	w.SetMode(u, ModeAttack)
	if isAttack(w, u) {
		if !isBoxItem(w, i) {
			w.EndTask(u)
			return 1
		}
		turnItem(w, u, i, 4)
		return Attack(w, aiID, u, i)
	}
	if isIdle(w, u) {
		order(w, u, OrderApproachItem, 1, i, 100, 50, 0, 30000)
	}
	return 1
}

// ftol is __ftol: truncation toward zero, 0x80000000 (MinInt32) for NaN or
// out-of-range values (same enemy position gives atan(0/0) = NaN, i34 1.3).
// Go's int(NaN) is platform dependent.
func ftol(v float64) int {
	if math.IsNaN(v) || v >= 2147483648 || v < -2147483648 {
		return math.MinInt32
	}
	return int(v)
}
