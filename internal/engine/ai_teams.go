package engine

import (
	"encoding/binary"
	"math"
	"sort"

	"joanofarc/internal/ai"
	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
)

// M9 tranche T3: teams, leader, tasks and the formation slot table over the
// unit records [C docs/ghidra/i16-teams-hero-items.md G3]. The records are the
// source of truth (the script host builds the Sub33 team object, +0x31 group
// and +0x37 leader); this file only reads them and keeps the formation fields
// (leader object +0x38.., member +0x412..) up to date.

// Task record offsets (Q3.4); +0x2A5/+0x2AA/+0x2AE/+0x2B2 are entities consts.
const (
	unitOffTaskPrio = 0x2A9
	unitOffTaskP4   = 0x2B6

	// Member formation fields (0x4FA0F0): slot offset x, y, z, grid depth,
	// raw forward and lateral offsets.
	unitOffSlotX     = 0x412
	unitOffSlotY     = 0x416
	unitOffSlotZ     = 0x41A
	unitOffSlotDepth = 0x41E
	unitOffSlotFwd   = 0x422
	unitOffSlotLat   = 0x426

	// Leader object (Sub33) fields.
	teamOffCount  = 0x02
	teamOffMode   = 0x37
	teamOffAnchor = 0x38 // x, y, z (f32)
	teamOffAngle  = 0x44 // heading, radians
	teamOffPrev   = 0x48 // previous anchor x, y, z
	teamOffPrevA  = 0x54 // previous heading
)

func rdF32(b []byte, off int) float32 {
	return math.Float32frombits(binary.LittleEndian.Uint32(b[off:]))
}

func wrF32(b []byte, off int, v float32) {
	binary.LittleEndian.PutUint32(b[off:], math.Float32bits(v))
}

func rdI32(b []byte, off int) int { return int(int32(binary.LittleEndian.Uint32(b[off:]))) }

func wrI32(b []byte, off, v int) { binary.LittleEndian.PutUint32(b[off:], uint32(int32(v))) }

// rec is the unit record of u (nil when the runtime has no entity table or the
// unit is gone).
func (rt *aiRuntime) rec(u int) *entities.Unit {
	if rt.ps == nil || rt.ps.mp == nil || rt.ps.mp.ents == nil || u == 0 {
		return nil
	}
	r, ok := rt.ps.mp.ents.Units.Get(int32(u))
	if !ok {
		return nil
	}
	return r
}

// ---- leader and members ------------------------------------------------------

// Leader is 0x4216D0: the unit itself when it owns a team object, else the
// unit its +0x37 points at (0 when invalid).
func (rt *aiRuntime) Leader(u int) int {
	r := rt.rec(u)
	if r == nil {
		return 0
	}
	if teamLeader(r) {
		return u
	}
	l := rdI16(r.Raw[:], entities.UnitOffLeader)
	if l == 0 || rt.rec(l) == nil {
		return 0
	}
	return l
}

// teamList is the member recnos of a leader object (count byte at +2, i16
// recnos from +3).
func teamList(sub []byte) []int {
	n := int(int8(sub[teamOffCount]))
	var out []int
	for i := 0; i < n && 3+2*i+2 <= len(sub); i++ {
		out = append(out, int(int16(binary.LittleEndian.Uint16(sub[3+2*i:]))))
	}
	return out
}

// TeamMembers lists the live-record members of a leader (list order).
func (rt *aiRuntime) TeamMembers(l int) []int {
	r := rt.rec(l)
	if r == nil || r.Sub33 == nil {
		return nil
	}
	var out []int
	for _, m := range teamList(r.Sub33[:]) {
		if rt.rec(m) != nil {
			out = append(out, m)
		}
	}
	return out
}

// ---- tasks (Q3.4) -------------------------------------------------------------

// taskOf is the unit's own task record: id, params p1..p4.
func (rt *aiRuntime) taskOf(u int) (id int, p [4]int) {
	if r := rt.rec(u); r != nil {
		b := r.Raw[:]
		return rdI32(b, entities.UnitOffTask), [4]int{
			rdI32(b, entities.UnitOffTaskP1), rdI32(b, entities.UnitOffTaskP2),
			rdI32(b, entities.UnitOffTaskP3), rdI32(b, unitOffTaskP4)}
	}
	en := rt.get(u)
	return en.task, en.taskP
}

func (rt *aiRuntime) setTask(u, id int, prio int, p [4]int) {
	if r := rt.rec(u); r != nil {
		b := r.Raw[:]
		wrI32(b, entities.UnitOffTask, id)
		b[unitOffTaskPrio] = byte(prio)
		wrI32(b, entities.UnitOffTaskP1, p[0])
		wrI32(b, entities.UnitOffTaskP2, p[1])
		wrI32(b, entities.UnitOffTaskP3, p[2])
		wrI32(b, unitOffTaskP4, p[3])
		return
	}
	en := rt.get(u)
	en.task, en.taskP = id, p
}

// SetTaskPara writes parameter n (1..4) of the unit's own task (the crew
// kind rewrite of 0x535020 writes +0x2AE).
func (rt *aiRuntime) SetTaskPara(u, n, v int) {
	if n < 1 || n > 4 {
		return
	}
	id, p := rt.taskOf(u)
	p[n-1] = v
	prio := 1
	if r := rt.rec(u); r != nil {
		prio = int(int8(r.Raw[unitOffTaskPrio]))
	}
	rt.setTask(u, id, prio, p)
}

// FollowRadius is 0x6592C0(f): 0 for no or a gone unit, 200 without a team
// object, else 200 + 100*k where k is 1, 2, 3, 4, 5 for team sizes < 2, < 5,
// < 10, < 17, < 26 when the team mode byte +0x37 is 1 (0 otherwise or for
// larger teams).
func (rt *aiRuntime) FollowRadius(f int) int {
	if f == 0 || rt.ents[f] == nil { // record gone only, dead counts (i60 Q2 4)
		return 0
	}
	r := rt.rec(f)
	if r == nil || r.Sub33 == nil {
		return 200
	}
	sub := r.Sub33[:]
	k := 0
	if sub[teamOffMode] == 1 {
		switch n := int(int8(sub[teamOffCount])); {
		case n < 2:
			k = 1
		case n < 5:
			k = 2
		case n < 10:
			k = 3
		case n < 17:
			k = 4
		case n < 26:
			k = 5
		}
	}
	return 200 + 100*k
}

// RawTask is the unit's own task (+0x2A5).
func (rt *aiRuntime) RawTask(u int) int { id, _ := rt.taskOf(u); return id }

// Task is curr_task 0x6520D0: the own task, else the leader's unless that is
// RTS_MOVE_TO (12), which does not propagate.
func (rt *aiRuntime) Task(u int) int {
	if id := rt.RawTask(u); id != 0 {
		return id
	}
	l := rt.Leader(u)
	if l == 0 || l == u {
		return 0
	}
	if lt := rt.RawTask(l); lt != 12 {
		return lt
	}
	return 0
}

// TaskPara is get_curr_task_para 0x652190: parameter n (1..4) of the own task,
// else of the leader's.
func (rt *aiRuntime) TaskPara(u, n int) int {
	if n < 1 || n > 4 {
		return 0
	}
	if id, p := rt.taskOf(u); id != 0 {
		return p[n-1]
	}
	if l := rt.Leader(u); l != 0 && l != u {
		_, p := rt.taskOf(l)
		return p[n-1]
	}
	return 0
}

// EndTask is 0x652370: the unit's own task ends; a unit that only inherits
// ends its leader's.
func (rt *aiRuntime) EndTask(u int) {
	if id, _ := rt.taskOf(u); id != 0 {
		rt.setTask(u, 0, 1, [4]int{})
		return
	}
	if l := rt.Leader(u); l != 0 && l != u {
		rt.setTask(l, 0, 1, [4]int{})
	}
}

// GiveTask is give_task 0x6619D0 for the AI handlers (RETREAT's re-give in
// 0x545D50): the script host's path (0x527F10 validator, 0x527FB0 store,
// onTaskSet) when a mission script runs; otherwise the task is stored when
// the unit has none or a lower priority, and its orders are dropped
// (0x528300).
func (rt *aiRuntime) GiveTask(u, task, prio, p1, p2, p3, timeoutMs int) {
	if rt.ps != nil && rt.ps.mp != nil && rt.ps.mp.script != nil && rt.ps.mp.script.unitsHost != nil {
		rt.ps.mp.script.unitsHost.GiveTask(u, task, [5]int{prio, p1, p2, p3, timeoutMs}, false)
		return
	}
	if id, _ := rt.taskOf(u); id != 0 {
		if r := rt.rec(u); r == nil || int8(r.Raw[unitOffTaskPrio]) >= int8(prio) {
			return
		}
	}
	dl := 0
	if timeoutMs != 0 {
		dl = int(rt.clock) + timeoutMs
	}
	rt.cancelOrders(u)
	rt.setTask(u, task, prio, [4]int{p1, p2, p3, dl})
}

// ---- formation ----------------------------------------------------------------

// worldPos / worldHeadingRad give a unit's world position and heading (radians).
func (rt *aiRuntime) worldPos(u int) [3]float32 {
	x, y, z := rt.Pos(u)
	return [3]float32{x, y, z}
}

func (rt *aiRuntime) headingRad(u int) float64 {
	return float64(rt.heading(rt.get(u))) * math.Pi / 180
}

// slotWorldPos is 0x448870: the leader anchor plus the member offset; units
// outside a team (or leaders) use their own position.
func (rt *aiRuntime) slotWorldPos(u int) [3]float32 {
	own := rt.worldPos(u)
	r := rt.rec(u)
	l := rt.Leader(u)
	if r == nil || l == 0 || l == u {
		return own
	}
	lr := rt.rec(l)
	if lr == nil || lr.Sub33 == nil {
		return own
	}
	sub := lr.Sub33[:]
	return [3]float32{
		rdF32(sub, teamOffAnchor) + rdF32(r.Raw[:], unitOffSlotX),
		rdF32(sub, teamOffAnchor+4) + rdF32(r.Raw[:], unitOffSlotY),
		rdF32(sub, teamOffAnchor+8) + rdF32(r.Raw[:], unitOffSlotZ),
	}
}

func sqDist2(ax, ay, bx, by float32) float32 {
	dx, dy := ax-bx, ay-by
	return dx*dx + dy*dy
}

// updateFormation is 0x4FA0F0(this = leader object, recentre, mode 1): with
// recentre == false it returns unless the leader moved LD_FM_DT (400^2) from
// the stored anchor. It re-anchors on the leader and re-deals the grid slots
// to the members (greedy matching per class bucket). A leader on a place
// slot (0x4FA0F0 l.70-105: task 1 or 6 with the record's place +4 and slot
// +6 set and +4 == the task p1) re-anchors only on recentre, on the slot
// point (0x4C2470) and slot heading (0x4C24B0) instead of its own pose.
func (rt *aiRuntime) updateFormation(l int, recentre bool) {
	lr := rt.rec(l)
	if lr == nil || lr.Sub33 == nil {
		return
	}
	id, tp := rt.taskOf(l)
	if id == 12 { // RTS drives the anchor itself
		return
	}
	onSlot := false
	pl, ps := rdI16(lr.Raw[:], unitOffPlace), rdI16(lr.Raw[:], unitOffPlaceSlot)
	if (id == 1 || id == 6) && pl != 0 && ps != 0 && pl == tp[0] {
		if !recentre {
			return
		}
		onSlot = true
	}
	sub := lr.Sub33[:]
	n := int(int8(sub[teamOffCount]))
	if n <= 0 {
		return
	}
	lp := rt.worldPos(l)
	h := rt.headingRad(l)
	if onSlot {
		lp = rt.placeSlotPos(pl, ps)
		h = float64(rt.placeSlotHeading(pl, ps)) * math.Pi / 180
	}
	anchor := [2]float32{rdF32(sub, teamOffAnchor), rdF32(sub, teamOffAnchor+4)}
	var delta [2]float32
	switch {
	case recentre:
	case sqDist2(lp[0], lp[1], anchor[0], anchor[1]) >= ai.LDFmDT:
		px, py := ai.BehindPoint(rdF32(sub, teamOffPrev), rdF32(sub, teamOffPrev+4), float64(rdF32(sub, teamOffPrevA)), n)
		cx, cy := ai.BehindPoint(lp[0], lp[1], h, n)
		delta = [2]float32{cx - px, cy - py}
	default:
		return
	}
	wrF32(sub, teamOffAnchor, lp[0])
	wrF32(sub, teamOffAnchor+4, lp[1])
	wrF32(sub, teamOffAnchor+8, lp[2])
	wrF32(sub, teamOffAngle, float32(h))
	slots, depth := ai.FormationSlots(n, h)
	old := [2]float32{rdF32(sub, teamOffPrev), rdF32(sub, teamOffPrev+4)}
	var members []ai.SlotMember
	for _, m := range teamList(sub) {
		mr := rt.rec(m)
		if mr == nil {
			continue
		}
		class, x, y := rt.memberClassPos(m, mr)
		members = append(members, ai.SlotMember{
			Rec: m, Class: class, Alive: !rt.cbDead(m), X: x, Y: y,
			Fwd: rdF32(mr.Raw[:], unitOffSlotFwd), Lat: rdF32(mr.Raw[:], unitOffSlotLat),
			HasSlot: rdF32(mr.Raw[:], unitOffSlotDepth) != 0,
		})
	}
	for _, a := range ai.MatchSlots(members, slots, [2]float32{lp[0], lp[1]}, old, delta) { // slot world = NEW anchor + offset [C i16 Q3.2]
		mr := rt.rec(a.Rec)
		sl := slots[a.Slot]
		wrF32(mr.Raw[:], unitOffSlotX, sl.OffX)
		wrF32(mr.Raw[:], unitOffSlotY, sl.OffY)
		wrF32(mr.Raw[:], unitOffSlotZ, 0)
		wrF32(mr.Raw[:], unitOffSlotDepth, depth)
		wrF32(mr.Raw[:], unitOffSlotFwd, sl.Fwd)
		wrF32(mr.Raw[:], unitOffSlotLat, sl.Lat)
	}
	wrF32(lr.Raw[:], unitOffSlotDepth, depth)
	wrF32(lr.Raw[:], unitOffSlotFwd, 0)
	wrF32(lr.Raw[:], unitOffSlotLat, 0)
}

// cbDead is the combat death test, falling back to the entity HP when the
// combat sim does not know the unit.
func (rt *aiRuntime) cbDead(u int) bool {
	if rt.cb != nil {
		return rt.cb.deadRec(u)
	}
	return rt.get(u).dead
}

// formationSig identifies a team's membership; a change re-deals the slots
// (join, leave and disband call 0x4FA0F0(1,1)).
func teamSig(sub []byte) uint64 {
	h := uint64(14695981039346656037)
	for _, m := range teamList(sub) {
		h = (h ^ uint64(uint16(m))) * 1099511628211
	}
	return h ^ uint64(sub[teamOffCount])<<56
}

// updateFormations runs the per-frame formation refresh of every leader
// (0x52C490: recentre = 0, plus the re-deal on a membership change).
func (rt *aiRuntime) updateFormations() {
	if rt.ps == nil || rt.ps.mp == nil || rt.ps.mp.ents == nil {
		return
	}
	var leaders []int
	for rec := range rt.ents {
		if r := rt.rec(rec); r != nil && r.Sub33 != nil {
			leaders = append(leaders, rec)
		}
	}
	sort.Ints(leaders)
	for _, l := range leaders {
		en := rt.ents[l]
		sig := teamSig(rt.rec(l).Sub33[:])
		re := sig != en.teamSig || !en.teamInit
		en.teamSig, en.teamInit = sig, true
		rt.updateFormation(l, re)
	}
}

// freezePrevAnchor is the executor-side copy "previous := current" of
// 0x4BE770 when a member freezes its target.
func (rt *aiRuntime) freezePrevAnchor(l int) {
	lr := rt.rec(l)
	if lr == nil || lr.Sub33 == nil {
		return
	}
	sub := lr.Sub33[:]
	copy(sub[teamOffPrev:teamOffPrev+12], sub[teamOffAnchor:teamOffAnchor+12])
	copy(sub[teamOffPrevA:teamOffPrevA+4], sub[teamOffAngle:teamOffAngle+4])
}

// recruitOne buys one soldier for a leader through the script host: the
// highest-numbered infantry (ranking 0) type of the leader's race is spawned
// for the leader's nation, joins this leader (raised to its level) and stands
// at the leader's position plus its slot offset, facing the leader's heading
// (0x4C09A0). Returns the new recno, 0 when nothing could be made. The actor
// is created by the next script sync.
// recruitType finds the rank-0 type of the leader's race (0x4C09A0: the type is
// searched before any payment). ok is false when the type table or the leader
// type is unavailable.
func (rt *aiRuntime) recruitType(leader int) (typeID int, ok bool) {
	if rt.ps == nil || rt.ps.mp.script == nil {
		return 0, false
	}
	sc := rt.ps.mp.script
	lr := rt.rec(leader)
	if lr == nil || sc.utypes == nil {
		return 0, false
	}
	lt, found := sc.utypes.ByID(int(binary.LittleEndian.Uint16(lr.Raw[entities.UnitOffType:])))
	if !found {
		return 0, false
	}
	race := lt.Def.Raw["raceid"]
	for i := len(sc.utypes.Types) - 1; i >= 0; i-- {
		t := sc.utypes.Types[i]
		if t.Def.Raw["raceid"] == race && rankingID(t.Def.Raw["ranking"]) == 0 {
			return t.ID, true
		}
	}
	return 0, true
}

func (rt *aiRuntime) recruitOne(leader int) int {
	if rt.ps == nil {
		return 0
	}
	sc := rt.ps.mp.script
	lr := rt.rec(leader)
	typeID, ok := rt.recruitType(leader)
	if !ok || typeID == 0 || lr == nil {
		return 0
	}
	rec := sc.SpawnUnitByType(typeID, int(lr.NationID))
	if rec == 0 {
		return 0
	}
	gscript.JoinTeam(sc, rec, leader)
	nr := rt.rec(rec)
	if nr == nil || rdI16(nr.Raw[:], entities.UnitOffLeader) != leader {
		sc.DeleteUnit(rec) // the team was full or of another nation
		return 0
	}
	rt.updateFormation(leader, true)
	nr.X, nr.Y, nr.Z, nr.Heading = lr.X+rdF32(nr.Raw[:], unitOffSlotX), lr.Y+rdF32(nr.Raw[:], unitOffSlotY), lr.Z, lr.Heading
	nr.SyncToRaw()
	sc.changes[int32(rec)] = true
	return rec
}

// memberClassPos gives a team member's unit class and world position: a drawn
// unit uses its actor, a record-only unit (off stage or over the actor cap)
// its record position and the class of its type, so it competes for the slot
// nearest to where it really stands.
func (rt *aiRuntime) memberClassPos(m int, mr *entities.Unit) (class int, x, y float32) {
	if en := rt.ents[m]; en != nil && (en.act != nil || m == rt.hero) {
		p := rt.worldPos(m)
		return en.class, p[0], p[1]
	}
	class = 1
	if sc := rt.ps.mp.script; sc != nil && sc.utypes != nil {
		if ut, ok := sc.utypes.ByID(int(binary.LittleEndian.Uint16(mr.Raw[entities.UnitOffType:]))); ok {
			class = unitClassID(ut.Def.Raw["unitclass"])
		}
	}
	return class, mr.X, mr.Y
}
