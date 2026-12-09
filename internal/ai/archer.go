package ai

import "strings"

// shoot is 0x541270 / 0x5432A0: rand(10) < atkChance -> reseed + SHOOT order.
func shoot(w World, u, mode, target int) int {
	if w.Rand(10) < w.AtkChance(u) {
		reseed(w, u)
		order(w, u, OrderShoot, 2, mode, target, 0, 0, 1500)
	}
	return 1
}

// structureShooter: only ENGLISH_EX_ARCHER (type 6) and
// ENGLISH_EX_ARCHER_CAPTAIN (type 7) search gates/structures (h3 8.4; the
// string compare returns 0 on equal, so all others skip it).
func structureShooter(w World, aiID, u int) bool {
	n := w.TypeName(u)
	return (aiID == AIArcher && strings.EqualFold(n, "ENGLISH_EX_ARCHER")) ||
		(aiID == AIArcherGeneral && strings.EqualFold(n, "ENGLISH_EX_ARCHER_CAPTAIN"))
}

// engageArcher is 0x540070 / 0x541600 (WEAKEST).
func engageArcher(w World, aiID, u int) int {
	t := w.Search(u, FilterTarget, 0)
	if w.Leader(u) != 0 {
		if w.Search(u, FilterLeader, 1000) == 0 {
			teamOrder(w, u, OrderFollowFormation, 2, 10000)
			w.SetTarget(u, 0)
			return 1
		}
		if t == 0 {
			teamOrder(w, u, OrderFollowFormation, -2, 10000)
		}
	}
	r1, r2 := w.Range(u, 1), w.Range(u, 2)
	e := w.Search(u, FilterEnemy, r2)
	nr := w.Search(u, FilterEnemy, r1)
	s := 0
	// TODO(ghidra h3 8.4): 'K' filter semantics (class 0x12 only vs all but) unverified.
	if structureShooter(w, aiID, u) {
		if s = w.Search(u, FilterEnemyGate, r2); s == 0 {
			s = w.Search(u, FilterEnemyStruct, r2)
		}
	}
	if nr != 0 {
		issueN(w, u, OrderApproachEnemy, 1, false, []int{nr, r1, 400, 0, 30000})
		return 1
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
				return shoot(w, u, 1, e)
			}
			w.SetMode(u, ModeActive)
		}
		if s != 0 {
			turn(w, u, s, 3)
			return shoot(w, u, 2, s)
		}
	}
	if isIdle(w, u) {
		if w.TaskPara(u, 1) == 0 {
			if e2 := w.Search(u, FilterEnemy, r2); e2 > 0 {
				issueN(w, u, OrderApproachEnemy, 1, false, []int{e2, r2 - 400, 400, 0, 30000})
				return 1
			}
		}
		if t != 0 && w.Dist(u, t) <= float32(w.Range(u, 3)) {
			issueN(w, u, OrderApproachEnemy, 1, true, []int{t, r2 - 400, 400, 0, 30000})
			return 1
		}
		w.SetMode(u, ModeIdle)
	}
	return 1
}
