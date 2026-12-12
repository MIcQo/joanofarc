package engine

import (
	"math"
	"strings"

	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/rules"
)

// The INTERACT key in play (docs/ghidra/i36 3.1 / 3.3, i34 3.5, i31 4.1,
// i33 8.1): the hero controller 0x4343E0 runs, on action 0x11, the chain
// free-prisoner 0x43BEF0(100) -> talk 0x43BD40(100) -> bribe 0x43BE40(200) ->
// mount 0x43C210(100) -> item 0x43BC50(200); the first one that finds a
// target ends the chain. The item search sees the stage structures (gates,
// boxes) and the class-0xB ladders (ladder_play.go); the mount step is
// mount_play.go. [H] The dismount fallback (0x43BFE0 / 0x43C080 place
// prompts) is not ported.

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
			strings.Contains(strings.ToUpper(ut.Def.Raw["triggertype"]), "TRIGGER_INTERACT") {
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
// the hero's +0x2E3, which get_interact_unit_recno reads. [H] the hero's
// shown flag +0x2ED is not maintained by the port; it counts as set.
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
// counters grow and the narrator line RTS_OTHER_NARRATOR_001 plays. [H] not
// ported: the crew-slot release, the members' 0x42FCB0, the +0x2D7..+0x2DB
// target clean-up and joining the hero's team; the actor is rebuilt (by the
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
		st.GoldMsg = true // [H] the attention message 0x4DD580 / 0x4AD710 is not shown
		return true
	}
	if h.Nation == 0 || !sc.Hostile(int(u.NationID), h.Nation) {
		return true
	}
	ws.Gold -= cost
	u.NationID = int16(h.Nation)
	u.SyncToRaw()
	putU16(u.Raw[:], unitOffBribeFlag, 2)
	u.SyncFromRaw()
	if ps.cb.cancelOrders != nil {
		ps.cb.cancelOrders(t)
	}
	st.Bribed++
	st.BribeGold += cost
	ps.audioCode("RTS_OTHER_NARRATOR_001")
	sc.changes[int32(t)] = true
	return true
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
				it.Kind7E = 0x200 // [H] an OpenWithInteract box is interactable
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
