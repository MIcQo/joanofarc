package engine

import (
	"math"
	"sort"
	"strings"
)

// searchPop is the mission population as the search_for_unit built-in sees it
// (0x54B480, i4 section 7, i44 Q2). Unit ids are recnos; 0 is "none".
type searchPop interface {
	Units() []int // every unit record, ascending
	Valid(u int) bool
	Dead(u int) bool
	Hidden(u int) bool // +0x114 == -1
	Pos(u int) (x, y, z float32)
	Class(u int) int
	Ranking(u int) int
	HP(u int) int // hp + extraHP*maxHP
	Behaviour(u int) int
	Target(u int) int
	SetTarget(u, t int) // +0x2D7 write of the 'E' search
	Leader(u int) int
	Hostile(a, b int) bool // 0x5094D0
	Friend(a, b int) bool  // 0x5095E0
	Main(u int) bool
	IsObject(u int) bool // +0x86 != 0
	PlaceValid(place int) bool
	InPlace(place, u int) bool
	LineOfSight(a, b int) bool // 0x560D80
	Angle1(u, c int) float64   // 0x505960 horizontal angle to c, degrees
	Angle2(u, c int) float64   // 0x505B50
	Rand(n int) int
}

// searchArgs are the script arguments after the unit (i4 section 7):
// search_for_unit(unit, filter, range, fromLeader, place, angle1, angle2).
type searchArgs struct {
	Filter     string
	Range      int
	FromLeader int
	Place      int
	Angle1     int
	Angle2     int
}

const searchDefaultRange = 1600 // 0x640

// searchForUnit is 0x54B480 over a generic population (i44 Q2). Only the
// first filter letter and a second letter 'P' (inside place, applied only
// when the place exists) matter; any other letters, "K" included, are
// ignored. The rules follow the AI search of ai_search.go:
//   - "T": the target +0x2D7 when its record exists (no dead test);
//   - 'E' keep pre-pass: a valid target that is alive, visible and 3-D
//     nearer than r draws rand(100) < 96, then passes the place letter, ang2
//     and line of sight: it is returned at once; any failure clears it;
//   - scan in Units() order: each candidate first needs d2 <= bestD (3-D from
//     the centre; bestD starts at r*r and shrinks to the chosen distance in
//     modes 1, 4, 5), then the letter filters, the citizen range
//     trunc(r/1.2) for r >= 400 and the angles; at most cap+1 candidates
//     pass (cap 2/5/10/20/100 by r);
//   - selection by +0x16B (1 nearest, 2 weakest, 3 tier, 4 class priority, 5
//     ranking) with the 51 % / 81 % replace rolls;
//   - 'E' then draws rand(100) < 51 and on success writes +0x2D7 = best.
//
// The live AI runtime answers 'E', 'S' and 'T' with searchEnemy instead
// (aiRuntime.SearchForUnitEx), which has the per-unit combat data.
func searchForUnit(pop searchPop, u int, a searchArgs) int {
	if !pop.Valid(u) {
		return 0
	}
	r := a.Range
	if r == 0 {
		r = searchDefaultRange
	}
	f := strings.ToUpper(a.Filter)
	var f0, f1 byte
	if len(f) > 0 {
		f0 = f[0]
	}
	if len(f) > 1 {
		f1 = f[1]
	}
	ux, uy, uz := pop.Pos(u)
	cx, cy, cz := ux, uy, uz
	fromLeader := false
	if a.FromLeader != 0 {
		if l := pop.Leader(u); l != 0 && l != u && pop.Valid(l) {
			cx, cy, cz = pop.Pos(l)
			fromLeader = true
		}
	}
	d2From := func(x, y, z float32, c int) float32 {
		px, py, pz := pop.Pos(c)
		dx, dy, dz := px-x, py-y, pz-z
		return dx*dx + dy*dy + dz*dz
	}
	alive := func(c int) bool { return c != 0 && pop.Valid(c) && !pop.Dead(c) }

	switch f0 {
	case 'T':
		if t := pop.Target(u); t != 0 && pop.Valid(t) {
			return t
		}
		return 0
	case 'L':
		l := pop.Leader(u)
		if l == 0 || l == u {
			return -1
		}
		if alive(l) && d2From(ux, uy, uz, l) <= float32(r*r) {
			return l
		}
		return 0
	case 'P':
		for _, c := range pop.Units() {
			if c != u && pop.Main(c) && alive(c) && d2From(cx, cy, cz, c) <= float32(r*r) {
				return c
			}
		}
		return 0
	}
	placeOK := func(c int) bool {
		return f1 != 'P' || !pop.PlaceValid(a.Place) || pop.InPlace(a.Place, c)
	}
	ang2Fails := func(c int) bool {
		return a.Angle2 != 0 && math.Abs(float64(int(pop.Angle2(u, c)))) > float64(a.Angle2)
	}

	if f0 == 'E' {
		if t := pop.Target(u); t != 0 && pop.Valid(t) {
			if !pop.Dead(t) && !pop.Hidden(t) && d2From(cx, cy, cz, t) < float32(r*r) && pop.Rand(100) < 96 &&
				(f1 != 'P' || pop.PlaceValid(a.Place) && pop.InPlace(a.Place, t)) && !ang2Fails(t) && pop.LineOfSight(u, t) {
				return t
			}
			pop.SetTarget(u, 0)
		}
	}

	letter := func(c int) bool {
		switch f0 {
		case 'E':
			return pop.Hostile(u, c) && pop.LineOfSight(u, c) && pop.Class(c) != 8
		case 'S':
			return pop.Hostile(u, c) && pop.Class(c) == 8 && pop.LineOfSight(u, c)
		case 'F':
			return pop.Friend(u, c)
		case 'O':
			return pop.IsObject(c)
		}
		return true
	}
	isArcher := func(c int) bool { cl := pop.Class(c); return cl == 5 || cl == 6 }

	mode := pop.Behaviour(u)
	bestD := float32(r * r)
	best, bestHP, bestTier, bestRank := 0, -1, -1, 0
	limit, n := candidateCap(r), 0
	for _, c := range pop.Units() {
		if n > limit {
			break
		}
		if c == u || !alive(c) || pop.Hidden(c) {
			continue
		}
		d2 := d2From(cx, cy, cz, c)
		if !(d2 <= bestD) || !letter(c) || !placeOK(c) {
			continue
		}
		rc := r
		if pop.Class(c) == 0 && r >= 400 {
			rc = int(float64(r) / 1.2) // double 1.2 at 0x9D7568, __ftol
		}
		rc2 := float32(rc * rc)
		if !(d2 <= rc2) {
			continue
		}
		if a.Angle1 != 0 && math.Abs(float64(int(pop.Angle1(u, c)))) > float64(a.Angle1) || ang2Fails(c) {
			continue
		}
		n++
		switch mode {
		case selWeakest:
			hp := pop.HP(c)
			if bestHP == -1 {
				best, bestHP = c, hp
			}
			if hp < bestHP && pop.Rand(100) < 51 {
				best, bestHP = c, hp
			}
		case selTier:
			tr := pop.Ranking(c)
			if bestTier == -1 {
				best, bestTier = c, tr
			}
			if tr > bestTier && pop.Rand(100) < 51 {
				best, bestTier = c, tr
			}
		case selRanking:
			rk := pop.Ranking(c) // 0x527790(type) [H: the unit's ranking]
			switch {
			case rc2 <= bestD || best == 0:
				bestD, best, bestRank = d2, c, rk
			case rk > bestRank:
				bestD, best, bestRank = d2, c, rk
			case rk == bestRank && d2 < bestD && pop.Rand(100) < 81:
				bestD, best, bestRank = d2, c, rk
			}
		case selClass:
			switch {
			case rc2 <= bestD || best == 0:
				bestD, best = d2, c
			case !isArcher(c) && isArcher(best):
				if d2 < bestD/2 {
					bestD, best = d2, c
				}
			case !isArcher(c) || isArcher(best):
				if d2 < bestD && pop.Rand(100) < 81 {
					bestD, best = d2, c
				}
			default:
				bestD, best = d2, c
			}
		default: // 1 nearest; the metric is from the unit itself
			if fromLeader {
				d2 = d2From(ux, uy, uz, c)
			}
			if rc2 <= bestD {
				bestD, best = d2, c
			}
			if d2 < bestD && pop.Rand(100) < 51 {
				bestD, best = d2, c
			}
		}
	}
	if f0 == 'E' && pop.Rand(100) < 51 {
		pop.SetTarget(u, best)
	}
	return best
}

// SearchForUnitEx is the full-argument host entry the script built-in uses
// (gscript.SearchHost) over the AI runtime's population. 'E', 'S' and 'T'
// run through the AI search (SearchEx / Search "T"), so a script search
// writes the same target +0x2D7 the AI reads (i48 2); the other letters use
// searchForUnit.
func (rt *aiRuntime) SearchForUnitEx(u int, filter string, rng, fromLeader, place, a1, a2 int) int {
	if filter != "" && rt.ents[u] != nil {
		switch filter[0] {
		case 'E', 'S':
			return rt.SearchEx(u, filter, rng, fromLeader, place, a1, a2)
		case 'T':
			return rt.Search(u, filter, rng)
		}
	}
	return searchForUnit(aiSearchPop{rt}, u, searchArgs{filter, rng, fromLeader, place, a1, a2})
}

// aiSearchPop adapts aiRuntime to searchPop.
type aiSearchPop struct{ rt *aiRuntime }

func (p aiSearchPop) Units() []int {
	out := make([]int, 0, len(p.rt.ents))
	for r := range p.rt.ents {
		out = append(out, r)
	}
	sort.Ints(out)
	return out
}
func (p aiSearchPop) Valid(u int) bool  { return p.rt.ents[u] != nil }
func (p aiSearchPop) Dead(u int) bool   { return p.rt.get(u).dead }
func (p aiSearchPop) Hidden(u int) bool { return false }
func (p aiSearchPop) Pos(u int) (x, y, z float32) {
	v := p.rt.stagePos(p.rt.get(u))
	return v[0], v[1], v[2]
}
func (p aiSearchPop) Class(u int) int   { return p.rt.get(u).class }
func (p aiSearchPop) Ranking(u int) int { return p.rt.get(u).ranking }
func (p aiSearchPop) HP(u int) int {
	if cu := p.rt.cb.get(u); cu != nil {
		return cu.hp
	}
	return 0
}
func (p aiSearchPop) Behaviour(u int) int       { return behaviourMode(p.rt.get(u).behaviour) }
func (p aiSearchPop) Target(u int) int          { return p.rt.get(u).target }
func (p aiSearchPop) SetTarget(u, t int)        { p.rt.get(u).target = t }
func (p aiSearchPop) PlaceValid(place int) bool { return p.rt.searchPlaceValid(place) }
func (p aiSearchPop) Leader(u int) int          { return p.rt.Leader(u) }
func (p aiSearchPop) Hostile(a, b int) bool     { return p.rt.hostile(p.rt.get(a), p.rt.get(b)) }
func (p aiSearchPop) Friend(a, b int) bool {
	return p.rt.nation(p.rt.get(a)) == p.rt.nation(p.rt.get(b))
}
func (p aiSearchPop) Main(u int) bool           { return u == p.rt.hero }
func (p aiSearchPop) IsObject(u int) bool       { return false }
func (p aiSearchPop) InPlace(place, u int) bool { return p.rt.PlaceReached(place, u) }
func (p aiSearchPop) LineOfSight(a, b int) bool { return p.rt.scriptLOS(a, b) }
func (p aiSearchPop) Angle1(u, c int) float64   { return 0 }
func (p aiSearchPop) Angle2(u, c int) float64   { return 0 }
func (p aiSearchPop) Rand(n int) int            { return p.rt.Rand(n) }
