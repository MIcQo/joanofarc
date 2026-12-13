package ai

import "joanofarc/internal/rules"

// Handler addresses are carried through the routing tables only so tests can
// pin the decoded switch tables of h3 section 2.1; behaviour is selected by
// task class.
const (
	addrNoop          uint32 = 1
	AddrRetreat       uint32 = 0x545D50
	AddrRTSMoveTo     uint32 = 0x545EA0
	AddrApproachPlace uint32 = 0x546050
)

// Route is the result of the per-type task switch.
type Route struct {
	Addr uint32 // handler address, 1 = no-op (return 1)
	Task int
}

// NoOp reports a switch arm that just returns 1.
func (r Route) NoOp() bool { return r.Addr == addrNoop }

// column indices for types 3..7 in the h3 2.1 table.
var routeTable = map[int][5]uint32{
	TaskSpecial:       {0x538C90, 0x53B610, 0x53D3B0, 0x540070, 0x541600},
	TaskAttackPlace:   {0x539A40, 0x53B610, 0x53DB10, 0x540070, 0x5420A0},
	TaskRecruitTroop:  {0x538C90, 1, 0x53D3B0, 1, 1},
	TaskHelpTroop:     {0x538C90, 1, 0x53D3B0, 1, 1},
	TaskFlee:          {1, 1, 1, 1, 1},
	TaskIdle:          {1, 1, 1, 1, 1},
	TaskDefendPlace:   {0x53A060, 0x53BEB0, 0x53E240, 0x540640, 0x541B10},
	8:                 {1, 0x53B610, 1, 0x540C10, 0x5425D0},
	TaskScout:         {1, 0x53B610, 1, 0x540070, 0x541600},
	TaskDefendUnit:    {0x5392D0, 0x53B610, 0x53E9D0, 0x540070, 0x541600},
	TaskRTSAttackUnit: {0x53A6D0, 0x53C700, 0x53F260, 0x540E80, 0x542E60},
	TaskRTSAttackItem: {0x53A9D0, 0x53C960, 0x53F4C0, 0x5410B0, 0x543090},
	TaskInternal:      {0x53B1B0, 0x53CDA0, 0x53FA60, 0x541300, 0x543330},
}

var routeOther = [5]uint32{1, 0x53B610, 1, 0x540070, 0x541600}

// RouteTask decodes the type 3..7 task switch (h3 2.1). hasLeader matters for
// FOLLOW_UNIT in types 4 and 6. Types outside 3..7 return no-op.
func RouteTask(aiID, task int, hasLeader bool) Route {
	if aiID < 3 || aiID > 7 {
		return Route{addrNoop, task}
	}
	col := aiID - 3
	switch task {
	case TaskRetreat:
		return Route{AddrRetreat, task}
	case TaskRTSMoveTo:
		return Route{AddrRTSMoveTo, task}
	case TaskApproachPlace:
		return Route{AddrApproachPlace, task}
	case TaskFollowUnit:
		a := [5]uint32{0x5392D0, 0x53E9D0, 0x53E9D0, 0x542820, 0x542820}
		if hasLeader {
			a[1], a[3] = 0x53B610, 0x540070
		}
		return Route{a[col], task}
	}
	row, ok := routeTable[task]
	if !ok {
		row = routeOther
	}
	return Route{row[col], task}
}

// Dispatch is the AI dispatcher 0x5467B0 for the native handler id. It returns
// 0 only for id 0 (HUMAN_HORSE: caller falls back to the script object), else 1.
func Dispatch(w World, aiID, u int) int {
	if aiID < 1 || aiID > 15 {
		return 0
	}
	if w.Dead(u) {
		return 1
	}
	w.SetBehaviour(u, BehaviourFor(aiID))
	switch {
	case aiID <= AIArcherGeneral:
		return meleeFamily(w, aiID, u)
	case aiID == AICannon || aiID == AITrebuchet:
		return siegeCannon(w, aiID, u)
	case aiID == AIAutobow:
		return autobow(w, u)
	case aiID == AIBatterRam:
		return batterRam(w, u)
	case aiID == AICampHorse:
		return campHorse(w, u)
	case aiID == AICart:
		return cart(w, u)
	case aiID == AICitizen:
		return citizen(w, u)
	case aiID == AIPig:
		return pig(w, u)
	}
	return 1
}

// meleeFamily runs types 1..7: shared preamble then the task switch.
func meleeFamily(w World, aiID, u int) int {
	task := w.Task(u)
	if w.InHitAction(u) {
		if task == TaskIdle && w.TaskPara(u, 1) == 0 {
			w.EndTask(u)
			if l := w.Leader(u); l != 0 && w.Task(l) == TaskIdle {
				w.EndTask(l)
			}
		}
		return 1
	}
	if aiID <= 2 {
		return type12Task(w, aiID, u, task)
	}
	r := RouteTask(aiID, task, w.Leader(u) != 0)
	if r.NoOp() {
		return 1
	}
	switch task {
	case TaskRetreat:
		return retreat(w, u)
	case TaskRTSMoveTo:
		return rtsMoveTo(w, u)
	case TaskApproachPlace:
		return approachPlace(w, u)
	}
	if aiID == AIArcher || aiID == AIArcherGeneral {
		return archerTask(w, aiID, u, task, r.Addr) // one body per row [C i34 1.1]
	}
	switch task {
	case TaskRTSAttackUnit, TaskRTSAttackItem:
		return rtsAttack(w, aiID, u, task)
	case TaskFollowUnit, TaskDefendUnit:
		if aiID == AISpecialGeneral {
			return sgFollow(w, u) // 0x5392D0 [C]
		}
	}
	// Tasks 6/10/18/19 of the special general (type 3) are type-1 bodies
	// without circling (h3 2.3 / i40): engage routes AISpecialGeneral to
	// idleSG, which never circles; other families keep their circling roll.
	return engage(w, aiID, u, task)
}

// type12Task is the g5 task switch for types 1 and 2; type 2 has its own
// switch 0x5322C0 (type2.go).
func type12Task(w World, aiID, u, task int) int {
	if aiID == AIHumanLightGeneral {
		return type2Task(w, u, task)
	}
	switch task {
	case TaskRecruitTroop, TaskHelpTroop:
		return 1 // g5 B: no-op for type 1
	case TaskFlee, TaskIdle:
		return 1 // FLEE: no native code
	case TaskRetreat:
		return retreat(w, u)
	case TaskRTSMoveTo:
		return rtsMoveTo(w, u)
	case TaskApproachPlace:
		return approachPlace(w, u)
	case TaskRTSAttackUnit, TaskRTSAttackItem:
		return rtsAttack(w, aiID, u, task)
	case TaskLargeWeaponPush:
		return largeWeaponPush(w, u)
	case TaskFollowUnit:
		// 0x531F90: without a leader (0x4216D0 == 0) task 10 runs 0x5377B0,
		// the body type 2 shares (t2Follow); with one it runs 0x534090.
		if w.Leader(u) == 0 {
			return t2Follow(w, u)
		}
		return engage(w, aiID, u, task)
	}
	return engage(w, aiID, u, task)
}

// ThinkState is the per-unit think bookkeeping (unit +0x29D/+0x247).
type ThinkState struct {
	NextThink  uint32 // +0x29D
	ForceThink bool   // +0x247
}

// Update is the per-unit AI cadence of 0x49D810 for an AI-run unit. aiID is
// the dispatcher id of the unit type (0 = no AI row or HUMAN_HORSE), hasRow is
// type +0x125 != 0. Returns whether the unit thought this tick. scriptFallback
// is invoked when the dispatcher returned 0 (unit +0x299 object).
func Update(w World, u int, st *ThinkState, hasRow bool, aiID, intervalMs int, scriptFallback func()) bool {
	q := w.Queue(u)
	if q.Pending() != 0 {
		return false // pending orders suppress AI; the running order does not (i60 Q2 1)
	}
	if !st.ForceThink {
		if st.NextThink == 0 {
			st.NextThink = rules.StaggeredFirstThink(w.Clock(), w.Rand)
		}
		if !rules.ThinkDue(0, st.NextThink, uint32(intervalMs), w.Clock()) {
			return false
		}
	}
	if hasRow {
		if Dispatch(w, aiID, u) == 0 && scriptFallback != nil {
			scriptFallback()
		}
		st.NextThink = w.Clock() // only assigned when the type has an AI row
	}
	return true
}
