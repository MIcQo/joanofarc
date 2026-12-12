package engine

import (
	"math"
	"sort"

	"joanofarc/internal/physics"
	"joanofarc/internal/rules"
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
func (rt *aiRuntime) SearchEx(u int, filter string, r, fromLeader, place, ang1, ang2 int) int {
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

// searchLOS is 0x560D80 behind the +0x339 test. +0x339 is taken as always
// set and rt.los == nil as a clear ray [H: no obstacle quads modelled].
func (rt *aiRuntime) searchLOS(me, c *aiEnt) bool {
	return rt.los == nil || rt.los(me, c)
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

// searchKeep is the 'E' keep pre-pass of 0x54B480 (i44 Q2). It reports
// whether the current target +0x2D7 is kept (the search then returns it
// without scanning). A target whose record is gone is left untouched; every
// other failure clears it. The 96% roll is drawn only after the alive and
// 3-D range tests pass; hostility, type mask and ang1 are not re-checked.
// The same-building and 'F'-operator rules are not modelled [H].
func (rt *aiRuntime) searchKeep(me *aiEnt, ctr [3]float32, r int, o searchOpt) bool {
	t := rt.ents[me.target]
	if me.target == 0 || t == nil {
		return false // 0x428B70 invalid: no clear
	}
	if t.dead || !(searchD2(ctr, rt.stagePos(t)) < float32(r*r)) || rt.Rand(100) >= 96 {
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
// ascending stands in for the grid cell / body list order of 0x5EF610 [H].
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
			// 'S': class 8 with type mask 0x40 (not modelled [H]) and LOS.
			if cls != rules.ClassSiege || !rt.searchLOS(me, c) {
				continue
			}
		} else {
			// 'E': LOS, 0x432B90 != 2 and type mask & 1 (not modelled [H]),
			// not class 8, not an 'F' operator (not modelled [H]), place only
			// when it exists.
			if !rt.searchLOS(me, c) || cls == rules.ClassSiege {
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

// SearchItem is 0x6519D0 (item search: "EC", "EGC", "EK"). The AI runtime
// has no item population (gates, walls, siege targets), so nothing is found
// [H]; before i34 these filters went through the unit search and returned
// enemy units.
func (rt *aiRuntime) SearchItem(u int, filter string, r int) int { return 0 }

// Item queries of the siege and archer item tasks. No item records are
// modelled by the AI runtime [H]: every item reads as invalid.
func (rt *aiRuntime) ItemDist(u, i int) int       { return 0 }
func (rt *aiRuntime) ItemClass(i int) int         { return 0 }
func (rt *aiRuntime) ItemHP(i int) int            { return 0 }
func (rt *aiRuntime) ItemSize(i int) int          { return 0 }
func (rt *aiRuntime) RotationToItem(u, i int) int { return 0 }
func (rt *aiRuntime) RelAngleItem(u, i int) int   { return 0 }
func (rt *aiRuntime) GateState(i int) int         { return rt.gateState(i) }
