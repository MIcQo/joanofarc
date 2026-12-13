package ai

import (
	"math"
	"strings"
)

// Archer task handlers of types 6 (ARCHER) and 7 (ARCHER_GENERAL), one per
// row of i34 1.1 [C]. Every "E" search passes ang2 = 65 (0x41, elevation
// limit); "EGC" / "EK" are item searches (0x6519D0).

const archerAng2 = 0x41

// shoot is 0x541270 / 0x5432A0: rand(10) < atkChance -> reseed + SHOOT order.
func shoot(w World, u, mode, target int) int {
	if w.Rand(10) < w.AtkChance(u) {
		reseed(w, u)
		order(w, u, OrderShoot, 2, mode, target, 0, 0, 1500)
	}
	return 1
}

// turnItem is TURN(prio, 0x653000(u, item)).
func turnItem(w World, u, item, prio int) {
	order(w, u, OrderTurn, prio, w.RotationToItem(u, item), 0, 0, 0, turnTimeout)
}

// structureShooter: only ENGLISH_EX_ARCHER (type 6) and
// ENGLISH_EX_ARCHER_CAPTAIN (type 7) search gates/structures (the string
// compare returns 0 on equal, so all others skip it).
func structureShooter(w World, aiID, u int) bool {
	if aiID == AIArcher {
		return strings.EqualFold(w.TypeName(u), "ENGLISH_EX_ARCHER")
	}
	return isCaptain(w, u)
}

func isCaptain(w World, u int) bool {
	return strings.EqualFold(w.TypeName(u), "ENGLISH_EX_ARCHER_CAPTAIN")
}

// structSearch is SS: search2("EGC", r, 0), then search2("EK", r, 0).
func structSearch(w World, u, r int) int {
	if s := w.SearchItem(u, FilterEnemyGate, r); s != 0 {
		return s
	}
	return w.SearchItem(u, FilterEnemyStruct, r)
}

// appr is APPR(t, team) = ORDER(u, 12, 1, team, t, range2-400, 400, 0, 30000).
func appr(w World, u, t int, team bool) {
	issueN(w, u, OrderApproachEnemy, 1, team, []int{t, w.Range(u, 2) - 400, 400, 0, 30000})
}

// withinRange3 is dist(u, t) <= range3 with 0x653150's truncated distance.
func withinRange3(w World, u, t int) bool {
	return int(w.Dist(u, t)) <= w.Range(u, 3)
}

// archerTask runs one archer task row. Route addresses come from RouteTask.
func archerTask(w World, aiID, u, task int, addr uint32) int {
	switch addr {
	case 0x540070:
		return archerEngage(w, aiID, u, true) // type 6 tasks 0, 1, 9, 18, other; 10 with a leader
	case 0x541600:
		return archerEngage(w, aiID, u, false)
	case 0x5420A0:
		return archerAttackPlace7(w, u)
	case 0x540640, 0x541B10:
		return archerDefendPlace(w, aiID, u)
	case 0x540C10, 0x5425D0:
		return archerTower(w, aiID, u)
	case 0x542820:
		return archerFollow(w, u)
	case 0x540E80, 0x542E60:
		return archerRTSUnit(w, u)
	case 0x5410B0, 0x543090:
		return archerRTSItem(w, aiID, u)
	case 0x541300, 0x543330:
		return archerInternal(w, u)
	}
	return 1
}

// archerHead is the shared search / approach / shot part of the engage
// bodies: e at range2, nr at range1 (both with filter f and place p), the
// structure search when the unit type has one (range sr), the nr approach,
// the ATTACK / ACTIVE modes and the attack arm. placeAttack marks the
// DEFEND_PLACE call 0x6547E0(p, 0) before the shots (no-op, no gameplay reader [C i59 Q1]).
// Returns done when the handler returned.
func archerHead(w World, aiID, u int, f string, p int, ss bool, sr int, captain bool) (done bool) {
	r1, r2 := w.Range(u, 1), w.Range(u, 2)
	e := w.SearchEx(u, f, r2, 0, p, 0, archerAng2)
	nr := w.SearchEx(u, f, r1, 0, p, 0, archerAng2)
	s := 0
	if ss && ((captain && isCaptain(w, u)) || (!captain && structureShooter(w, aiID, u))) {
		s = structSearch(w, u, sr)
	}
	if nr != 0 {
		order(w, u, OrderApproachEnemy, 1, nr, r1, 400, 0, 30000)
		return true
	}
	if e != 0 || s != 0 {
		w.SetMode(u, ModeAttack)
	}
	if e == 0 && s == 0 {
		w.SetMode(u, ModeActive)
	}
	if isAttack(w, u) {
		if e != 0 {
			if !w.TerrainBlocked(u, e) {
				turn(w, u, e, 3)
				shoot(w, u, 1, e)
				return true
			}
			w.SetMode(u, ModeActive)
		}
		if s != 0 {
			turnItem(w, u, s, 3)
			shoot(w, u, 2, s)
			return true
		}
	}
	return false
}

// archerEngage is 0x540070 (type 6, leader block) / 0x541600 (type 7, none).
func archerEngage(w World, aiID, u int, leaderBlock bool) int {
	t := w.Search(u, FilterTarget, 0)
	if leaderBlock && memberLeader(w, u) > 0 {
		if w.Search(u, FilterLeader, 1000) == 0 {
			teamOrder(w, u, OrderFollowFormation, 2, 0, 0, 0, 0, 10000)
			w.SetTarget(u, 0)
			return 1
		}
		if t == 0 {
			teamOrder(w, u, OrderFollowFormation, -2, 0, 0, 0, 0, 10000)
		}
	}
	if archerHead(w, aiID, u, FilterEnemy, 0, true, w.Range(u, 2), false) {
		return 1
	}
	if isIdle(w, u) {
		if w.TaskPara(u, 1) == 0 {
			if e2 := w.SearchEx(u, FilterEnemy, w.Range(u, 2), 1, 0, 0, archerAng2); e2 > 0 {
				appr(w, u, e2, false)
				return 1
			}
			if t != 0 && withinRange3(w, u, t) {
				appr(w, u, t, true)
				return 1
			}
		}
		w.SetMode(u, ModeIdle)
	}
	return 1
}

// archerAttackPlace7 is 0x5420A0 (type 7 ATTACK_PLACE): place p only reaches
// the searches (no effect with "E"); no leader block; the idle tail issues
// APPROACH_PLACE and leaves the mode alone.
func archerAttackPlace7(w World, u int) int {
	t := w.Search(u, FilterTarget, 0)
	p := w.TaskPara(u, 1)
	if archerHead(w, AIArcherGeneral, u, FilterEnemy, p, true, w.Range(u, 2), false) {
		return 1
	}
	if isIdle(w, u) {
		if e2 := w.SearchEx(u, FilterEnemy, w.Range(u, 2), 0, 0, 0, archerAng2); e2 > 0 {
			appr(w, u, e2, false)
			return 1
		}
		if t != 0 && withinRange3(w, u, t) {
			appr(w, u, t, true)
			return 1
		}
		teamOrder(w, u, OrderApproachPlace, 0, p, 0, 0, 0, 30000)
	}
	return 1
}

// archerDefendPlace is 0x540640 (type 6) / 0x541B10 (type 7): filter "EP"
// with place p = task_para(1). 0x6547A0(p) runs first, result unused.
func archerDefendPlace(w World, aiID, u int) int {
	p := w.TaskPara(u, 1)
	t := w.Search(u, FilterTarget, 0)
	if aiID == AIArcher && memberLeader(w, u) > 0 {
		w.Search(u, FilterLeader, 1000) // result discarded [C]
		if t == 0 {
			teamOrder(w, u, OrderFollowFormation, -2, 0, 0, 0, 0, 10000)
		}
	}
	// On ATTACK the original writes place +0x1D2 = 0.0 (0x6547E0(p, 0)) before
	// the shots; no gameplay reader of that field, so a no-op [C i59 Q1].
	if archerHead(w, aiID, u, "EP", p, true, w.Range(u, 2), false) {
		return 1
	}
	if isIdle(w, u) {
		e2 := w.SearchEx(u, "EP", w.Range(u, 2), 1, p, 0, archerAng2)
		if e2 > 0 {
			appr(w, u, e2, false)
			return 1
		}
		if t != 0 && w.PlaceReached(p, t) && withinRange3(w, u, t) {
			appr(w, u, t, true)
			return 1
		}
		w.SetMode(u, ModeIdle)
		if aiID == AIArcherGeneral && e2 == 0 {
			teamOrder(w, u, OrderApproachPlace, 0, p, 0, 0, 0, 30000)
		}
	}
	return 1
}

// archerTower is TOWER_ATTACK 0x540C10 (type 6) / 0x5425D0 (type 7): range
// r = task_para(1); unit and structure are both shot in one think; no
// approach and no idle branch.
func archerTower(w World, aiID, u int) int {
	r := w.TaskPara(u, 1)
	w.SetBehaviour(u, BehaviourNearestArcher)
	e := w.SearchEx(u, FilterEnemy, r, 0, 0, 0, archerAng2)
	s := 0
	if structureShooter(w, aiID, u) {
		sr := r // type 7
		if aiID == AIArcher {
			sr = w.Range(u, 2)
		}
		s = structSearch(w, u, sr)
	}
	if e != 0 || s != 0 {
		w.SetMode(u, ModeAttack)
	}
	if e == 0 && s == 0 {
		w.SetMode(u, ModeActive)
	}
	if isAttack(w, u) {
		if e != 0 && !w.TerrainBlocked(u, e) {
			turn(w, u, e, 3)
			shoot(w, u, 1, e)
		}
		if s != 0 {
			turnItem(w, u, s, 3)
			shoot(w, u, 2, s)
		}
	}
	return 1
}

// archerFollow is FOLLOW_UNIT 0x542820 (type 7; type 6 without a leader):
// planar d to f = task_para(1) beyond FollowRadius + 150 -> FOLLOW_UNIT prio
// -1, team 0, 5000 ms and clear target; else the engage body with the
// captain structure test and the leader-centred idle re-search.
func archerFollow(w World, u int) int {
	f, fd := w.TaskPara(u, 1), w.TaskPara(u, 2)
	if fd == 0 {
		fd = 180
	}
	d := 0
	if f != 0 && !w.Dead(f) {
		ux, uy, _ := w.Pos(u)
		fx, fy, _ := w.Pos(f)
		dx, dy := float64(ux-fx), float64(uy-fy)
		d = int(math.Sqrt(dx*dx + dy*dy))
	}
	if r := w.FollowRadius(f); d > r+150 {
		order(w, u, OrderFollowUnit, -1, f, fd, r, 0, 5000)
		w.SetTarget(u, 0)
		return 1
	}
	t := w.Search(u, FilterTarget, 0)
	if archerHead(w, AIArcherGeneral, u, FilterEnemy, 0, true, w.Range(u, 2), true) {
		return 1
	}
	if isIdle(w, u) {
		if e2 := w.SearchEx(u, FilterEnemy, w.Range(u, 2), 1, 0, 0, archerAng2); e2 > 0 {
			appr(w, u, e2, false)
			return 1
		}
		if t != 0 && withinRange3(w, u, t) {
			appr(w, u, t, true)
			return 1
		}
		w.SetMode(u, ModeIdle)
	}
	return 1
}

// archerRTSUnit is RTS_ATTACK_UNIT 0x540E80 / 0x542E60.
func archerRTSUnit(w World, u int) int {
	t := w.TaskPara(u, 1)
	if w.InHitAction(u) || w.TargetGone(t, false) {
		w.EndTask(u)
		return 1
	}
	if int(w.Dist(u, t)) >= w.Range(u, 2) {
		appr(w, u, t, false)
		return 1
	}
	w.SetMode(u, ModeAttack)
	if isAttack(w, u) {
		if !w.TerrainBlocked(u, t) {
			turn(w, u, t, 4)
			shoot(w, u, 1, t)
		} else {
			w.SetMode(u, ModeActive)
		}
	}
	if isIdle(w, u) {
		appr(w, u, t, false)
	}
	return 1
}

// archerRTSItem is RTS_ATTACK_ITEM 0x5410B0 (type 6: no TURN, rolled shot) /
// 0x543090 (type 7: TURN prio 4 and SHOOT prio 3 without a roll or reseed).
func archerRTSItem(w World, aiID, u int) int {
	i := w.TaskPara(u, 1)
	if w.InHitAction(u) {
		w.EndTask(u)
		return 1
	}
	r2 := w.Range(u, 2)
	if w.ItemDist(u, i) >= r2 {
		order(w, u, OrderApproachItem, 1, i, r2-400, 400, 0, 30000)
		return 1
	}
	w.SetMode(u, ModeAttack)
	if isAttack(w, u) {
		if w.ItemClass(i) != 10 { // 0x65B6A0
			w.EndTask(u)
			return 1
		}
		if aiID == AIArcherGeneral {
			turnItem(w, u, i, 4)
			order(w, u, OrderShoot, 3, 2, i, 0, 0, 1500)
		} else {
			shoot(w, u, 2, i)
		}
	}
	if isIdle(w, u) {
		order(w, u, OrderApproachItem, 1, i, r2-400, 400, 0, 30000)
	}
	return 1
}

// archerInternal is task 19 0x541300 / 0x543330: e / nr as engage without
// the leader block and the structure search (the item shot of 0x543330 is
// dead code); idle: MOVE_TO_TARGET(p1, p2, p3), end the task inside 201.
func archerInternal(w World, u int) int {
	if archerHead(w, AIArcher, u, FilterEnemy, 0, false, 0, false) {
		return 1
	}
	if isIdle(w, u) {
		return t2Finish(w, u, t2Cfg{tail: t2TailMove})
	}
	return 1
}
