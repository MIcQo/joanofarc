package ai

import "math"

// pushOut moves v 'by' further from zero (positive +by, negative -by; zero is
// treated as positive). TODO(ghidra h3): behaviour at exactly 0 unconfirmed.
func pushOut(v, by int) int {
	if v < 0 {
		return v - by
	}
	return v + by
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
		ang := math.Atan(float64(uy-ey) / float64(ux-ex))
		// 0x545647 draws the third parameter first, then the planar magnitude [C i17 Q4.17].
		dz := pushOut(w.Rand(400)-400, 100)
		r := w.Rand(400)
		dx := int(math.Sin(ang) * float64(r))
		dy := int(math.Cos(ang) * float64(r))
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

// followUnit is 0x545900 (citizen) / 0x545430 (cart, timeout 5000).
func followUnit(w World, u, timeout int) {
	p1, p2 := w.TaskPara(u, 1), w.TaskPara(u, 2)
	if p2 == 0 {
		p2 = 180
	}
	if w.Dist(u, p1) >= 401 {
		return
	}
	if w.Search(u, FilterTarget, 0) == 0 {
		order(w, u, OrderFollowUnit, -1, p1, p2, 200, 0, timeout)
	} else {
		order(w, u, OrderFollowUnit, 5, p1, p2, 200, 0, timeout)
		w.SetTarget(u, 0)
	}
}

func citizenWander(w World, u int) {
	if w.Rand(100) < 90 {
		return
	}
	p1, p2, p3 := w.TaskPara(u, 1), w.TaskPara(u, 2), w.TaskPara(u, 3)
	if p3 < 1 {
		return
	}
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

func retreat(w World, u int) int {
	p1, p3 := w.TaskPara(u, 1), w.TaskPara(u, 3)
	order(w, u, OrderApproachPlace, 99, p1, 30000)
	if w.PlaceReached(p1, u) || p3 < 1 {
		w.EndTask(u)
		// IDLE is executed at once, not queued, no timeout (0x6619D0 -> 0x4E4520 + 0x527FB0 [C i14 Q8]):
		// the queue empties so the unit thinks again next tick [H].
		w.Queue(u).Clear()
	}
	return 1
}

func approachPlace(w World, u int) int {
	order(w, u, OrderApproachPlace, 1, w.TaskPara(u, 1), 30000)
	return 1
}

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
	dx, dy, dz := float64(px)-float64(x), float64(py)-float64(y), float64(pz)-float64(z)
	// TODO(ghidra g5 0x545EA0): an extra abs(radius)<31 gate is mangled; omitted.
	if dx*dx+dy*dy+dz*dz <= float64(rad*rad) {
		w.EndTask(u)
	}
	return 1
}

// rtsAttack is RTS_ATTACK_UNIT (13, 0x535870) / RTS_ATTACK_ITEM (17, 0x535A20).
func rtsAttack(w World, aiID, u, task int) int {
	item := task == TaskRTSAttackItem
	t := w.TaskPara(u, 1)
	if w.InHitAction(u) || w.TargetGone(t, item) {
		w.EndTask(u)
		return 1
	}
	d := w.Dist(u, t)
	far := d >= 200
	if item {
		far = d > 149
	}
	if far {
		if item {
			order(w, u, OrderApproachItem, 1, t, 100, 50, 0, 30000)
		} else {
			order(w, u, OrderApproachEnemy, 1, t, 100, 100, 0, 30000)
		}
		return 1
	}
	w.SetMode(u, ModeAttack)
	turn(w, u, t, 4)
	return Attack(w, aiID, u, t)
}
