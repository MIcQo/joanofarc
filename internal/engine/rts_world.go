package engine

import (
	"sort"
	"strings"

	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/input"
	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
)

// The RTS right-click world (input.RTSWorld / input.RTSActionSink) and the
// task orders of 0x44F750 [C i56 Q4, FACTS i56 RTS kinds].

// RTSUnit is input.RTSWorld: what 0x44AC60 reads of a unit.
func (ps *playSession) RTSUnit(rec int32) (input.RTSUnitInfo, bool) {
	if ps == nil || ps.mp == nil || ps.mp.ents == nil {
		return input.RTSUnitInfo{}, false
	}
	u, ok := ps.mp.ents.Units.Get(rec)
	if !ok {
		return input.RTSUnitInfo{}, false
	}
	b := u.Raw[:]
	info := input.RTSUnitInfo{
		Alive:  !rules.IsDead(u.HP, u.StateFlag), // 0x42D0E0
		Leader: teamLeader(u),
		Level:  rdI32(b, entities.UnitOffTier),
		// 0x509400 is the nation record of +2 (0 for an invalid nation):
		// the same side is the same nation [S].
		Side:  int(ps.unitNation(rec, u.NationID)),
		Talk:  rdI16(b, unitOffTalkFlag) != 0,
		Crew:  rdI16(b, 0x38C) != 0,
		Group: int16(rdI16(b, entities.UnitOffTeam)),
		Pos:   [3]float32{rdF32(b, entities.UnitOffPosX), rdF32(b, entities.UnitOffPosY), rdF32(b, entities.UnitOffPosZ)},
	}
	if ps.cb != nil && ps.cb.ps != nil {
		info.Alive = !ps.cb.deadRec(int(rec)) // the combat state first
	}
	if a := ps.mp.actorByRecno(rec); a != nil {
		info.Pos = a.pos
	} else if rec == ps.recno {
		info.Pos = ps.pos
	}
	if sc := ps.mp.script; sc != nil && sc.unitsHost != nil && sc.unitsHost.utypes != nil {
		if ut, ok := sc.unitsHost.utypes.ByID(unitTypeID(u)); ok {
			info.Class = unitClassID(ut.Def.Raw["unitclass"])
			switch strings.ToUpper(ut.Code) {
			case "ENGLISH_LIGHT_INFANTRY", "FRENCH_LIGHT_INFANTRY", "MER_LIGHT_INFANTRY": // 0x5270B0
				info.LightInfantry = true
			}
			if info.Crew {
				info.CrewOpen = !ps.crewRowsFull(int(rec), ut.Def.AttachPoints, 1) || !ps.crewRowsFull(int(rec), ut.Def.AttachPoints, 2)
			}
		}
	}
	return info, true
}

// ControlledHero is input.RTSWorld: ctl[0].
func (ps *playSession) ControlledHero() int32 { return ps.recno }

// crewRowsFull is 0x50D550(mask) [C dq]: true when the engine has rows of
// the role mask and every one has an occupant (+0x378 slot > 0); false on
// the first empty such row (walked from the last) or when no row matches.
func (ps *playSession) crewRowsFull(rec int, pts []resources.UnitAttachPoint, mask uint8) bool {
	var occ []int
	if sc := ps.mp.script; sc != nil {
		if a := sc.Side().Attach[rec]; a != nil {
			occ = a.Occ
		}
	}
	n := 0
	for i := len(pts) - 1; i >= 0; i-- {
		if slotKind(pts[i].Usage)&mask == 0 {
			continue
		}
		n++
		if i >= len(occ) || occ[i] <= 0 {
			return false
		}
	}
	return n > 0
}

// RTSAction is input.RTSActionSink: the right-click kinds that are no task
// order.
func (ps *playSession) RTSAction(o input.OrderRequest) bool {
	switch o.Kind {
	case input.RTSKindTalk:
		return ps.rtsTalk(o)
	case input.RTSKindJoin:
		return ps.rtsJoin(o)
	case input.RTSKindNone:
		// Cursor CASSTO00 and a refusal voice only. [PORT] the voice lines
		// (RTS + name + 015 / RTS_LTINF_0 + rand(0xB,0xD)) are not played.
		return true
	}
	return false
}

// rtsTalk is kind 0xB, 0x452720: event 0x4EEF00(0x200, sub 1, radius 100)
// from the leader, the same call as the INTERACT talk 0x43BD40 [C i57 row
// 20]. The receiver's acceptor 0x505820 still applies (acceptTalk: source
// shown, source the controlled hero, distance^2 <= 10000, relative angle in
// [-90, 90]); only then does the source's +0x2E3 take the target.
func (ps *playSession) rtsTalk(o input.OrderRequest) bool {
	sc := ps.mp.script
	if sc == nil || len(o.Units) == 0 {
		return false
	}
	u, ok := sc.ents.Units.Get(o.Units[0])
	if !ok {
		return false
	}
	ps.stats().Talks++
	src := interactHero{Recno: int(o.Units[0]), Controlled: int(ps.recno)}
	if o.Units[0] == ps.recno {
		org := ps.mp.stage.Origin
		src.Pos, src.HeadingDeg = [3]float32{org[0] + ps.pos[0], org[1] + ps.pos[1], ps.pos[2]}, ps.heading
	}
	dst, ok := ps.unitWorldPos(int(o.Target))
	if !ok || !acceptTalk(src, true, dst) {
		return true // the event is posted; the receiver refuses it
	}
	putU16(u.Raw[:], unitOffInteractU, uint16(o.Target))
	u.SyncFromRaw()
	return true
}

// unitWorldPos is the world position of unit record rec: its combat body
// when drawn, else the record position.
func (ps *playSession) unitWorldPos(rec int) ([3]float32, bool) {
	if ps.mp == nil || ps.mp.stage == nil {
		return [3]float32{}, false
	}
	org := ps.mp.stage.Origin
	if ps.cb != nil {
		if cu := ps.cb.get(rec); cu != nil {
			p := ps.cb.pos(cu)
			return [3]float32{org[0] + p[0], org[1] + p[1], p[2]}, true
		}
	}
	if u, ok := ps.mp.ents.Units.Get(int32(rec)); ok {
		return [3]float32{u.X, u.Y, u.Z}, true
	}
	return [3]float32{}, false
}

// rtsJoin is kind 7, the squad branch of 0x44F750: the candidates join the
// target leader's squad (0x438F80) nearest first when the capacity 0x448080
// holds the candidates plus the members. [PORT] over capacity the original
// pauses and opens the drop dialog 0x4DE530; the port refuses the order.
func (ps *playSession) rtsJoin(o input.OrderRequest) bool {
	sc := ps.mp.script
	if sc == nil || sc.unitsHost == nil || len(o.Units) == 0 {
		return false
	}
	lead, ok := sc.ents.Units.Get(o.Target)
	if !ok || lead.Sub33 == nil {
		return false
	}
	members := len(teamList(lead.Sub33[:]))
	capacity := 0x14
	if cu := ps.cb.get(int(o.Target)); cu != nil {
		capacity = ps.cb.troopCapacity(cu, members)
	}
	if capacity < len(o.Units)+members {
		return false
	}
	tp, _ := ps.RTSUnit(o.Target)
	units := append([]int32(nil), o.Units...)
	d2 := func(rec int32) float32 {
		p, _ := ps.RTSUnit(rec)
		dx, dy, dz := p.Pos[0]-tp.Pos[0], p.Pos[1]-tp.Pos[1], p.Pos[2]-tp.Pos[2]
		return dx*dx + dy*dy + dz*dz
	}
	sort.SliceStable(units, func(i, j int) bool { return d2(units[i]) < d2(units[j]) })
	for _, rec := range units {
		gscript.JoinTeam(sc.unitsHost, int(rec), int(o.Target))
	}
	return true
}

// rtsTask gives a selected unit an RTS task record (0x4E4520(task, prio + 1,
// p1, p2, 0, 0) then 0x527FB0) [C 0x44F750 l.363, 536-540: the priority is
// the unit's task priority +0x2A9 plus one, so it always replaces the
// current task]. false when the unit has no record or is a prisoner.
func (ps *playSession) rtsTask(rec int32, task, p1, p2 int) bool {
	sc := ps.mp.script
	if sc == nil || sc.unitsHost == nil {
		return false
	}
	u, ok := sc.ents.Units.Get(rec)
	if !ok {
		return false
	}
	prio := int(int8(u.Raw[unitOffTaskPrio])) + 1
	return sc.unitsHost.storeTask(int(rec), task, prio, [3]int{p1, p2, 0}, 0)
}

// rtsCrew is kind 6 per light infantry (0x44F750 l.440-545): the old engine
// link goes, the unit leaves its squad (0x42FCB0) and takes task 15 on the
// engine with p2 = 1 when the pusher rows (mask 1) are full. [PORT] the
// eviction of non-selected crew is not modelled.
func (ps *playSession) rtsCrew(rec int32, engine int32) bool {
	sc := ps.mp.script
	if sc == nil || sc.unitsHost == nil {
		return false
	}
	if ps.ai != nil {
		ps.ai.releaseSlotLink(int(rec))
	}
	gscript.JoinTeam(sc.unitsHost, int(rec), 0)
	p2 := 0
	if e, ok := sc.ents.Units.Get(engine); ok && sc.unitsHost.utypes != nil {
		if ut, ok := sc.unitsHost.utypes.ByID(unitTypeID(e)); ok && ps.crewRowsFull(int(engine), ut.Def.AttachPoints, 1) {
			p2 = 1
		}
	}
	return ps.rtsTask(rec, input.TaskLargeWeaponPush, int(engine), p2)
}
