package ai

import "math"

// Type 2 (HUMAN_LIGHT_GENERAL) task switch 0x5322C0 and bodies [C i31 3,
// i40 1.1]. None of the bodies has the leader preamble and type 2 never
// blocks.

// type2Task routes a task of a type-2 unit (after the dispatcher's hit test).
func type2Task(w World, u, task int) int {
	switch task {
	case TaskSpecial, TaskRecruitTroop, TaskHelpTroop:
		return t2Body(w, u, t2Engage(w, u)) // 0x536390
	case TaskAttackPlace:
		return t2Body(w, u, t2Cfg{filter: FilterEnemy, block2: true, e2FromLeader: 1, tail: t2TailPlace}) // 0x536A40
	case TaskDefendPlace: // 0x5370D0
		// 0x6547A0(place) is called first; its result is unused (no-op) [C i59 Q1].
		return t2Body(w, u, t2Cfg{filter: "EP", place: w.TaskPara(u, 1), turnPrio: 4, block2: true,
			e2FromLeader: 1, e2Team: true, gateT: true, tail: t2TailPlace})
	case TaskFollowUnit, TaskDefendUnit:
		return t2Follow(w, u) // 0x5377B0
	case TaskRetreat:
		return retreat(w, u) // 0x545D50
	case TaskRTSMoveTo:
		return rtsMoveTo(w, u) // 0x545EA0
	case TaskRTSAttackUnit, TaskRTSAttackItem:
		return rtsAttack(w, AIHumanLightGeneral, u, task) // 0x537F90 / 0x538140
	case TaskApproachPlace:
		return approachPlace(w, u) // 0x546050
	case TaskInternal:
		return t2Body(w, u, t2Cfg{filter: FilterEnemy, tail: t2TailMove}) // 0x538730
	}
	return 1 // 2, 5, 7, 8, 9, 15, 16, >= 20 (SPECIALn included)
}

type t2Tail int

const (
	_           t2Tail = iota // t2TailNone
	t2TailPlace               // mode IDLE + APPROACH_PLACE(place or p1) prio 0 team 1
	t2TailIdle                // mode IDLE
	t2TailMove                // MOVE_TO_TARGET(p1,p2,p3) prio 0, end task inside 201
)

// t2Cfg selects the differences between the type-2 bodies.
type t2Cfg struct {
	filter   string
	place    int
	turnPrio int // TURN priority of the attack arm (3, task 6: 4)
	halfA    bool
	// block2 runs the range2 / target block; e2FromLeader is its search's
	// fromLeader, e2Team the team flag of its approach, gateT the task-6
	// "T inside the place" test, appr the approach distance (60, follow 70).
	block2       bool
	e2FromLeader int
	e2Team       bool
	gateT        bool
	appr         int
	tail         t2Tail
}

// t2Engage is the 0x536390 configuration (tasks 0, 3, 4): range1 halved and
// no second block when p1 != 0, no tail.
func t2Engage(w World, u int) t2Cfg {
	p1 := w.TaskPara(u, 1)
	return t2Cfg{filter: FilterEnemy, halfA: p1 != 0, block2: p1 == 0, e2FromLeader: 1}
}

// t2Head is the common head H: target T, enemy e at 150 (ATTACK) else ACTIVE
// with e at 200 and rand(50) == 0 -> ATTACK. rand(50) is drawn whether or not
// e was found.
func t2Head(w World, u int, c t2Cfg) (t, e int) {
	t = w.Search(u, FilterTarget, 0)
	e = w.SearchEx(u, c.filter, 150, 0, c.place, 0, 0)
	if e == 0 {
		w.SetMode(u, ModeActive)
		e = w.SearchEx(u, c.filter, 200, 0, c.place, 0, 0)
		if r := w.Rand(50); e != 0 && r == 0 {
			w.SetMode(u, ModeAttack)
		}
	} else {
		w.SetMode(u, ModeAttack)
	}
	return t, e
}

// t2Circle is the circling block C: a is the nearest in range1 (fromLeader
// 1), n the nearest in range1/2 used only for the class test; the orders aim
// at a. Returns whether an order was issued.
func t2Circle(w World, u int, c t2Cfg) bool {
	w.SetBehaviour(u, BehaviourNearestHigh)
	r1 := w.Range(u, 1)
	ra := r1
	if c.halfA {
		ra = r1 / 2
	}
	a := w.SearchEx(u, c.filter, ra, 1, c.place, 0, 0)
	n := w.SearchEx(u, c.filter, r1/2, 0, c.place, 0, 0)
	if n > 0 && nonRangedClass(w.Class(n)) {
		switch k := w.Rand(10); {
		case k < 1:
			approach(w, u, a, 60, 60, 1, false)
		case k < 5:
			turn(w, u, a, 1)
			shift(w, u, 1, 1, shiftTimeoutMs)
		case k < 9:
			turn(w, u, a, 1)
			shift(w, u, 2, 1, shiftTimeoutMs)
		default:
			turn(w, u, a, 1)
			shift(w, u, 3, 1, shiftTimeoutMs)
		}
		return true
	}
	if a > 0 {
		approach(w, u, a, 60, 60, 1, false)
		return true
	}
	return false
}

// t2Block2 is the range2 / target block. Returns whether an order was issued.
func t2Block2(w World, u, t int, c t2Cfg) bool {
	w.SetBehaviour(u, BehaviourNearestHigh)
	ang1 := 0
	if t == 0 {
		ang1 = 135
	}
	appr := c.appr
	if appr == 0 {
		appr = 60
	}
	if e2 := w.SearchEx(u, c.filter, w.Range(u, 2), c.e2FromLeader, c.place, ang1, 0); e2 > 0 {
		approach(w, u, e2, appr, appr, 1, c.e2Team)
		return true
	}
	if t != 0 && (!c.gateT || w.PlaceReached(c.place, t)) && w.Dist(u, t) <= float32(w.Range(u, 3)) {
		approach(w, u, t, appr, appr, 1, true)
		return true
	}
	return false
}

// t2Body runs H, the attack arm and the ACTIVE arm of a type-2 body.
func t2Body(w World, u int, c t2Cfg) int {
	if c.turnPrio == 0 {
		c.turnPrio = 3
	}
	t, e := t2Head(w, u, c)
	if isAttack(w, u) {
		// task 6 calls 0x6547E0(place, 0) here: no-op, the only reader of place +0x1D2 is the discarded 0x6547A0 [C i59 Q1].
		if e == 0 {
			return 1
		}
		turn(w, u, e, c.turnPrio)
		return attackLG(w, u)
	}
	if w.Mode(u) != ModeActive {
		return 1
	}
	if t2Circle(w, u, c) {
		return 1
	}
	if c.block2 && t2Block2(w, u, t, c) {
		return 1
	}
	return t2Finish(w, u, c)
}

func t2Finish(w World, u int, c t2Cfg) int {
	switch c.tail {
	case t2TailPlace:
		w.SetMode(u, ModeIdle)
		place := c.place
		if place == 0 {
			place = w.TaskPara(u, 1)
		}
		teamOrder(w, u, OrderApproachPlace, 0, place, 30000)
	case t2TailIdle:
		w.SetMode(u, ModeIdle)
	case t2TailMove:
		x, y, z := w.TaskPara(u, 1), w.TaskPara(u, 2), w.TaskPara(u, 3)
		order(w, u, OrderMoveToTarget, 0, x, y, z, 0, 30000)
		// 0x65B800: 3-D distance to the point, truncated.
		px, py, pz := w.Pos(u)
		dx, dy, dz := float64(px)-float64(x), float64(py)-float64(y), float64(pz)-float64(z)
		if int(math.Sqrt(dx*dx+dy*dy+dz*dz)) < 201 {
			w.EndTask(u)
		}
		w.SetMode(u, ModeIdle)
	}
	return 1
}

// t2Follow is FOLLOW_UNIT 0x5377B0 (tasks 10, 18).
func t2Follow(w World, u int) int {
	f, fa := w.TaskPara(u, 1), w.TaskPara(u, 2)
	if fa == 0 {
		fa = 180
	}
	d := 0
	if f != 0 { // no dead test (i60 Q2 3)
		ux, uy, _ := w.Pos(u)
		fx, fy, _ := w.Pos(f)
		dx, dy := float64(ux-fx), float64(uy-fy)
		d = int(math.Sqrt(dx*dx + dy*dy)) // planar
	}
	if r := w.FollowRadius(f); d > r+200 {
		teamOrder(w, u, OrderFollowUnit, 0, f, fa, r, 0, 5000)
		w.SetTarget(u, 0) // 0x6558D0(u, 0)
		return 1
	}
	c := t2Cfg{filter: FilterEnemy, e2Team: true, appr: 70, tail: t2TailIdle}
	t, e := t2Head(w, u, c)
	if isAttack(w, u) {
		if e == 0 {
			return 1
		}
		turn(w, u, e, 3)
		return attackLG(w, u)
	}
	if w.Mode(u) != ModeActive {
		return 1
	}
	fT := 0
	if f != 0 {
		fT = w.Search(f, FilterTarget, 0) // the followed unit's target
	}
	if t2Circle(w, u, c) {
		return 1
	}
	if fT != 0 && t2Block2(w, u, t, c) {
		return 1
	}
	return t2Finish(w, u, c)
}

// attackLG is 0x538340, the type-2 slot of the attack dispatcher 0x546970.
func attackLG(w World, u int) int {
	r := w.Rand(100)
	canDown := w.CanDownAttack(u)
	near := canDown && w.DownedEnemyNear(u)
	if r < 60 && canDown && near {
		order(w, u, OrderDownAttack, 2, 0, 0, 0, 0, 1500)
		return 1
	}
	if r < w.AtkChance(u) {
		reseed(w, u)
		k := w.Rand(14)
		var s string
		var n int
		switch {
		case k < 3:
			s, n = ComboA, 1
		case k < 5:
			s, n = ComboAA, 2
		case k < 6:
			s, n = ComboAAA, 3
		case k < 13:
			s, n = ComboAAB, 4
		default:
			if w.CanEnergyAttack(u) {
				order(w, u, OrderEnergyAttack, 2, 0, 0, 0, 0, 1500) // no SHIFT afterwards
			}
			return 1
		}
		combo(w, u, s, 2, n, comboTimeoutMs)
		if w.Rand(100) < 90 {
			shift(w, u, 3, 1, shiftTimeoutMs)
		}
	} else if r >= 90 {
		shift(w, u, w.Rand(3)+1, 2, shiftTimeoutMs)
	}
	return 1
}
