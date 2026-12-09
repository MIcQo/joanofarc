package ai

import "math"

// siegeCannon runs type 8 CANNON (0x533170) and type 14 TREBUCHET (0x533920).
func siegeCannon(w World, aiID, u int) int {
	m, f := w.HasSlot(u, FilterMover), w.HasSlot(u, FilterFire)
	if m != 1 && f != 1 {
		w.Queue(u).Clear()
		return 1
	}
	task := w.Task(u)
	if task == TaskIdle {
		return 1
	}
	if m == 1 {
		switch task {
		case TaskRTSMoveTo:
			return rtsMoveTo(w, u)
		case TaskApproachPlace:
			return approachPlace(w, u)
		case TaskInternal:
			// TODO(ghidra h3 0x543C10): crew move variant not decoded.
		}
	}
	if f == 1 {
		switch task {
		case TaskSpecial, TaskRetreat, TaskAttackPlace:
			return engageSiege(w, aiID, u)
		case TaskRTSAttackUnit, TaskRTSAttackItem:
			// TODO(ghidra h3 0x5442D0/0x544690): RTS attack bodies not decoded.
		}
	}
	return 1
}

func engageSiege(w World, aiID, u int) int {
	if leaderPreamble(w, u) {
		return 1
	}
	R := 1600
	if w.EngineItemClass(u) == 0xB {
		R = 2500
	}
	if w.HasSlot(u, FilterFire) != 1 {
		return 1
	}
	tgt := w.Search(u, FilterSiege, R)
	if tgt == 0 {
		tgt = w.Search(u, FilterEnemy, R)
	}
	ec := w.Search(u, FilterEnemySiegeTarget, 3000)
	if tgt != 0 || ec != 0 {
		w.SetMode(u, ModeAttack)
	} else {
		w.SetMode(u, ModeActive)
	}
	if isAttack(w, u) {
		if ec != 0 {
			turn(w, u, ec, 3)
			to := 1500
			if aiID == AITrebuchet {
				to = 5000
			}
			order(w, u, OrderShoot, 2, 2, ec, 0, 0, to)
			return 1
		}
		if tgt != 0 && !w.TerrainBlocked(u, tgt) {
			turn(w, u, tgt, 3)
			return Attack(w, aiID, u, tgt)
		}
		return 1
	}
	if w.TaskPara(u, 1) == 0 {
		if c := w.Search(u, FilterEnemySiegeTarget, 4000); c > 0 {
			order(w, u, OrderApproachItem, 1, c, 800, 400, 0, 30000)
			return 1
		}
	}
	w.SetMode(u, ModeIdle)
	return 1
}

// fire is 0x544C40: 40 % chance per think.
func fire(w World, u, mode, target int) int {
	if w.Rand(10) < 4 {
		order(w, u, OrderShoot, 2, mode, target, 0, 0, 1500)
	}
	return 1
}

// autobow is type 9 (0x533370): task 0 only (0x544CB0).
func autobow(w World, u int) int {
	if w.Task(u) != TaskSpecial {
		return 1
	}
	w.SetBehaviour(u, BehaviourNearestArcher)
	e := w.Search(u, FilterEnemy, 3000)
	if e != 0 {
		w.SetMode(u, ModeAttack)
	} else {
		w.SetMode(u, ModeActive)
	}
	if isAttack(w, u) && e != 0 && math.Abs(float64(w.AimError(u, e))) < 10 {
		return Attack(w, AIAutobow, u, e)
	}
	return 1
}

// batterRam is type 10 (0x533440).
func batterRam(w World, u int) int {
	m, f := w.HasSlot(u, FilterMover), w.HasSlot(u, FilterFire)
	if m != 1 && f != 1 {
		w.Queue(u).Clear()
		return 1
	}
	task := w.Task(u)
	if (task == TaskRTSMoveTo || task == TaskInternal) && m == 1 {
		return rtsMoveTo(w, u)
	}
	// TODO(ghidra h3 0x5450B0, 0x544E50): task 17 gate/wall ramming and task
	// 101 track-following bodies are only summarised in the report.
	return 1
}

// attackRam is 0x545380.
func attackRam(w World, u int) int {
	if w.HasSlot(u, FilterFire) == 1 && w.Rand(10) < 5 {
		combo(w, u, ComboA, 2, 0, comboTimeoutMs)
	}
	return 1
}
