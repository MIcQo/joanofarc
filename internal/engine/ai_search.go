package engine

import (
	"math"
	"sort"

	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/physics"
	"joanofarc/internal/rules"
	"joanofarc/internal/world"
)

// searchOpt carries the extra arguments of 0x6517C0 -> 0x54B480 used by the
// "E" / "S" unit searches (i4 section 7, i30e #45, FACTS 429).
type searchOpt struct {
	fromLeader int  // != 0: range gates measured from the leader (NEAREST still from self)
	place      int  // second filter letter 'P': candidate must be inside it
	inPlace    bool // second letter is 'P'
	ang1, ang2 int  // reject |trunc(0x505960)| > ang1, |trunc(0x505B50)| > ang2; 0 off
	siege      bool // "S": hostile class-8 units instead of non-siege ones
}

// SearchEx is 0x6517C0 with all seven arguments. "E" and "S" honour
// fromLeader (the range gates move to the leader when the unit has one other
// than itself; the NEAREST metric stays on the unit, i44 Q5), the place
// letter 'P' (only when the place exists) and the two angle limits. "T", "L" and "P" ignore the extra
// arguments [H: the original applies the leader centre to "P" too].
func (rt *aiRuntime) SearchEx(u int, filter string, r, fromLeader, place, ang1, ang2 int) (res int) {
	if rt.tr != nil {
		defer func() { rt.traceSearch(u, filter, r, fromLeader, ang1, res) }()
	}
	if filter == "" {
		return 0
	}
	switch filter[0] {
	case 'E', 'S':
		me := rt.get(u)
		o := searchOpt{fromLeader: fromLeader, place: place, ang1: ang1, ang2: ang2, siege: filter[0] == 'S'}
		o.inPlace = len(filter) > 1 && filter[1] == 'P'
		return rt.searchEnemy(me, searchRange(r), o)
	}
	return rt.Search(u, filter, r)
}

// searchCentre is the stage position the range gates measure from: the
// leader's when fromLeader is set and the unit has a leader other than
// itself (the second result then reports the leader centre is used).
func (rt *aiRuntime) searchCentre(me *aiEnt, fromLeader int) ([3]float32, bool) {
	if fromLeader != 0 {
		if l := rt.Leader(me.rec); l != 0 && l != me.rec {
			if le := rt.ents[l]; le != nil {
				return rt.stagePos(le), true
			}
		}
	}
	return rt.stagePos(me), false
}

// searchElevation is 0x505B50 -> 0x505BA0: the pitch from u to c in degrees,
// 90 when c is straight above or below (planar distance 0). Both ends are
// the unit positions: 0x4FEDB0 copies unit +0xE/+0x12/+0x16 and 0x505B50
// passes the target's +0xE (0x505B50, 0x505BA0, 0x4FEDB0, i50).
func searchElevation(a, b [3]float32) float64 {
	h := math.Hypot(float64(b[0]-a[0]), float64(b[1]-a[1]))
	if h == 0 {
		return 90
	}
	return float64(wrap180(float32(math.Atan2(float64(b[2]-a[2]), h) * 180 / math.Pi)))
}

func iabs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// searchD2 is the squared 3-D distance 0x60CC90 + length_sq, in float32.
func searchD2(a, b [3]float32) float32 {
	dx, dy, dz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	return dx*dx + dy*dy + dz*dz
}

// searchPlaceValid is 0x456CA0 == 0: the place record exists [S i44 Q2].
func (rt *aiRuntime) searchPlaceValid(place int) bool {
	_, _, ok := rt.placeBox(place)
	return ok
}

// searchInPlace is 0x456C70 + 0x60D5F0: c's world position lies inside the
// place's inclusive box.
func (rt *aiRuntime) searchInPlace(place int, c *aiEnt) bool {
	lo, hi, ok := rt.placeBox(place)
	if !ok {
		return false
	}
	p := rt.worldPos(c.rec)
	for i := 0; i < 3; i++ {
		if p[i] < lo[i] || p[i] > hi[i] {
			return false
		}
	}
	return true
}

// searchLOS is 0x560D80 behind the +0x339 test (searchRay, search_los.go).
// +0x339 is the searcher's sector / cell list owner, set by the position
// update 0x437770 and cleared only by the hide 0x47E300 (no actor) and
// 0x43EB10: a searcher with it 0 drops its target and accepts no candidate
// [C i57 row 22]. Every searcher of the port carries an actor inside the
// stage, so it is set. rt.los == nil (tests) is a clear ray.
func (rt *aiRuntime) searchLOS(me, c *aiEnt) bool {
	return rt.los == nil || rt.los(me, c)
}

// scriptLOS is the 0x560D80 test of the script search 0x54B480 between
// records a and b (units_world.go / search_unit.go). A record without an AI
// entity (the controlled hero) keeps a clear ray [PORT].
func (rt *aiRuntime) scriptLOS(a, b int) bool {
	ea, eb := rt.ents[a], rt.ents[b]
	if ea == nil || eb == nil {
		return true
	}
	return rt.searchLOS(ea, eb)
}

// searchAng1 / searchAng2 are the |trunc(0x505960)| > ang1 and
// |trunc(0x505B50)| > ang2 rejections, measured from the unit itself.
func (rt *aiRuntime) searchAng1Fails(me, c *aiEnt, ang1 int) bool {
	if ang1 == 0 {
		return false
	}
	rel := wrap180(rt.heading(me) - physics.HeadingTo(rt.stagePos(me), rt.stagePos(c)))
	return iabs(int(rel)) > ang1
}

func (rt *aiRuntime) searchAng2Fails(me, c *aiEnt, ang2 int) bool {
	return ang2 != 0 && iabs(int(searchElevation(rt.stagePos(me), rt.stagePos(c)))) > ang2
}

// searchFOperator is the 'F'-operator skip of 0x54B480 (l.155-163 keep
// pass, l.373-385 scan): c crews a valid engine (+0x384, 0x428B70) whose
// type kind +0x118 is 11 (BATTERING_RAM) on a slot whose kind byte
// type+0x1B9[+0x388] is 2 (usage F).
func (rt *aiRuntime) searchFOperator(c int) bool {
	r := rt.rec(c)
	if r == nil {
		return false
	}
	w := rdI32(r.Raw[:], unitOffAttEngine)
	if w == 0 || rt.rec(w) == nil {
		return false
	}
	d, ok := rt.engineDef(w)
	if !ok || specialKind(d.Raw["special"]) != 11 {
		return false
	}
	i := rdI32(r.Raw[:], unitOffAttIndex)
	return i >= 0 && i < len(d.AttachPoints) && slotKind(d.AttachPoints[i].Usage) == 2
}

// searchEFilter is the 'E' candidate filter of the 0x54B480 scan after
// hostility and LOS (l.350-385): prisoner byte +0x2E1 (0x432B90, dis
// 0x54C056: the candidate) != 2, type mask +0x11C & 1 (TRIGGER_ATTACK), not
// class 8 and not an 'F' operator. The same-building rule (l.318-340) is
// searchRoomSplit, applied to every candidate of the scan.
func (rt *aiRuntime) searchEFilter(c *aiEnt, cls int) bool {
	if c.noAtkTrig || cls == rules.ClassSiege {
		return false
	}
	if r := rt.rec(c.rec); r != nil && r.Raw[unitOffPrisoner] == 2 {
		return false
	}
	return !rt.searchFOperator(c.rec)
}

// searchKeep is the 'E' keep pre-pass of 0x54B480 (i44 Q2). It reports
// whether the current target +0x2D7 is kept (the search then returns it
// without scanning). A target whose record is gone is left untouched; every
// other failure clears it. The 96% roll is drawn only after the alive and
// 3-D range tests pass; hostility, type mask and ang1 are not re-checked.
// After the roll the same-building rule (l.140-154, searchRoomSplit) and the
// 'F'-operator rule (l.155-166) drop the target.
func (rt *aiRuntime) searchKeep(me *aiEnt, ctr [3]float32, r int, o searchOpt) bool {
	t := rt.ents[me.target]
	if me.target == 0 || t == nil {
		return false // 0x428B70 invalid: no clear
	}
	if t.dead || !(searchD2(ctr, rt.stagePos(t)) < float32(r*r)) || rt.Rand(100) >= 96 {
		me.target = 0
		return false
	}
	if rt.searchRoomSplit(me, t) || rt.searchFOperator(t.rec) {
		me.target = 0
		return false
	}
	if o.inPlace && (!rt.searchPlaceValid(o.place) || !rt.searchInPlace(o.place, t)) {
		me.target = 0
		return false
	}
	if rt.searchAng2Fails(me, t, o.ang2) || !rt.searchLOS(me, t) {
		me.target = 0
		return false
	}
	return true
}

// searchOrder lists every record the scan visits in a fixed order: recno
// ascending stands in for the grid cell / body list order of 0x5EF610 [H]
// (i57 r23).
//
// The sorted list is cached and rebuilt only when the set of records
// changed (same count and every cached record still present means the same
// set), so a scan neither allocates nor sorts per call. Callers only read it.
func (rt *aiRuntime) searchOrder() []int {
	if len(rt.order0) == len(rt.ents) {
		same := true
		for _, rec := range rt.order0 {
			if _, ok := rt.ents[rec]; !ok {
				same = false
				break
			}
		}
		if same {
			return rt.order0
		}
	}
	recs := make([]int, 0, len(rt.ents)) // fresh: an older list may still be iterated
	for rec := range rt.ents {
		recs = append(recs, rec)
	}
	sort.Ints(recs)
	rt.order0 = recs
	return recs
}

// searchEnemy is the 'E' / 'S' path of 0x54B480 (i44 Q2):
//   - 'E' first runs the keep pre-pass (searchKeep); a kept target is
//     returned after exactly one draw;
//   - the scan gates each candidate on d2 <= bestD (3-D, from the centre)
//     before LOS and the filters; bestD starts at r*r and shrinks to the
//     chosen distance in modes 1/4/5;
//   - at most cap+1 accepted candidates are visited, in iteration order;
//   - 'E' then draws rand(100) < 51 and on success writes +0x2D7 = best
//     (possibly 0); best is returned either way.
//
// 'S' has no pre-pass, no write and no final roll.
func (rt *aiRuntime) searchEnemy(me *aiEnt, r int, o searchOpt) int {
	ctr, fromLeader := rt.searchCentre(me, o.fromLeader)
	if !o.siege && rt.searchKeep(me, ctr, r, o) {
		return me.target
	}
	mode := behaviourMode(me.behaviour)
	bestD := float32(r * r)
	best, bestHP, bestTier, bestRank, bestCls := 0, -1, -1, 0, 0
	limit, n := candidateCap(r), 0
	for _, rec := range rt.searchOrder() {
		if n > limit {
			break
		}
		c := rt.ents[rec]
		// The scan's own alive test runs first and has no main-character
		// exemption: skip when HP +0x135 < 1 and +0x120 == 0, or body
		// +0x114 == -1 [C: 0x54B480 l.315-317]; the exemption inside
		// 0x5094D0 (l.352) is thus never reached for a dead unit.
		if rec == me.rec || c == nil || c.dead {
			continue
		}
		cp := rt.stagePos(c)
		d2 := searchD2(ctr, cp)
		if !(d2 <= bestD) {
			continue
		}
		if !rt.hostile(me, c) {
			continue
		}
		cls, hp, tier := c.class, 0, c.ranking
		if cu := rt.cb.get(rec); cu != nil {
			hp, tier, cls = cu.hp, cu.tier, cu.class
		}
		if o.siege {
			// 'S': class 8 with type mask +0x11C & 0x40 (TRIGGER_STONE_ATTACK:
			// CANNON, TREBUCHET, SIEGE_TOWER) and LOS [C 0x54B480 l.409-431].
			if cls != rules.ClassSiege || !c.stoneTrig || !rt.searchLOS(me, c) {
				continue
			}
		} else {
			// 'E': LOS, then searchEFilter (prisoner != 2, TRIGGER_ATTACK,
			// not class 8, not an 'F' operator), place only when it exists
			// (0x54B480 l.350-395).
			if !rt.searchLOS(me, c) || !rt.searchEFilter(c, cls) {
				continue
			}
			if o.inPlace && rt.searchPlaceValid(o.place) && !rt.searchInPlace(o.place, c) {
				continue
			}
		}
		rc := r
		if cls == rules.ClassCitizen && r >= 400 {
			rc = int(float64(r) / 1.2) // double 1.2 at 0x9D7568, __ftol
		}
		rc2 := float32(rc * rc)
		if !(d2 <= rc2) {
			continue
		}
		if rt.searchAng1Fails(me, c, o.ang1) || rt.searchAng2Fails(me, c, o.ang2) {
			continue
		}
		// The room rule runs before the distance test in the original (l.318-
		// 340); it draws nothing and has no side effect, so testing it last
		// skips the same candidates.
		if rt.searchRoomSplit(me, c) {
			continue
		}
		n++
		switch mode {
		case selNearest:
			if fromLeader {
				d2 = searchD2(rt.stagePos(me), cp) // metric from self
			}
			if rc2 <= bestD {
				bestD, best = d2, rec
			}
			if d2 < bestD && rt.Rand(100) < 51 {
				bestD, best = d2, rec
			}
		case selWeakest:
			if bestHP == -1 {
				best, bestHP = rec, hp
			}
			if hp < bestHP && rt.Rand(100) < 51 {
				best, bestHP = rec, hp
			}
		case selTier:
			if bestTier == -1 {
				best, bestTier = rec, tier
			}
			if tier > bestTier && rt.Rand(100) < 51 {
				best, bestTier = rec, tier
			}
		case selRanking:
			rk := tier // 0x527790(type) ranking [H: the unit's ranking/tier]
			switch {
			case rc2 <= bestD || best == 0:
				bestD, best, bestRank = d2, rec, rk
			case rk > bestRank:
				bestD, best, bestRank = d2, rec, rk
			case rk == bestRank && d2 < bestD && rt.Rand(100) < 81:
				bestD, best, bestRank = d2, rec, rk
			}
		case selClass:
			switch {
			case rc2 <= bestD || best == 0:
				bestD, best, bestCls = d2, rec, cls
			case !isArcherClass(cls) && isArcherClass(bestCls):
				if d2 < bestD/2 {
					bestD, best, bestCls = d2, rec, cls
				}
			case !isArcherClass(cls):
				if d2 < bestD && rt.Rand(100) < 81 {
					bestD, best, bestCls = d2, rec, cls
				}
			case isArcherClass(bestCls):
				if d2 < bestD && rt.Rand(100) < 81 {
					bestD, best, bestCls = d2, rec, cls
				}
			default:
				bestD, best, bestCls = d2, rec, cls
			}
		}
	}
	if !o.siege && rt.Rand(100) < 51 {
		me.target = best
	}
	return best
}

// SearchItem is 0x6519D0 with the third argument 0 (the AI tasks' "EC",
// "EGC", "EK" searches): SearchItemEx(u, filter, r, 0).
func (rt *aiRuntime) SearchItem(u int, filter string, r int) int {
	return rt.SearchItemEx(u, filter, r, 0)
}

// SearchItemEx is 0x6519D0(unit, filter, range, flag) -> 0x503680 (l.1-300)
// over the port's structures (gates, walls, kegs: the item records with a
// structure object):
//   - no world sector (+0x335) finds nothing [H: every placed unit has one];
//     'T' returns the current item target +0x2D9 when valid;
//   - the centre is the unit, or its leader when flag != 0 and the unit has
//     a leader other than itself (flag is then kept: the metric is from the
//     unit);
//   - 'E' keep pass, when +0x2D9 is a valid item of a hostile nation
//     (0x509590: nation 0 never): "EG?" keeps a gate within range (strict)
//     that is closed with HP ('C') or open ('O'); "EC" keeps a closed gate
//     with HP or a wall with HP; other 'E' filters keep any item within range
//     on rand(100) < 96, a wall only with HP;
//   - the scan: 'E' needs class 1 (gate), 4 (wall) or 0x12 (keg) and a
//     hostile nation; 'G' gates ('C' closed with HP, 'O' open), 'C' closed
//     gates with HP or walls with HP, 'W' walls with HP, 'K' kegs. 'F' needs
//     a nation friendly to the player (0x509670), 'G' gates, 'W' walls. Any
//     other first letter takes every item. Accepted items within range
//     (3-D, inclusive) are taken first-come, a nearer one replacing the best
//     on rand(100) < 51;
//   - 'E' ends with rand(100) < 51: the result is written to +0x2D9, unless
//     the current item target is valid and nothing was found.
//
// The item cells 0x429090 / lists 0x54F890 are visited in item recno order
// [H: the grid order is a run-time insertion order, as for the unit scan].
func (rt *aiRuntime) SearchItemEx(u int, filter string, r, flag int) int {
	me := rt.ents[u]
	if me == nil || me.dead || filter == "" || rt.cb == nil || rt.cb.structs == nil {
		return 0
	}
	if filter[0] == 'T' {
		if rt.structByID(me.itemTarget) != nil {
			return me.itemTarget
		}
		return 0
	}
	letter := func(i int) byte {
		if i < len(filter) {
			return filter[i]
		}
		return 0
	}
	ctr := rt.worldPos(u)
	if l := rt.Leader(u); flag != 0 && l != 0 && l != u {
		ctr = rt.worldPos(l)
	} else {
		flag = 0
	}
	r2 := float32(r * r)
	nation := rt.nation(me)
	hostile := func(n int) bool { return n != 0 && rt.ps.nationsHostile(nation, int16(n)) }
	gateClosedHP := func(s *structure.Structure) bool { return s.State == structure.GateClosed && s.HP > 0 }
	if cur := rt.structByID(me.itemTarget); cur != nil && filter[0] == 'E' && hostile(cur.Nation) {
		d2 := searchD2(ctr, cur.Pos)
		cls := cur.Proto.Class
		switch letter(1) {
		case 'G':
			if d2 < r2 && cls == structure.ClassGate &&
				(letter(2) == 'C' && gateClosedHP(cur) || letter(2) == 'O' && cur.State == structure.GateOpen) {
				return me.itemTarget
			}
		case 'C':
			if d2 < r2 && (cls == structure.ClassGate && gateClosedHP(cur) || cls == structure.ClassWall && cur.HP > 0) {
				return me.itemTarget
			}
		default:
			if d2 < r2 && rt.Rand(100) < 96 && (cls != structure.ClassWall || cur.HP > 0) {
				return me.itemTarget
			}
		}
	}
	best, bestD := 0, float32(-1)
	for _, s := range rt.itemOrder() {
		cls := s.Proto.Class
		switch filter[0] {
		case 'E':
			if cls != structure.ClassGate && cls != structure.ClassWall && cls != structure.ClassKeg || !hostile(s.Nation) {
				continue
			}
			switch letter(1) {
			case 'G':
				if cls != structure.ClassGate || letter(2) == 'C' && !gateClosedHP(s) || letter(2) == 'O' && s.State != structure.GateOpen {
					continue
				}
			case 'C':
				if !(cls == structure.ClassGate && gateClosedHP(s) || cls == structure.ClassWall && s.HP != 0) {
					continue
				}
			case 'W':
				if cls != structure.ClassWall || s.HP == 0 {
					continue
				}
			case 'K':
				if cls != structure.ClassKeg {
					continue
				}
			}
		case 'F':
			if !rt.itemFriendly(s.Nation) || letter(1) == 'G' && cls != structure.ClassGate || letter(1) == 'W' && cls != structure.ClassWall {
				continue
			}
		}
		d2 := searchD2(ctr, s.Pos)
		if !(d2 <= r2) {
			continue
		}
		if flag != 0 {
			d2 = searchD2(rt.worldPos(u), s.Pos)
		}
		if bestD == -1 {
			bestD, best = d2, s.ID
		}
		if d2 < bestD && rt.Rand(100) < 51 {
			bestD, best = d2, s.ID
		}
	}
	if filter[0] == 'E' && rt.Rand(100) < 51 {
		if rt.structByID(me.itemTarget) == nil || best != 0 {
			me.itemTarget = best
		}
	}
	return best
}

// itemFriendly is 0x509670: the item nation is the player's or allied to it
// (relation > 3) [H: allied read as "not hostile", nation 0 never].
func (rt *aiRuntime) itemFriendly(n int) bool {
	hn := rt.ps.heroNation()
	return n != 0 && hn != 0 && (int16(n) == hn || !rt.ps.nationsHostile(hn, int16(n)))
}

// itemOrder lists the live structures in item recno order (cached per
// structure count).
func (rt *aiRuntime) itemOrder() []*structure.Structure {
	all := rt.cb.structs.All()
	if len(rt.items0) != len(all) {
		rt.items0 = append(rt.items0[:0], all...)
		sort.Slice(rt.items0, func(i, j int) bool { return rt.items0[i].ID < rt.items0[j].ID })
	}
	out := rt.items1[:0]
	for _, s := range rt.items0 {
		if !s.Removed {
			out = append(out, s)
		}
	}
	rt.items1 = out
	return out
}

// Item queries of the siege and archer item tasks over the structures; an
// item without a live structure reads as invalid (0).

// ItemDist is 0x653060: the truncated 3-D distance from the unit to item
// +0x56, 0 when either is invalid.
func (rt *aiRuntime) ItemDist(u, i int) int {
	s := rt.structByID(i)
	if s == nil || rt.ents[u] == nil {
		return 0
	}
	return int(math.Sqrt(float64(searchD2(rt.worldPos(u), s.Pos))))
}

// ItemClass is item +0x4E (1 gate, 4 wall, 10 box, 0x12 keg), 0 invalid.
func (rt *aiRuntime) ItemClass(i int) int {
	if s := rt.structByID(i); s != nil {
		return s.Proto.Class
	}
	return 0
}

// ItemHP is the gate +0xC2 / wall +0xC6 HP of the item's structure object.
func (rt *aiRuntime) ItemHP(i int) int {
	if s := rt.structByID(i); s != nil {
		return int(s.HP)
	}
	return 0
}

// ItemSize is short(item type +0x24) of task 17 0x544690 (dis 0x5447E3 and
// 0x54496D: movswl 0x24(T), T = 0x425CE0(item +0xA) in the type table
// 0xA58F50). The .pro parser 0x4A0160 (l.364) stores +0x24 for every item
// class at the same place: the first value after the class block, followed by
// +0x26 (l.368) and +0x28. In all 819 shipped item .pro files that key is
// Width, followed by Height and Weight, so +0x24 is the .pro Width
// (Proto.Width, also read by the footprint test 0x41C5E0). The AI's item ids
// are the structure set (the SearchItemEx scan and the RTS kind 2 pick
// 0x44AC60: gate, wall, keg, box; the only shipped script poster of task 17,
// S4L1_tactic.sce, gives a gate recno), so every item the task can hold is
// covered; 0 when the item is not a live structure.
func (rt *aiRuntime) ItemSize(i int) int {
	if s := rt.structByID(i); s != nil && s.Proto != nil {
		return int(int16(s.Proto.Width))
	}
	return 0
}

// RotationToItem is 0x653000: ftol(heading - 0x5059B0) (dis 0x653023-
// 0x653041), the bearing to the item; the port's TURN takes the rotation
// from the heading, so the bearing minus the heading is returned (as
// RotationTo).
func (rt *aiRuntime) RotationToItem(u, i int) int {
	s := rt.structByID(i)
	if s == nil {
		return 0
	}
	en := rt.get(u)
	return int(wrap180(physics.HeadingTo(rt.stagePos(en), rt.structStage(s.Pos)) - rt.heading(en)))
}

// AimDiffItem is the aim test of 0x544690 (dis 0x544895-0x544913) [C]:
// a = ftol(heading_deg - rel) (0x653000), rel = wrap180(heading - bearing)
// (0x505A00, float32), then diff = round_half_away(frac(frac(a/360) -
// frac(heading_rad/2π)) * 360) (frac = modf, +1 when negative). 0 when the
// item is gone.
func (rt *aiRuntime) AimDiffItem(u, i int) int {
	s := rt.structByID(i)
	if s == nil {
		return 0
	}
	en := rt.get(u)
	h := rt.heading(en)
	rel := wrap180(h - physics.HeadingTo(rt.stagePos(en), rt.structStage(s.Pos)))
	return aimDiff(h, rel)
}

// aimDiff is the 0x544690 arithmetic for heading h (degrees) and the
// 0x505A00 relative angle rel (heading - bearing, degrees).
func aimDiff(h, rel float32) int {
	frac := func(v float64) float64 {
		_, f := math.Modf(v)
		if f < 0 {
			f++
		}
		return f
	}
	a := int32(h - rel) // 0x653000 __ftol
	hr := float64(h) * math.Pi / 180
	d := frac(frac(float64(a)/360)-frac(hr/(2*math.Pi))) * 360
	return int(math.Floor(d + 0.5)) // 0x590A20, d >= 0
}

// RelAngleItem is 0x65F0F0: ftol(0x5059B0), the item's angle relative to
// the facing; 0 when either is invalid.
func (rt *aiRuntime) RelAngleItem(u, i int) int {
	s := rt.structByID(i)
	if s == nil || rt.ents[u] == nil {
		return 0
	}
	en := rt.get(u)
	return int(wrap180(rt.heading(en) - physics.HeadingTo(rt.stagePos(en), rt.structStage(s.Pos))))
}

func (rt *aiRuntime) GateState(i int) int { return rt.gateState(i) }

// searchRoomExempt is local_20 of 0x54B480 (l.119-130): searchers of class
// 5 / 6, and class 8 of kind 4, 5, 6, 9, 10 or 12, skip the room rule.
func (rt *aiRuntime) searchRoomExempt(me *aiEnt) bool {
	cls := me.class
	if cu := rt.cb.get(me.rec); cu != nil {
		cls = cu.class
	}
	switch cls {
	case rules.ClassArcher, rules.ClassCrossbow:
		return true
	case rules.ClassSiege:
		if me.act == nil {
			return false
		}
		switch specialKind(me.act.unit.Raw["special"]) {
		case 4, 5, 6, 9, 10, 12:
			return true
		}
	}
	return false
}

// searchRoomSplit is the same-building rule of 0x54B480 (keep l.140-154,
// scan l.318-340) [C i55 Q1]: an AI searcher (+0x102 != 0: not the directly
// played hero) that is not exempt rejects a candidate whose walk-mesh
// polygon lies in another connected component (+0x70, NavMesh Room) of the
// same mesh. The polygons are the stored body polygons +0x20E (bodyPoly)
// [C i69 Q2]; the rule applies only when both bodies have a mesh +0x212 and
// a polygon and the meshes are the same one (bodies on two nodes skip it).
func (rt *aiRuntime) searchRoomSplit(me, c *aiEnt) bool {
	if me == nil || c == nil || rt.ps == nil || me.rec == int(rt.ps.recno) || rt.ps.mp == nil || rt.ps.mp.stage == nil {
		return false // the directly controlled unit has +0x102 == 0
	}
	if rt.searchRoomExempt(me) {
		return false
	}
	pa, na := rt.bodyPolyNav(me)
	if pa == nil || na == nil {
		return false
	}
	pb, nb := rt.bodyPolyNav(c)
	return pb != nil && nb == na && pa.Room != pb.Room
}

// bodyPolyNav is bodyPoly with the body's mesh +0x212.
func (rt *aiRuntime) bodyPolyNav(en *aiEnt) (*world.NavPoly, *world.NavMesh) {
	if en.act != nil {
		if p := rt.ps.mp.bodyPolygon(en.act); p != nil {
			return p, en.act.bodyNav
		}
		return nil, nil
	}
	cb := rt.ps.cb
	if cb == nil {
		return nil, nil
	}
	u := cb.units[en.rec]
	if u == nil {
		return nil, nil
	}
	nav, _ := cb.navAt(cb.pos(u))
	if p := cb.bodyPolygon(u, nav); p != nil {
		return p, nav
	}
	return nil, nil
}

// bodyPoly is the body polygon +0x20E of en: the stored one of a mission
// actor, else the one its combat unit keeps (the played hero: relocated by
// its substep check, physics.DisplaceBody, 0x6A45A0 -> 0x6AE610) [C i69 Q1].
func (rt *aiRuntime) bodyPoly(en *aiEnt) *world.NavPoly {
	if en.act != nil {
		return rt.ps.mp.bodyPolygon(en.act)
	}
	cb := rt.ps.cb
	if cb == nil {
		return nil
	}
	u := cb.units[en.rec]
	if u == nil {
		return nil
	}
	nav, _ := cb.navAt(cb.pos(u))
	return cb.bodyPolygon(u, nav)
}
