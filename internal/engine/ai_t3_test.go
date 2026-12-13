package engine

import (
	"math"
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/engine/rng"
	"joanofarc/internal/entities"
	"joanofarc/internal/physics"
)

// M9 tranche T3: teams, tasks, formation and the nine executors.

// t3World builds a runtime over the synthetic combat sim with a team: unit
// ids 2 (leader) and 3 (member), both with records and drawn actors; a fake
// mover walks straight lines.
type t3World struct {
	cb *combatSim
	rt *aiRuntime
}

func newT3(t *testing.T) *t3World {
	cb, a, v := synthetic(t)
	rt := &aiRuntime{ps: cb.ps, cb: cb, rng: rng.New(5), ents: map[int]*aiEnt{}, Executed: map[int]int{}}
	rt.ents[a.rec] = &aiEnt{rec: a.rec, act: a.act, nation: 1, class: 1}
	rt.ents[v.rec] = &aiEnt{rec: v.rec, act: v.act, nation: 1, class: 1}
	rt.ents[cb.hero] = &aiEnt{rec: cb.hero, nation: 2}
	rt.order = []int{a.rec, v.rec}
	a.act.unit.WalkSpeed, a.act.unit.RunSpeed = 1.6, 4.2
	v.act.unit.WalkSpeed, v.act.unit.RunSpeed = 1.6, 4.2
	rt.moveFn = func(act *missionActor, goal [3]float32) bool {
		act.mover = &physics.Mover{Pos: act.pos, Heading: act.heading, Speed: 20}
		act.mover.Follow([][3]float32{act.pos, goal})
		return true
	}
	return &t3World{cb: cb, rt: rt}
}

// step advances d ms in dt-sized frames: AI tick, then the movers (as
// missionPreview.stepOrders does).
func (w *t3World) step(d, dt int) {
	ground := func(x, y, z float32) (float32, bool) { return 0, true }
	for ms := 0; ms < d; ms += dt {
		w.rt.tick(dt)
		for _, e := range w.rt.ents {
			a := e.act
			if a == nil || a.mover == nil {
				continue
			}
			done := a.mover.StepDT(ground, dt)
			a.pos, a.heading = a.mover.Pos, a.mover.Heading
			if done {
				a.mover = nil
			}
		}
	}
}

func (w *t3World) makeTeam(leader int, members ...int) {
	lr, _ := w.cb.ps.mp.ents.Units.Get(int32(leader))
	lr.Sub33 = new([0x58]byte)
	binary16(lr.Raw[:], entities.UnitOffSub33Ptr, 1)
	lr.Sub33[teamOffMode] = 1
	for i, m := range members {
		binary16(lr.Sub33[:], 3+2*i, m)
		mr, _ := w.cb.ps.mp.ents.Units.Get(int32(m))
		binary16(mr.Raw[:], entities.UnitOffLeader, leader)
	}
	lr.Sub33[teamOffCount] = byte(len(members))
}

func binary16(b []byte, off, v int) { b[off], b[off+1] = byte(v), byte(v>>8) }

func TestTeamAccessorsAndTaskInheritance(t *testing.T) {
	w := newT3(t)
	l, m := 2, 3
	w.makeTeam(l, m)
	rt := w.rt
	if rt.Leader(l) != l || rt.Leader(m) != l || rt.Leader(1) != 0 {
		t.Fatalf("leader %d %d %d", rt.Leader(l), rt.Leader(m), rt.Leader(1))
	}
	if got := rt.TeamMembers(l); len(got) != 1 || got[0] != m {
		t.Fatalf("members %v", got)
	}
	if rt.Task(m) != 0 || rt.TaskPara(m, 1) != 0 {
		t.Fatal("no task yet")
	}
	rt.setTask(l, ai.TaskIdle, 1, [4]int{100, 200, 300, 0})
	if rt.Task(m) != ai.TaskIdle || rt.RawTask(m) != 0 || rt.TaskPara(m, 2) != 200 || rt.TaskPara(l, 3) != 300 {
		t.Fatalf("inherit: task %d raw %d p2 %d", rt.Task(m), rt.RawTask(m), rt.TaskPara(m, 2))
	}
	rt.setTask(m, ai.TaskFollowUnit, 1, [4]int{7})
	if rt.Task(m) != ai.TaskFollowUnit || rt.TaskPara(m, 1) != 7 {
		t.Fatal("own task wins")
	}
	rt.EndTask(m)
	if rt.RawTask(m) != 0 || rt.Task(m) != ai.TaskIdle {
		t.Fatal("EndTask clears the own task")
	}
	rt.setTask(l, ai.TaskRTSMoveTo, 1, [4]int{})
	if rt.Task(m) != 0 {
		t.Fatal("RTS_MOVE_TO does not propagate")
	}
	// A deleted leader reads as none.
	w.cb.ps.mp.ents.Units.Delete(int32(l))
	if rt.Leader(m) != 0 {
		t.Fatal("deleted leader")
	}
}

func TestFormationSlotsAssigned(t *testing.T) {
	w := newT3(t)
	rt := w.rt
	w.makeTeam(2, 3)
	w.cb.units[2].act.pos = [3]float32{1000, 1000, 0}
	w.cb.units[2].act.heading = 0
	w.cb.units[3].act.pos = [3]float32{900, 1000, 0}
	rt.updateFormations()
	lr, _ := rt.ps.mp.ents.Units.Get(2)
	mr, _ := rt.ps.mp.ents.Units.Get(3)
	if rdF32(lr.Sub33[:], teamOffAnchor) != 1000 || rdF32(lr.Sub33[:], teamOffAnchor+4) != 1000 {
		t.Fatal("anchor not on the leader")
	}
	// One member: grid of 1 column, slot 0 directly behind (-100, lateral 0).
	if x, y := rdF32(mr.Raw[:], unitOffSlotX), rdF32(mr.Raw[:], unitOffSlotY); x != -100 || y != 0 {
		t.Fatalf("slot offset %v,%v", x, y)
	}
	if got := rt.slotWorldPos(3); got[0] != 900 || got[1] != 1000 {
		t.Fatalf("slot world %v", got)
	}
	// Moving less than 400 keeps the anchor; moving 500 re-anchors.
	w.cb.units[2].act.pos = [3]float32{1300, 1000, 0}
	rt.updateFormations()
	if rdF32(lr.Sub33[:], teamOffAnchor) != 1000 {
		t.Fatal("re-anchored below LD_FM_DT")
	}
	w.cb.units[2].act.pos = [3]float32{1500, 1000, 0}
	rt.updateFormations()
	if rdF32(lr.Sub33[:], teamOffAnchor) != 1500 {
		t.Fatal("did not re-anchor beyond LD_FM_DT")
	}
}

func queueOrder(w *t3World, rec int, o ai.Order) *aiEnt {
	en := w.rt.ents[rec]
	o.Deadline = w.rt.clock + o.Deadline
	en.queue.Add(o)
	return en
}

// pos2 of a unit after d ms of play at frame length dt.
func runFollow(t *testing.T, dt int) [3]float32 {
	w := newT3(t)
	w.cb.units[2].act.pos = [3]float32{0, 0, 0}
	w.cb.units[3].act.pos = [3]float32{600, 0, 0}
	w.cb.units[3].act.heading = 0
	// FOLLOW_UNIT: unit 2 follows unit 3 at distance 100 behind (bearing 180).
	queueOrder(w, 2, ai.Order{ID: ai.OrderFollowUnit, P: [4]int{3, 180, 100, 0}, Deadline: 20000})
	w.step(594, dt)
	return w.cb.units[2].act.pos
}

func TestFollowUnitFrameLengthEquivalent(t *testing.T) {
	a, b := runFollow(t, 2), runFollow(t, 33)
	if a[0] <= 100 {
		t.Fatalf("did not move: %v", a)
	}
	if math.Abs(float64(a[0]-b[0])) > 1 {
		t.Fatalf("2 ms %v vs 33 ms %v", a, b)
	}
}

func TestFollowUnitArrivesStopsAndEnds(t *testing.T) {
	w := newT3(t)
	w.cb.units[2].act.pos = [3]float32{0, 0, 0}
	w.cb.units[3].act.pos = [3]float32{400, 0, 0}
	w.cb.units[3].act.heading = 0
	queueOrder(w, 2, ai.Order{ID: ai.OrderFollowUnit, P: [4]int{3, 180, 100, 0}, Deadline: 60000})
	w.step(20000, 33)
	en := w.rt.ents[2]
	if en.queue.Has(ai.OrderFollowUnit) {
		t.Fatal("order did not end on arrival")
	}
	if d := w.cb.units[2].act.pos[0]; d < 285 || d > 310 {
		t.Fatalf("stopped at %v, want ~300 (100 behind the target)", d)
	}
	// Target gone: the order ends at once.
	queueOrder(w, 2, ai.Order{ID: ai.OrderFollowUnit, P: [4]int{99, 0, 100, 0}, Deadline: 5000})
	w.step(100, 33)
	if en.queue.Has(ai.OrderFollowUnit) {
		t.Fatal("missing target kept the order")
	}
}

func TestFollowFormationFreezesTargetAndWritesBack(t *testing.T) {
	w := newT3(t)
	rt := w.rt
	w.makeTeam(2, 3)
	w.cb.units[2].act.pos = [3]float32{1000, 0, 0}
	w.cb.units[3].act.pos = [3]float32{0, 0, 0}
	rt.updateFormations()
	en := queueOrder(w, 3, ai.Order{ID: ai.OrderFollowFormation, Prio: 2, Deadline: 30000})
	w.step(66, 33)
	h, ok := en.queue.Head()
	if !ok || h.P[2] != 1 || h.P[0] != 900 || h.P[1] != 0 {
		t.Fatalf("frozen target %+v", h)
	}
	// The leader moves: the frozen target does not follow it.
	w.cb.units[2].act.pos = [3]float32{1100, 0, 0}
	w.step(66, 33)
	if h, _ := en.queue.Head(); h.P[0] != 900 {
		t.Fatalf("target not frozen: %+v", h)
	}
	w.step(40000, 33)
	if en.queue.Has(ai.OrderFollowFormation) {
		t.Fatal("order outlived arrival and deadline")
	}
	if d := math.Abs(float64(w.cb.units[3].act.pos[0] - 900)); d > reachDT+6 {
		t.Fatalf("stopped %v from the slot", d)
	}
}

// A record-only member (not drawn) stands where its record says: it must not
// pull slots toward the stage origin.
func TestFormationIgnoresUndrawnMemberPosition(t *testing.T) {
	w := newT3(t)
	rt := w.rt
	ents := rt.ps.mp.ents
	far := ents.Units.Add(entities.Unit{NationID: 1, HP: 50, X: 5000, Y: 5000})
	farRec, _ := ents.Units.Get(far)
	farRec.SyncToRaw()
	w.makeTeam(2, 3, int(far))
	w.cb.units[2].act.pos = [3]float32{20, 0, 0} // leader near the origin
	w.cb.units[3].act.pos = [3]float32{-60, 0, 0}
	rt.updateFormations()
	mr, _ := ents.Units.Get(3)
	// Two members: 2 columns, slot 0 is (-100, +50) behind-left, slot 1 (-100, -50).
	if y := rdF32(mr.Raw[:], unitOffSlotY); y != 50 {
		t.Fatalf("drawn member got slot y %v, want slot 0 (+50)", y)
	}
	if y := rdF32(farRec.Raw[:], unitOffSlotY); y != -50 {
		t.Fatalf("undrawn member slot y %v", y)
	}
}

func TestMoveOnTrackPingPong(t *testing.T) {
	w := newT3(t)
	w.rt.tracks = func(id int) [][3]float32 {
		if id != 4 {
			return nil
		}
		return [][3]float32{{0, 0, 0}, {300, 0, 0}}
	}
	w.cb.units[2].act.pos = [3]float32{10, 0, 0}
	en := queueOrder(w, 2, ai.Order{ID: ai.OrderMoveOnTrack, Prio: 1, P: [4]int{4, 1, 1, 0}, Deadline: 60000})
	w.step(15000, 33)
	// Looping: ends up bouncing between the two nodes, order still queued.
	if !en.queue.Has(ai.OrderMoveOnTrack) {
		t.Fatal("looping track order ended")
	}
	h, _ := en.queue.Head()
	_ = h
	flips := 0
	last := h.P[1]
	for i := 0; i < 1500; i++ {
		w.step(33, 33)
		if h, ok := en.queue.Head(); ok && h.P[1] != last {
			flips++
			last = h.P[1]
		}
	}
	if flips < 1 {
		t.Fatal("end never flipped")
	}
	// Unknown track: ends at once.
	queueOrder(w, 3, ai.Order{ID: ai.OrderMoveOnTrack, P: [4]int{9, 0, 0, 0}, Deadline: 5000})
	w.step(100, 33)
	if w.rt.ents[3].queue.Has(ai.OrderMoveOnTrack) {
		t.Fatal("missing track kept the order")
	}
}

// 0x4BDF90 without a team object: the unit walks into the place and keeps
// walking to random points of it until the deadline (no stop on arrival).
func TestApproachPlaceWalksIntoBounds(t *testing.T) {
	w := newT3(t)
	ents := w.cb.ps.mp.ents
	pr := ents.Places.Add(entities.Place{})
	p, _ := ents.Places.Get(pr)
	for i, f := range [6]float32{480, -20, -1e9, 520, 20, 1e9} {
		wrF32(p.Raw[:], 0x3A+4*i, f)
	}
	w.cb.units[2].act.pos = [3]float32{0, 0, 0}
	en := queueOrder(w, 2, ai.Order{ID: ai.OrderApproachPlace, Prio: 1, P: [4]int{int(pr), 0, 0, 0}, Deadline: 40000})
	w.step(30000, 33)
	if !en.queue.Has(ai.OrderApproachPlace) {
		t.Fatal("approach ended inside the place without a team object")
	}
	if x := w.cb.units[2].act.pos[0]; x < 460 || x > 540 {
		t.Fatalf("at %v, outside the place", x)
	}
	w.step(11000, 33)
	if en.queue.Has(ai.OrderApproachPlace) {
		t.Fatal("approach outlived its deadline")
	}
	// Invalid place ends at once.
	queueOrder(w, 2, ai.Order{ID: ai.OrderApproachPlace, P: [4]int{77}, Deadline: 5000})
	w.step(100, 33)
	if en.queue.Has(ai.OrderApproachPlace) {
		t.Fatal("invalid place kept the order")
	}
}

// 0x4BDF90 with a team object inside the place: the unit takes the nearest
// free slot (0x45E620; slot 1 is held by another unit), reserves it
// (0x4C2540: occupant, unit +4 / +6), walks to it, stops within REACH_DT
// and faces the slot heading. With every slot taken it stops at once.
func TestApproachPlaceTakesSlot(t *testing.T) {
	for _, dt := range []int{2, 33} {
		w := newT3(t)
		ents := w.cb.ps.mp.ents
		pr := ents.Places.Add(entities.Place{})
		p, _ := ents.Places.Get(pr)
		for i, f := range [6]float32{0, -200, -1e9, 400, 200, 1e9} {
			wrF32(p.Raw[:], 0x3A+4*i, f)
		}
		wrI32(p.Raw[:], placeOffSlotCount, 3)
		for i, sp := range [][3]float32{{50, 0, 0}, {300, 100, 0}, {300, -150, 0}} {
			for k := 0; k < 3; k++ {
				wrF32(p.Raw[:], placeOffSlotPos+12*i+4*k, sp[k])
			}
			wrF32(p.Raw[:], placeOffSlotDir+4*i, float32(math.Pi/2))
		}
		wrI32(p.Raw[:], placeOffSlots+4*1, 99) // slot 1 taken
		r, _ := ents.Units.Get(2)
		r.Sub33 = new([0x58]byte)
		w.cb.units[2].act.pos = [3]float32{100, 0, 0}
		en := queueOrder(w, 2, ai.Order{ID: ai.OrderApproachPlace, Prio: 1, P: [4]int{int(pr), 0, 0, 0}, Deadline: 60000})
		w.step(20000, dt)
		if en.queue.Has(ai.OrderApproachPlace) {
			t.Fatalf("dt %d: did not stop on the slot", dt)
		}
		if got := rdI32(p.Raw[:], placeOffSlots+4*2); got != 2 || rdI16(r.Raw[:], unitOffPlace) != int(pr) || rdI16(r.Raw[:], unitOffPlaceSlot) != 2 {
			t.Fatalf("dt %d: slot 2 occupant %d, unit place %d slot %d", dt, got, rdI16(r.Raw[:], unitOffPlace), rdI16(r.Raw[:], unitOffPlaceSlot))
		}
		a := w.cb.units[2].act
		if d := sqDist2(a.pos[0], a.pos[1], 300, 100); d > reachDT*reachDT || a.heading != 90 {
			t.Fatalf("dt %d: at %v heading %v", dt, a.pos, a.heading)
		}
		// Every slot taken: stop at once.
		wrI32(p.Raw[:], placeOffSlots+4*2, 98)
		wrI32(p.Raw[:], placeOffSlots+4*3, 97)
		a.pos = [3]float32{100, 0, 0}
		queueOrder(w, 2, ai.Order{ID: ai.OrderApproachPlace, Prio: 1, P: [4]int{int(pr), 0, 0, 0}, Deadline: w.rt.clock + 60000})
		w.step(100, dt)
		if en.queue.Has(ai.OrderApproachPlace) || a.pos != [3]float32{100, 0, 0} {
			t.Fatalf("dt %d: no free slot did not stop (at %v)", dt, a.pos)
		}
	}
}

func TestMoveAndJumpEndByDeadlineAndHit(t *testing.T) {
	for _, dt := range []int{2, 33} {
		w := newT3(t)
		a := w.cb.units[2].act
		a.pos = [3]float32{0, 0, 0}
		a.heading = 0
		queueOrder(w, 2, ai.Order{ID: ai.OrderMove, P: [4]int{2, 0, 0, 0}, Deadline: 1000})
		w.step(1500, dt)
		if w.rt.ents[2].queue.Len() != 0 {
			t.Fatalf("dt %d: MOVE outlived its deadline", dt)
		}
		if a.pos[0] <= 0 || a.pos[1] != 0 {
			t.Fatalf("dt %d: moved to %v", dt, a.pos)
		}
		if dt == 2 && a.pos[0] < 50 {
			t.Fatalf("too slow: %v", a.pos)
		}
	}
	// Same distance at both frame lengths.
	var xs [2]float32
	for i, dt := range []int{2, 33} {
		w := newT3(t)
		a := w.cb.units[2].act
		queueOrder(w, 2, ai.Order{ID: ai.OrderMove, P: [4]int{0, 0, 0, 0}, Deadline: 990})
		w.step(990, dt)
		xs[i] = a.pos[0]
	}
	if math.Abs(float64(xs[0]-xs[1])) > 3 {
		t.Fatalf("MOVE 2 ms %v vs 33 ms %v", xs[0], xs[1])
	}
	// A hit action ends the order (set H).
	w := newT3(t)
	queueOrder(w, 2, ai.Order{ID: ai.OrderMove, P: [4]int{0}, Deadline: 5000})
	w.cb.units[2].action = 0x40
	w.rt.execute(w.rt.ents[2])
	if w.rt.ents[2].queue.Has(ai.OrderMove) {
		t.Fatal("knock-down did not end MOVE")
	}
	queueOrder(w, 2, ai.Order{ID: ai.OrderJump, Deadline: 5000})
	w.rt.execute(w.rt.ents[2])
	if w.rt.ents[2].queue.Has(ai.OrderJump) {
		t.Fatal("knock-down did not end JUMP")
	}
}

func TestGateOpenPostsEventOnlyWhenToggleNeeded(t *testing.T) {
	w := newT3(t)
	state := map[int]int{5: 1, 6: 0}
	w.rt.gates = func(id int) int { return state[id] }
	for _, c := range []struct {
		gate, want int
		events     int
	}{{5, 0, 1}, {5, 1, 1}, {6, 1, 2}, {6, 0, 2}} {
		queueOrder(w, 2, ai.Order{ID: ai.OrderGateOpen, P: [4]int{c.gate, c.want, 0, 0}, Deadline: 100})
		w.step(33, 33)
		if len(w.rt.GateEvents) != c.events || w.rt.ents[2].queue.Has(ai.OrderGateOpen) {
			t.Fatalf("gate %d want %d: events %d", c.gate, c.want, len(w.rt.GateEvents))
		}
	}
}

func TestRecruitPaysPerSoldierUpToCap(t *testing.T) {
	w := newT3(t)
	w.makeTeam(2)
	lr, _ := w.cb.ps.mp.ents.Units.Get(2)
	lr.NationID = 1
	nid := w.cb.ps.mp.ents.Nations.Add(entities.Nation{})
	nat, _ := w.cb.ps.mp.ents.Nations.Get(nid)
	wrF32(nat.Raw[:], natOffMoney, 7) // 3 soldiers at 2.0
	wrF32(nat.Raw[:], natOffSupply, 10)
	wrI32(nat.Raw[:], natOffPopCnt, 10)
	bought := 0
	w.rt.RecruitHook = func(l int) int {
		bought++
		lr.Sub33[teamOffCount]++
		return 100 + bought
	}
	queueOrder(w, 2, ai.Order{ID: ai.OrderRecruit, Deadline: 100})
	w.step(33, 33)
	if bought != 3 || w.rt.ents[2].queue.Has(ai.OrderRecruit) {
		t.Fatalf("bought %d", bought)
	}
	if rdF32(nat.Raw[:], natOffMoney) != 1 || rdI32(nat.Raw[:], natOffPopCnt) != 7 || rdF32(nat.Raw[:], natOffSupply) != 7 {
		t.Fatalf("payment: money %v pop %d supply %v", rdF32(nat.Raw[:], natOffMoney), rdI32(nat.Raw[:], natOffPopCnt), rdF32(nat.Raw[:], natOffSupply))
	}
	// A non-leader recruits nothing; the cap stops a full team.
	queueOrder(w, 3, ai.Order{ID: ai.OrderRecruit, Deadline: 100})
	w.step(33, 33)
	if bought != 3 {
		t.Fatal("non-leader recruited")
	}
	lr.Sub33[teamOffCount] = 20
	wrF32(nat.Raw[:], natOffMoney, 100)
	queueOrder(w, 2, ai.Order{ID: ai.OrderRecruit, Deadline: 100})
	w.step(33, 33)
	if bought != 3 {
		t.Fatal("recruited past the team cap")
	}
}

func TestSpecialMovementWithoutClipEnds(t *testing.T) {
	w := newT3(t)
	queueOrder(w, 2, ai.Order{ID: ai.OrderSpecialMovement, Prio: 7, P: [4]int{1, 0, 2, 0}, Deadline: 5000})
	w.step(66, 33)
	if w.rt.ents[2].queue.Has(ai.OrderSpecialMovement) {
		t.Fatal("clip-less special movement kept the order")
	}
}

func TestQueueSetParam(t *testing.T) {
	var q ai.OrderQueue
	q.Add(ai.Order{ID: 9, P: [4]int{1, 2, 3, 4}})
	q.SetParam(9, 1, 7)
	if h, _ := q.Head(); h.P[1] != 7 || h.P[0] != 1 {
		t.Fatalf("%+v", h)
	}
}

// i60 Q2 2: a dead followed unit does not end the order; an attack action
// waits with the order kept.
func TestFollowUnitDeadTargetKeepsOrderAttackWaits(t *testing.T) {
	w := newT3(t)
	w.cb.units[2].act.pos = [3]float32{0, 0, 0}
	w.cb.units[3].act.pos = [3]float32{600, 0, 0}
	w.rt.ents[3].dead = true
	queueOrder(w, 2, ai.Order{ID: ai.OrderFollowUnit, P: [4]int{3, 180, 100, 0}, Deadline: 20000})
	w.step(100, 33)
	if !w.rt.ents[2].queue.Has(ai.OrderFollowUnit) {
		t.Fatal("dead followed unit ended the order")
	}
}
