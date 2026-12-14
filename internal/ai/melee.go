package ai

import (
	"math"
	"strings"

	"joanofarc/internal/rules"
)

// REACH_DT (GAMEPLAY) used by RTS_MOVE_TO arrival.
const ReachDT = 15

const (
	shiftTimeoutMs = 1500
	comboTimeoutMs = 1500
)

func isAttack(w World, u int) bool { return w.Mode(u) == ModeAttack }

// isIdle: the engage handlers test is_idle after the attack branch; ACTIVE
// (enemy seen but not yet engaged) behaves as not-attacking.
func isIdle(w World, u int) bool { return w.Mode(u) != ModeAttack }

func reseed(w World, u int) {
	w.SetAtkSeed(u, rules.AttackReseed(w.Ranking(u), w.Class(u)))
}

// memberLeader is 0x6569F0(u) > 0: the leader of a unit that follows another
// one. A self-led captain (0x4216D0 returns u) has none (i60 Q3).
func memberLeader(w World, u int) int {
	if l := w.Leader(u); l != u {
		return l
	}
	return 0
}

func leaderPreamble(w World, u int) (done bool) {
	l := memberLeader(w, u)
	if l <= 0 {
		return false
	}
	if w.Search(u, FilterLeader, 1000) == 0 {
		teamOrder(w, u, OrderFollowFormation, 2, 10000)
		w.SetTarget(u, 0)
		return true
	}
	if w.Search(u, FilterTarget, 0) == 0 {
		teamOrder(w, u, OrderFollowFormation, -2, 10000)
	}
	return false
}

func combo(w World, u int, s string, prio, chain, timeout int) {
	order(w, u, OrderComboAttack, prio, w.ComboID(s), 0, chain, 0, timeout)
}

func shift(w World, u, dir, prio, timeout int) {
	order(w, u, OrderShift, prio, dir, timeout)
}

// turnTimeout is the TURN order deadline: 0x9C4 = 2500 ms at all 147 call
// sites [C i14 Q8.4].
const turnTimeout = 2500

// turnProjectile is TURN(prio, 0x653000(u, item)) toward the flight item of
// 0x467C30 (0x538C90 l.106, 0x539A40 l.90, 0x53A060 l.93, 0x5392D0 l.91).
func turnProjectile(w World, u, p, prio int) {
	order(w, u, OrderTurn, prio, w.RotationToProjectile(u, p), 0, 0, 0, turnTimeout)
}

func turn(w World, u, target, prio int) {
	order(w, u, OrderTurn, prio, w.RotationTo(u, target), 0, 0, 0, turnTimeout)
}

func approach(w World, u, target, a, b, prio int, team bool) {
	issueN(w, u, OrderApproachEnemy, prio, team, []int{target, a, b, 0, 30000})
}

// profile holds the engage radii. attackR is the ATTACK-mode search radius
// (150 for type 1, [C i63 Q4: 0x534090]); it exceeds the swing reach (hit
// script Range + weapon range, about 105) and the original has no gap closer:
// ATTACK issues only TURN + COMBO, APPROACH_ENEMY (60/60) runs only outside
// ATTACK, COMBO (0x4BBF20) never moves toward the target and the hit test is
// 3-D centre distance <= R + w with no radii. A swing begun 120..150 away
// whose root motion is shorter than the deficit misses in the original too, so
// the port adds no lunge or compensation.
type profile struct {
	attackR, activeR int
	circle           bool
	preamble         bool
}

func profileFor(aiID int) profile {
	switch aiID {
	case AISpecialGeneral:
		return profile{150, 200, false, false}
	case AIHumanHeavyInfantry, AIHumanHeavyGeneral:
		return profile{100, 150, true, true}
	}
	return profile{150, 200, true, true} // type 1 (type 2 has its own bodies, type2.go)
}

// engage is the shared engage handler of the melee families (types 1..5).
func engage(w World, aiID, u, task int) int {
	p := profileFor(aiID)
	if p.preamble && leaderPreamble(w, u) {
		return 1
	}
	t := w.Search(u, FilterTarget, 0)
	e := w.Search(u, FilterEnemy, p.attackR)
	if e == 0 {
		w.SetMode(u, ModeActive)
		e = w.Search(u, FilterEnemy, p.activeR)
		if e != 0 && w.Rand(50) == 0 {
			w.SetMode(u, ModeAttack)
		}
	} else {
		w.SetMode(u, ModeAttack)
	}
	if isAttack(w, u) {
		if e == 0 {
			return 1
		}
		if blocked := defend(w, aiID, u, e); blocked {
			return 1
		}
		turn(w, u, e, 3)
		return Attack(w, aiID, u, e)
	}
	if aiID == AISpecialGeneral {
		return idleSG(w, u, t, task)
	}
	return idleMelee(w, aiID, u, t, p)
}

func inEnergyActions(a int) bool { return a >= 0x1E && a <= 0x21 }

// defend implements the family-specific block logic in attack mode and
// reports whether a block was queued (handler returns).
func defend(w World, aiID, u, e int) bool {
	switch aiID {
	case AISpecialGeneral:
		if w.EnemyAttackingMe(u, e) && !inEnergyActions(w.Action(u)) {
			if w.Rand(200) > w.AtkChance(u) {
				if w.Rand(100) <= w.DefChance(u) {
					turn(w, u, e, 3)
					order(w, u, OrderBlock, 2, e, 0, 0, 0, 1000)
					return true
				}
			} else {
				w.SetAtkSeed(u, rules.ForcedAtkSeed)
			}
		}
	case AIHumanHeavyInfantry, AIHumanHeavyGeneral:
		if w.EnemyAttackingMe(u, e) && w.Rand(100) <= w.DefChance(u) {
			turn(w, u, e, 4)
			order(w, u, OrderBlock, 4, e, 0, 0, 0, 1000)
			return true
		}
	}
	return false
}

func nonRangedClass(c int) bool { return c != rules.ClassArcher && c != rules.ClassCrossbow }

func idleMelee(w World, aiID, u, t int, p profile) int {
	r1 := w.Range(u, 1)
	if p.circle {
		if near := w.Search(u, FilterEnemy, r1/2); near != 0 && nonRangedClass(w.Class(near)) {
			switch roll := w.Rand(10); {
			case roll == 0:
				approach(w, u, near, 60, 60, 1, false)
			case roll <= 4:
				turn(w, u, near, 1)
				shift(w, u, 1, 1, shiftTimeoutMs)
			case roll <= 8:
				turn(w, u, near, 1)
				shift(w, u, 2, 1, shiftTimeoutMs)
			default:
				turn(w, u, near, 1)
				shift(w, u, 3, 1, shiftTimeoutMs)
			}
			return 1
		}
	}
	if e := w.Search(u, FilterEnemy, r1); e != 0 {
		approach(w, u, e, 60, 60, 1, false)
		return 1
	}
	if e := w.Search(u, FilterEnemy, w.Range(u, 2)); e != 0 {
		approach(w, u, e, 60, 60, 1, true)
		return 1
	}
	if t != 0 && w.Dist(u, t) <= float32(w.Range(u, 3)) {
		approach(w, u, t, 60, 60, 1, true)
	}
	return 1
}

// idleSG: special generals never circle; block incoming projectiles
// (0x538C90 task 0 / 0x539A40 task 1).
func idleSG(w World, u, t, task int) int {
	attackPlace := task == TaskAttackPlace // 0x539A40
	rng := w.Range(u, 1)
	if !attackPlace && w.TaskPara(u, 1) != 0 {
		rng /= 2 // 0x538C90 only
	}
	e := w.Search(u, FilterEnemy, rng)
	if e > 0 {
		approach(w, u, e, 60, 60, 1, false)
		return 1
	}
	if p := w.NearestHostileProjectile(u, w.Range(u, 2)); p != 0 && !w.InAttackAction(u) && w.Rand(100) <= w.DefChance(u) {
		turnProjectile(w, u, p, 1)
		order(w, u, OrderBlock, 1, 0, 0, 0, 0, 2000)
	}
	if attackPlace || w.TaskPara(u, 1) == 0 {
		w.SetBehaviour(u, BehaviourNearestHigh)
		if e := w.Search(u, FilterEnemy, w.Range(u, 2)); e > 0 {
			approach(w, u, e, 60, 60, 1, true)
			return 1
		}
		if t != 0 {
			approach(w, u, t, 60, 60, 1, true)
			return 1
		}
		if attackPlace {
			w.SetMode(u, ModeIdle)
			teamOrder(w, u, OrderApproachPlace, 0, w.TaskPara(u, 1), 30000)
		}
	}
	return 1
}

// sgFollow is FOLLOW_UNIT / DEFEND_UNIT 0x5392D0 of type 3 (tasks 10, 18):
// the type-1 body 0x5377B0 without circling, with the special-general block
// and attack. f = task_para(1), fa = task_para(2) = angle offset in degrees from the followed unit's heading (180 when 0; not a distance, that is p3 = r); beyond
// FollowRadius(f) + 200 (planar) the unit queues FOLLOW_UNIT prio 0 team 1
// (f, fa, r) 5000 ms and clears its target [C 0x5392D0].
func sgFollow(w World, u int) int {
	f, fa := w.TaskPara(u, 1), w.TaskPara(u, 2)
	if fa == 0 {
		fa = 180
	}
	d := 0
	if f != 0 { // no dead test (i60 Q2 3)
		ux, uy, _ := w.Pos(u)
		fx, fy, _ := w.Pos(f)
		dx, dy := float64(ux-fx), float64(uy-fy)
		d = int(math.Sqrt(dx*dx + dy*dy))
	}
	if r := w.FollowRadius(f); d > r+200 {
		teamOrder(w, u, OrderFollowUnit, 0, f, fa, r, 0, 5000)
		w.SetTarget(u, 0)
		return 1
	}
	t := w.Search(u, FilterTarget, 0)
	e := w.Search(u, FilterEnemy, 150)
	if e == 0 {
		w.SetMode(u, ModeActive)
		e = w.Search(u, FilterEnemy, 200)
		if r := w.Rand(50); e != 0 && r == 0 {
			w.SetMode(u, ModeAttack)
		}
	} else {
		w.SetMode(u, ModeAttack)
	}
	if isAttack(w, u) {
		if e == 0 {
			return 1
		}
		if defend(w, AISpecialGeneral, u, e) {
			return 1
		}
		turn(w, u, e, 3)
		return attackSG(w, u)
	}
	if w.Mode(u) != ModeActive {
		return 1
	}
	if p := w.NearestHostileProjectile(u, w.Range(u, 2)); p != 0 && !w.InAttackAction(u) && w.Rand(100) <= w.DefChance(u) {
		turnProjectile(w, u, p, 1)
		order(w, u, OrderBlock, 1, 0, 0, 0, 0, 2000)
	}
	fT := 0
	if f != 0 {
		fT = w.Search(f, FilterTarget, 0) // the followed unit's target
	}
	if a := w.SearchEx(u, FilterEnemy, w.Range(u, 1), 1, 0, 0, 0); a != 0 {
		approach(w, u, a, 70, 70, 1, false)
		return 1
	}
	if fT != 0 {
		w.SetBehaviour(u, BehaviourNearestHigh)
		if e2 := w.SearchEx(u, FilterEnemy, w.Range(u, 2), 0, 0, 0, 0); e2 > 0 {
			approach(w, u, e2, 70, 70, 1, true)
			return 1
		}
		if t != 0 {
			approach(w, u, t, 70, 70, 1, true)
			return 1
		}
	}
	w.SetMode(u, ModeIdle)
	return 1
}

// Attack is the per-type "attack finished" dispatcher 0x546970.
func Attack(w World, aiID, u, target int) int {
	switch aiID {
	case AIHumanLightInfantry:
		return attackLight(w, u)
	case AIHumanLightGeneral:
		return attackLG(w, u) // 0x538340 [C i40 1.1]
	case AISpecialGeneral:
		return attackSG(w, u)
	case AIHumanHeavyInfantry:
		return attackHI(w, u)
	case AIHumanHeavyGeneral:
		return attackHG(w, u)
	case AIArcher, AIArcherGeneral:
		return shoot(w, u, 1, target)
	case AICannon:
		return fire(w, u, 1, target)
	case AIAutobow:
		order(w, u, OrderShoot, 2, 1, target, 0, 0, 1500)
		return 1
	case AIBatterRam:
		return attackRam(w, u)
	case AITrebuchet:
		order(w, u, OrderShoot, 2, 1, target, 0, 0, 5000)
		return 1
	}
	return 1
}

func attackLight(w World, u int) int {
	if w.Rand(100) < w.AtkChance(u) {
		reseed(w, u)
		switch w.Rand(3) {
		case 0:
			combo(w, u, ComboA, 2, 0, comboTimeoutMs)
		default:
			combo(w, u, ComboAA, 2, 0, comboTimeoutMs)
		}
		if w.Rand(100) < 90 {
			shift(w, u, 3, 1, shiftTimeoutMs)
		}
	}
	return 1
}

func attackHI(w World, u int) int {
	r := w.Rand(100)
	if r < w.AtkChance(u) {
		reseed(w, u)
		switch w.Rand(5) {
		case 0:
			combo(w, u, ComboA, 2, 0, comboTimeoutMs)
		case 1, 2:
			combo(w, u, ComboAA, 2, 0, comboTimeoutMs)
		default:
			combo(w, u, ComboB, 2, 0, comboTimeoutMs)
		}
		if w.Rand(100) < 90 {
			shift(w, u, 3, 1, shiftTimeoutMs)
		}
	} else if r >= 90 {
		shift(w, u, w.Rand(3)+1, 2, shiftTimeoutMs)
	}
	return 1
}

func attackHG(w World, u int) int {
	r := w.Rand(100)
	if r < 60 && w.CanDownAttack(u) && w.DownedEnemyNear(u) {
		order(w, u, OrderDownAttack, 2, 1000)
		return 1
	}
	if r < w.AtkChance(u) {
		reseed(w, u)
		k := w.Rand(14)
		var s string
		switch {
		case k < 3:
			s = ComboA
		case k < 5:
			s = ComboAA
		case k < 6:
			s = ComboAAA
		case k < 13:
			s = ComboB
		case w.CanEnergyAttack(u):
			order(w, u, OrderEnergyAttack, 2, 1000)
			return 1
		default:
			return 1
		}
		// p3 is the letter count (i60 4.2, 0x53F73E..0x53F7AF).
		combo(w, u, s, 2, len(s), 1000)
		if w.Rand(100) < 90 {
			shift(w, u, 3, 1, 1000)
		}
	} else if r >= 90 {
		shift(w, u, w.Rand(3)+1, 2, 1000)
	}
	return 1
}

// attackSG is 0x53ABD0: the special-general combo repertoire.
func attackSG(w World, u int) int {
	if w.InAttackAction(u) {
		return 0
	}
	r := w.Rand(100)
	canDown := w.CanDownAttack(u)
	if r < 60 && canDown && w.DownedEnemyNear(u) {
		order(w, u, OrderDownAttack, 2, 1500)
		return 1
	}
	if r < 60 && w.ScenarioIndex() == 7 && strings.EqualFold(w.TypeName(u), "MARTINGOUGH") {
		w.RefillEnergy(u) // 0x4FE5D0(0x523700): EP to max, whether or not a rush follows (i60 4.1)
		if w.CanRush(u) {
			order(w, u, OrderRushAttack, 2, 5000)
			return 1
		}
	}
	if r < w.AtkChance(u) {
		hostile := w.HeroAlive(u) && w.HostileToHero(u) && (w.HeroGateRecno114(u) == 0 || w.HeroGateRecno114(u) == -2)
		roll, prio := r, 2
		thr, mul := 120, float32(1.0)
		if hostile {
			thr, mul = 100, 1.3
		}
		if w.AtkSeed(u) < thr {
			roll = w.Rand(24)
		} else if w.Rand(200) <= int(float32(w.AtkChance(u))*mul) {
			roll, prio = 21, 3
		}
		reseed(w, u)
		switch {
		case roll <= 4:
			combo(w, u, ComboA, prio, 1, comboTimeoutMs)
		case roll <= 8:
			combo(w, u, ComboAA, prio, 2, comboTimeoutMs)
		case roll <= 12:
			combo(w, u, ComboAAA, prio, 3, comboTimeoutMs)
		case roll <= 16:
			combo(w, u, ComboB, prio, 1, comboTimeoutMs)
		case roll <= 18:
			combo(w, u, ComboAAAA, prio, 4, comboTimeoutMs)
		case roll <= 20:
			combo(w, u, ComboAAAB, prio, 4, comboTimeoutMs)
		case roll == 21:
			if w.CanEnergyAttack(u) {
				order(w, u, OrderEnergyAttack, prio, 5000)
			} else {
				combo(w, u, ComboB, prio, 1, comboTimeoutMs)
			}
		case roll <= 23:
			if w.CanRush(u) {
				order(w, u, OrderRushAttack, prio, 5000)
			} else {
				combo(w, u, ComboA, prio, 1, comboTimeoutMs)
			}
		}
	}
	return 1
}
