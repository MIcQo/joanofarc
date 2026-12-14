package engine

import (
	"math"
	"strings"

	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/rules"
)

// The INTERACT key in play (docs/ghidra/i36 3.1 / 3.3, i34 3.5, i31 4.1,
// i33 8.1): the hero controller 0x4343E0 runs, on action 0x11, the chain
// free-prisoner 0x43BEF0(100) -> talk 0x43BD40(100) -> bribe 0x43BE40(200) ->
// mount 0x43C210(100) -> item 0x43BC50(200); the first one that finds a
// target ends the chain. The item search sees the stage structures (gates,
// boxes) and the class-0xB ladders (ladder_play.go); the mount step is
// mount_play.go. When the chain finds nothing, 0x4343E0 runs the barrack
// and workshop openers 0x43BFE0 / 0x43C080 (facility_screens.go).

// Unit record fields of the interact flow.
const (
	unitOffPrisoner   = 0x2E1 // u8 prisoner state (0x432B90)
	unitOffPrisoner2  = 0x2E2
	unitOffInteractU  = 0x2E3 // i16 talk target (0x75D540)
	unitOffInteractI  = 0x2E5 // i16 refused gate
	unitOffTalkFlag   = 0x2E9 // i16 talkable (set_can_interact_flag 0x655E30)
	unitOffBribeFlag  = 0x2EB // i16 1 bribable, 2 bribed
	unitOffTierInt    = 0x104 // i32 ranking
	unitOffLevelI16   = 0x124 // i16 level
	interactItemR     = 200
	bribeCommRate     = 5  // GAMEPLAY.RES {UNIT} BRI_COMM (0xA3CD10, shipped 5) [C value, constant in the port]
	bribeCaptRate     = 10 // BRI_CAPT (0xA3CC54, shipped 10)
	bribeArcherFactor = 1.6
)

// interactStats are the interact globals: DAT_00A591C8 freed prisoners,
// DAT_00A591A9 / DAT_00A591AD bribes and their gold, DAT_00A591B5 the
// one-time "not enough gold" message latch.
type interactStats struct {
	Freed, Bribed, BribeGold int
	GoldMsg                  bool
	Talks, Items             int
	goldShort                bool // a refusal the HUD has not posted yet (hudRuntime.hireNotices)
}

// interact runs the INTERACT chain once; true when a target was found.
func (ps *playSession) interact() bool {
	sc := ps.mp.script
	if sc == nil {
		return false
	}
	if _, ok := sc.ents.Units.Get(ps.recno); !ok {
		return false
	}
	h, cands := ps.interactView()
	switch {
	case ps.freePrisoner(h, cands):
	case ps.talk(h, cands):
	case ps.bribe(h, cands):
	case ps.mountInteract(): // 0x43C210 mount / dismount (mount_play.go)
	case ps.interactItem(h):
	default:
		return ps.facilityScreens(h) // 0x43BFE0 / 0x43C080 (facility_screens.go)
	}
	return true
}

// interactView is the hero and the candidate units in world coordinates, in
// recno order [H: the original walks the hero's world-cell list].
func (ps *playSession) interactView() (interactHero, []interactUnit) {
	sc := ps.mp.script
	o := ps.mp.stage.Origin
	h := interactHero{Recno: int(ps.recno), Pos: [3]float32{o[0] + ps.pos[0], o[1] + ps.pos[1], ps.pos[2]},
		HeadingDeg: ps.heading, Controlled: int(ps.recno), Nation: int(ps.heroNation())}
	ws := sc.State()
	var out []interactUnit
	for i := 1; i <= sc.ents.Units.Slots(); i++ {
		u, ok := sc.ents.Units.Get(int32(i))
		if !ok {
			continue
		}
		c := interactUnit{Recno: i, Pos: [3]float32{u.X, u.Y, u.Z},
			Hidden:   rules.IsDead(u.HP, u.StateFlag),
			Talk:     int16(rdI16(u.Raw[:], unitOffTalkFlag)),
			Hire:     int16(rdI16(u.Raw[:], unitOffBribeFlag)),
			Prisoner: u.Raw[unitOffPrisoner] != 0,
		}
		if f, ok := ws.Units[i]; ok && c.Talk == 0 {
			c.Talk = int16(f.CanInteract) // the built-in keeps the flag in the world state
		}
		if ut, ok := sc.utypes.ByCode(unitCode(sc, u)); ok &&
			ut.Def.TriggerMask&interactTalkMask != 0 {
			c.TypeMask = interactTalkMask // 0x525080: TRIGGER_INTERACT sets +0x11C bit 0x200
		}
		c.Hostile = h.Nation != 0 && u.NationID != 0 && sc.Hostile(int(u.NationID), h.Nation) // 0x5094D0
		out = append(out, c)
	}
	return h, out
}

func (ps *playSession) stats() *interactStats {
	sc := ps.mp.script
	if sc.fac == nil {
		sc.fac = &facilityRuntime{}
	}
	return &sc.fac.stats
}

// freePrisoner is 0x43BEF0: the found prisoner gets its weapons back and
// leaves the prisoner state (0x5199B0 [H: the stored weapons are not
// re-created]), its orders are cancelled (0x528300), its sight becomes 2000
// and the freed counter DAT_00A591C8 grows.
func (ps *playSession) freePrisoner(h interactHero, cands []interactUnit) bool {
	t := prisonerTarget(h, cands)
	if t == 0 {
		return false
	}
	sc := ps.mp.script
	u, _ := sc.ents.Units.Get(int32(t))
	u.Raw[unitOffPrisoner], u.Raw[unitOffPrisoner2] = 0, 0
	wrI32(u.Raw[:], unitOffVision, freedVisionR)
	u.SyncFromRaw()
	if f, ok := sc.State().Units[t]; ok {
		f.Prisoner = 0
		sc.State().Units[t] = f
	}
	if ps.cb.cancelOrders != nil {
		ps.cb.cancelOrders(t)
	}
	ps.stats().Freed++
	return true
}

// talk is 0x43BD40: event 0x200 (sub 1, radius 100) to the talk target; the
// receiver accepts it with 0x505820 and the dispatcher 0x75D540 stores it in
// the hero's +0x2E3, which get_interact_unit_recno reads. The hero's shown
// flag +0x2ED (set by 0x442820 show, cleared by 0x41FCC0 hide) is not
// maintained by the port; the controlled hero is always shown, so it counts
// as set.
func (ps *playSession) talk(h interactHero, cands []interactUnit) bool {
	t := talkTarget(h, cands)
	if t <= 0 {
		return false
	}
	ps.stats().Talks++
	sc := ps.mp.script
	var dst [3]float32
	for _, c := range cands {
		if c.Recno == t {
			dst = c.Pos
		}
	}
	if acceptTalk(h, true, dst) {
		if u, ok := sc.ents.Units.Get(ps.recno); ok {
			putU16(u.Raw[:], unitOffInteractU, uint16(t))
			u.SyncFromRaw()
		}
	}
	return true
}

// bribeCost is the cost of 0x4E8500 (i33 8.1): f = (level - 21) / 10 + 1,
// at least 0.5; rate BRI_COMM below ranking 3 else BRI_CAPT; cost =
// ftol(float(HP * rate) * f); MER_EX_ARCHER(_CAPTAIN) pay ftol(cost * 1.6).
func bribeCost(level, tier, hp int, code string) int {
	f := float32(level-21)/10.0 + 1.0
	if f < 0.5 {
		f = 0.5
	}
	rate := bribeCommRate
	if tier >= 3 {
		rate = bribeCaptRate
	}
	cost := int(float32(hp*rate) * f)
	if strings.EqualFold(code, "MER_EX_ARCHER") || strings.EqualFold(code, "MER_EX_ARCHER_CAPTAIN") {
		cost = int(float64(cost) * bribeArcherFactor)
	}
	return cost
}

// bribe is 0x43BE40 -> 0x4E8500: the target found ends the chain even when
// the gold is short (one-time message). Paid: gold -= cost, the unit takes
// the hero's nation (0x509250), its orders are cancelled, +0x2EB = 2, the
// counters grow and the narrator line RTS_OTHER_NARRATOR_001 plays. Before
// the nation change (0x4E8500 l.67-126): the crew slot +0x384/+0x388 is
// released, 0x42FCB0 runs on the unit (or, for a team leader, on each
// member: they leave), the unit's targets +0x2D7/+0x2D9/+0x2DB are cleared
// and so are the +0x2D7 / +0x2DB of the units that point at it; a unit of
// ranking < 3 then joins the hero's team when it has room (0x448080 /
// 0x438F80). The slot release empties hand slot A and re-equips the unit's
// own weapons (0x50A480(0, 0, 0, 0) + 0x65B9B0, rearm). [PORT] the
// cell-list walk is taken over every unit. The actor is rebuilt (by the
// next script pass) to pick up the nation.
func (ps *playSession) bribe(h interactHero, cands []interactUnit) bool {
	t := hireTarget(h, cands)
	if t <= 0 {
		return false
	}
	sc := ps.mp.script
	u, ok := sc.ents.Units.Get(int32(t))
	if !ok || rdI16(u.Raw[:], unitOffBribeFlag) != 1 {
		return true
	}
	code := unitCode(sc, u)
	cost := bribeCost(rdI16(u.Raw[:], unitOffLevelI16), rdI32(u.Raw[:], unitOffTierInt), int(u.HP), code)
	st := ps.stats()
	ws := sc.State()
	if ws.Gold < cost {
		st.GoldMsg = true // 0x4E8500: one-time 0x4DD580(0,0) -> 0x4AD710 MESSAGE 2
		st.goldShort = true
		return true
	}
	if h.Nation == 0 || !sc.Hostile(int(u.NationID), h.Nation) {
		return true
	}
	ws.Gold -= cost
	ps.bribeDetach(t, u, h.Recno)
	u.NationID = int16(h.Nation)
	u.SyncToRaw()
	putU16(u.Raw[:], unitOffBribeFlag, 2)
	u.SyncFromRaw()
	ps.bribeJoin(t, u, h.Recno)
	if ps.ai != nil {
		ps.ai.interruptOrders(t) // 0x528300, then 0x4BB660 on a running order (0x4E8500 l.96-99)
	} else if ps.cb.cancelOrders != nil {
		ps.cb.cancelOrders(t)
	}
	st.Bribed++
	st.BribeGold += cost
	// B+0x219 count and B+0x21D cost sum, read by get_enemy_bribed_count /
	// get_enemy_bribed_cost and saved in section 4 [C i63 Q3.5].
	side := sc.Side()
	side.Set("bribed_count", side.Get("bribed_count")+1)
	side.Set("bribed_cost", side.Get("bribed_cost")+cost)
	ps.audioCode("RTS_OTHER_NARRATOR_001")
	sc.changes[int32(t)] = true
	return true
}

// bribeDetach is the clean-up of 0x4E8500 l.67-126 for the bribed unit t.
func (ps *playSession) bribeDetach(t int, u *entities.Unit, hero int) {
	sc := ps.mp.script
	if rdI32(u.Raw[:], unitOffAttEngine) != 0 && ps.ai != nil {
		ps.ai.releaseSlotLink(t)
		ps.ai.rearm(t)
	}
	if teamLeader(u) && u.Sub33 != nil {
		for _, m := range teamList(u.Sub33[:]) {
			if m != t {
				gscript.JoinTeam(sc.unitsHost, m, 0) // 0x42FCB0 on each member
			}
		}
	} else {
		gscript.JoinTeam(sc.unitsHost, t, 0)
	}
	putU16(u.Raw[:], unitOffTarget, 0)
	putU16(u.Raw[:], unitOffTarget+2, 0)
	putU16(u.Raw[:], unitOffTarget+4, 0)
	if ps.ai != nil {
		if en := ps.ai.ents[t]; en != nil {
			en.target, en.itemTarget, en.shot.unit = 0, 0, 0
		}
		for _, rec := range ps.cb.order {
			if en := ps.ai.ents[rec]; en != nil && rec != t {
				if en.target == t {
					en.target = 0
				}
				if en.shot.unit == t {
					en.shot.unit = 0
				}
			}
		}
	}
	for i := sc.ents.Units.Slots(); i >= 1; i-- {
		if o, ok := sc.ents.Units.Get(int32(i)); ok && i != t {
			if rdI16(o.Raw[:], unitOffTarget) == t {
				putU16(o.Raw[:], unitOffTarget, 0)
			}
			if rdI16(o.Raw[:], unitOffTarget+4) == t {
				putU16(o.Raw[:], unitOffTarget+4, 0)
			}
		}
	}
}

// bribeJoin is 0x4E8500 l.122-126, after the nation change: a unit of
// ranking < 3 joins the hero's team when it has room (0x448080 / 0x438F80).
func (ps *playSession) bribeJoin(t int, u *entities.Unit, hero int) {
	sc := ps.mp.script
	hr, ok := sc.ents.Units.Get(int32(hero))
	if !ok || rdI32(u.Raw[:], entities.UnitOffTier) >= 3 || !teamLeader(hr) || hr.Sub33 == nil {
		return
	}
	n := len(teamList(hr.Sub33[:]))
	capacity := 0x14
	if cu := ps.cb.get(hero); cu != nil {
		capacity = ps.cb.troopCapacity(cu, n)
	}
	if n < capacity {
		gscript.JoinTeam(sc.unitsHost, t, hero)
	}
}

// interactItem is 0x43BC50: 0x4D6320(200) over the structures, then event
// 0x200 (sub 1 [H: the posted arguments carry 1 in both flag slots]) to the
// item with the hero as operator. A gate still closed after the handler
// (locked, foreign or out of reach) is stored in the hero's +0x2E5 (i31 4.1).
func (ps *playSession) interactItem(h interactHero) bool {
	set := ps.cb.structs
	if set == nil && len(ps.cb.ladders) == 0 {
		return false
	}
	var items []interactItem
	for _, s := range setAll(set) {
		if s.Removed {
			continue
		}
		it := interactItem{Recno: s.ID, Pos: s.Pos, Class: s.Proto.Class, Nation: s.Nation,
			HP: int(s.MaxHP), State: int(s.State), YawDeg: float32(float64(s.Yaw) * 180 / math.Pi)}
		switch s.Proto.Class {
		case structure.ClassGate:
			it.Kind7E = 0x200 // +0x7E is 0x200 for every gate
			if s.Proto.Struction == structure.StructWoodDoor {
				it.TypeKind = 5
			}
		case structure.ClassBox:
			if s.Proto.OpenWithInteract {
				it.Kind7E = 0x200 // an OpenWithInteract box is interactable (0x489FB0) [C i53 r41, i57 row 28]
			}
		}
		items = append(items, it)
	}
	yaw := float64(ps.heading) * math.Pi / 180
	fwd := [3]float32{float32(math.Cos(yaw)), float32(math.Sin(yaw)), 0}
	items = mergeItems(items, ps.ladderCandidates()) // class 0xB ladders (ladder_play.go)
	t := interactItemTarget(h, fwd, items, interactItemR)
	if t <= 0 {
		return false
	}
	if _, ok := ps.ladderByRecno(t); ok {
		return ps.interactLadder(h, fwd, t)
	}
	if set == nil {
		return false
	}
	s := set.Get(t)
	if s == nil {
		return false
	}
	ps.stats().Items++
	set.Clock, set.HeroNation = ps.cb.clock, h.Nation
	op := &structure.Operator{ID: h.Recno, Shown: true, InCutScene: ps.cutActive(), Nation: h.Nation, Pos: h.Pos}
	set.Post(s, structure.Event{Kind: structure.EvInteract, Sub: 1, Op: op, Pos: s.Pos})
	if s.Proto.Class == structure.ClassGate && s.State == structure.GateClosed {
		if u, ok := ps.mp.script.ents.Units.Get(ps.recno); ok {
			putU16(u.Raw[:], unitOffInteractI, uint16(s.ID))
			u.SyncFromRaw()
		}
	}
	return true
}
