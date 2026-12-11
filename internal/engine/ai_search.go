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
	fromLeader int  // != 0: centre (and nearest metric) on the leader
	place      int  // second filter letter 'P': candidate must be inside it
	inPlace    bool // second letter is 'P'
	ang1, ang2 int  // reject |trunc(0x505960)| > ang1, |trunc(0x505B50)| > ang2; 0 off
	siege      bool // "S": hostile class-8 units instead of non-siege ones
}

// SearchEx is 0x6517C0 with all seven arguments. "E" and "S" honour
// fromLeader (search centre and distance metric move to the leader when the
// unit has one other than itself), the place letter 'P' (0x653F30 through
// PlaceReached) and the two angle limits. "T", "L" and "P" ignore the extra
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

// searchCentre is the stage position the search measures from.
func (rt *aiRuntime) searchCentre(me *aiEnt, fromLeader int) [3]float32 {
	if fromLeader != 0 {
		if l := rt.Leader(me.rec); l != 0 && l != me.rec {
			if le := rt.ents[l]; le != nil {
				return rt.stagePos(le)
			}
		}
	}
	return rt.stagePos(me)
}

// searchElevation is 0x505B50 -> 0x505BA0: the pitch from u to c in degrees,
// 90 when c is straight above or below (planar distance 0). The original
// measures from the unit's anchor point (0x4FEDB0); the stage position is
// used here [H].
func searchElevation(a, b [3]float32) float64 {
	h := math.Hypot(float64(b[0]-a[0]), float64(b[1]-a[1]))
	if h == 0 {
		return 90
	}
	return float64(wrap180(float32(math.Atan2(float64(b[2]-a[2]), h) * 180 / math.Pi)))
}

// searchAccept applies the place letter and the angle windows (common tail
// of 0x54B480's candidate loop).
func (rt *aiRuntime) searchAccept(me, c *aiEnt, o searchOpt) bool {
	if o.inPlace && !rt.PlaceReached(o.place, c.rec) {
		return false
	}
	if o.ang1 == 0 && o.ang2 == 0 {
		return true
	}
	a, b := rt.stagePos(me), rt.stagePos(c)
	if o.ang1 != 0 {
		// 0x505960: heading minus bearing, truncated toward zero (__ftol).
		rel := wrap180(rt.heading(me) - physics.HeadingTo(a, b))
		if iabs(int(rel)) > o.ang1 {
			return false
		}
	}
	if o.ang2 != 0 && iabs(int(searchElevation(a, b))) > o.ang2 {
		return false
	}
	return true
}

func iabs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func (rt *aiRuntime) searchKind(me, en *aiEnt, o searchOpt) bool {
	if en.rec == me.rec || en.dead || !rt.hostile(me, en) {
		return false
	}
	if o.siege {
		return en.class == rules.ClassSiege
	}
	return en.class != rules.ClassSiege
}

func (rt *aiRuntime) searchEnemy(me *aiEnt, r int, o searchOpt) int {
	ctr := rt.searchCentre(me, o.fromLeader)
	dist := func(en *aiEnt) float32 {
		p := rt.stagePos(en)
		return float32(math.Hypot(float64(p[0]-ctr[0]), float64(p[1]-ctr[1])))
	}
	if !o.siege {
		// The first E pass keeps the current target 96% of the time when it
		// still passes every filter.
		if t := rt.ents[me.target]; t != nil && rt.searchKind(me, t, o) && dist(t) <= float32(r) &&
			rt.searchAccept(me, t, o) && rt.Rand(100) < 96 {
			return t.rec
		}
	}
	var cs []candidate
	for rec, en := range rt.ents {
		if !rt.searchKind(me, en, o) {
			continue
		}
		d := dist(en)
		if d > float32(r) || !rt.searchAccept(me, en, o) {
			continue
		}
		c := candidate{ent: en, d: d, cls: en.class, tier: en.ranking}
		if cu := rt.cb.get(rec); cu != nil {
			c.hp, c.tier, c.cls = cu.hp, cu.tier, cu.class
		}
		cs = append(cs, c)
	}
	sort.Slice(cs, func(i, j int) bool {
		if cs[i].d != cs[j].d {
			return cs[i].d < cs[j].d
		}
		return cs[i].ent.rec < cs[j].ent.rec
	})
	if n := candidateCap(r); len(cs) > n {
		cs = cs[:n]
	}
	sort.Slice(cs, func(i, j int) bool { return cs[i].ent.rec < cs[j].ent.rec })
	mode := behaviourMode(me.behaviour)
	var best *candidate
	for i := range cs {
		c := &cs[i]
		if !o.siege && rt.los != nil && !rt.los(me, c.ent) {
			continue
		}
		if best == nil {
			best = c
			continue
		}
		better, pct := false, 51
		switch mode {
		case selNearest:
			better = c.d < best.d
		case selWeakest:
			better = c.hp < best.hp
		case selTier:
			better = c.tier > best.tier
		case selClass:
			better = isArcherClass(c.cls) && !isArcherClass(best.cls)
		case selRanking:
			better, pct = c.tier > best.tier || (c.tier == best.tier && c.d < best.d), 81
		}
		if better && rt.Rand(100) < pct {
			best = c
		}
	}
	if best == nil {
		return 0
	}
	return best.ent.rec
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
