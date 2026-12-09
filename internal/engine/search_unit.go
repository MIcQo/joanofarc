package engine

import (
	"math"
	"sort"
	"strings"
)

// searchPop is the mission population as the search_for_unit built-in sees it
// (0x54B480, i4 section 7). Unit ids are recnos; 0 is "none".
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
	Leader(u int) int
	Hostile(a, b int) bool // 0x5094D0
	Friend(a, b int) bool  // 0x5095E0
	Main(u int) bool
	IsObject(u int) bool // +0x86 != 0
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

// searchForUnit is 0x54B480. Only the first filter letter and a second letter
// 'P' (inside place) matter; any other letters, "K" included, are ignored. The
// spatial-grid candidate-count cap is not modelled (all units in the box are
// visited).
func searchForUnit(pop searchPop, u int, a searchArgs) int {
	if !pop.Valid(u) {
		return 0
	}
	rng := a.Range
	if rng == 0 {
		rng = searchDefaultRange
	}
	f := strings.ToUpper(a.Filter)
	var f0, f1 byte
	if len(f) > 0 {
		f0 = f[0]
	}
	if len(f) > 1 {
		f1 = f[1]
	}
	cx, cy, _ := pop.Pos(u)
	if a.FromLeader != 0 {
		if l := pop.Leader(u); l != 0 && l != u && pop.Valid(l) {
			cx, cy, _ = pop.Pos(l)
		}
	}
	dist := func(c int) float64 {
		x, y, _ := pop.Pos(c)
		return math.Hypot(float64(x-cx), float64(y-cy))
	}
	inRange := func(c int) bool {
		x, y, _ := pop.Pos(c)
		return math.Abs(float64(x-cx)) <= float64(rng) && math.Abs(float64(y-cy)) <= float64(rng)
	}
	alive := func(c int) bool { return c != 0 && pop.Valid(c) && !pop.Dead(c) }

	switch f0 {
	case 'T':
		if t := pop.Target(u); alive(t) {
			return t
		}
		return 0
	case 'L':
		l := pop.Leader(u)
		if l == 0 || l == u {
			return -1
		}
		if alive(l) && dist(l) <= float64(rng) {
			return l
		}
		return 0
	case 'P':
		for _, c := range pop.Units() {
			if c != u && pop.Main(c) && alive(c) && inRange(c) {
				return c
			}
		}
		return 0
	}

	accept := func(c int) bool {
		if c == u || !alive(c) || pop.Hidden(c) || !inRange(c) {
			return false
		}
		switch f0 {
		case 'E':
			if !pop.Hostile(u, c) || pop.Class(c) == 8 || !pop.LineOfSight(u, c) {
				return false
			}
		case 'S':
			if !pop.Hostile(u, c) || pop.Class(c) != 8 {
				return false
			}
		case 'F':
			if !pop.Friend(u, c) {
				return false
			}
		case 'O':
			if !pop.IsObject(c) {
				return false
			}
		}
		if f1 == 'P' && !pop.InPlace(a.Place, c) {
			return false
		}
		if a.Angle1 != 0 && math.Abs(pop.Angle1(u, c)) > float64(a.Angle1) {
			return false
		}
		if a.Angle2 != 0 && math.Abs(pop.Angle2(u, c)) > float64(a.Angle2) {
			return false
		}
		return true
	}

	// Stickiness: the first enemy pass keeps the current target 96% of the time.
	if f0 == 'E' {
		if t := pop.Target(u); alive(t) && accept(t) && pop.Rand(100) < 96 {
			return t
		}
	}

	best, bestD := 0, 0.0
	for _, c := range pop.Units() {
		if !accept(c) {
			continue
		}
		d := dist(c)
		if best == 0 {
			best, bestD = c, d
			continue
		}
		var better bool
		switch pop.Behaviour(u) {
		case 2: // weakest
			better = pop.HP(c) < pop.HP(best)
		case 3: // highest tier
			better = pop.Ranking(c) > pop.Ranking(best)
		case 4: // class priority (5/6 preferred)
			pc, pb := pop.Class(c) == 5 || pop.Class(c) == 6, pop.Class(best) == 5 || pop.Class(best) == 6
			better = pc && !pb
		case 5: // ranking priority then nearest
			better = pop.Ranking(c) > pop.Ranking(best) || pop.Ranking(c) == pop.Ranking(best) && d < bestD
		default: // 1 nearest
			better = d < bestD
		}
		if !better {
			continue
		}
		pct := 51
		if pop.Behaviour(u) == 5 {
			pct = 81
		}
		if pop.Rand(100) < pct {
			best, bestD = c, d
		}
	}
	return best
}

// SearchForUnitEx is the full-argument host entry the script built-in uses
// (gscript.SearchHost) over the AI runtime's population.
func (rt *aiRuntime) SearchForUnitEx(u int, filter string, rng, fromLeader, place, a1, a2 int) int {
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
func (p aiSearchPop) Valid(u int) bool            { return p.rt.ents[u] != nil }
func (p aiSearchPop) Dead(u int) bool             { return p.rt.get(u).dead }
func (p aiSearchPop) Hidden(u int) bool           { return false }
func (p aiSearchPop) Pos(u int) (x, y, z float32) { return p.rt.Pos(u) }
func (p aiSearchPop) Class(u int) int             { return p.rt.get(u).class }
func (p aiSearchPop) Ranking(u int) int           { return p.rt.get(u).ranking }
func (p aiSearchPop) HP(u int) int {
	if cu := p.rt.cb.get(u); cu != nil {
		return cu.hp
	}
	return 0
}
func (p aiSearchPop) Behaviour(u int) int {
	switch strings.ToUpper(p.rt.get(u).behaviour) {
	case "WEAKEST":
		return 2
	}
	return 1
}
func (p aiSearchPop) Target(u int) int      { return p.rt.get(u).target }
func (p aiSearchPop) Leader(u int) int      { return p.rt.Leader(u) }
func (p aiSearchPop) Hostile(a, b int) bool { return p.rt.hostile(p.rt.get(a), p.rt.get(b)) }
func (p aiSearchPop) Friend(a, b int) bool {
	ea, eb := p.rt.get(a), p.rt.get(b)
	return ea.nation == eb.nation
}
func (p aiSearchPop) Main(u int) bool           { return u == p.rt.hero }
func (p aiSearchPop) IsObject(u int) bool       { return false }
func (p aiSearchPop) InPlace(place, u int) bool { return p.rt.PlaceReached(place, u) }
func (p aiSearchPop) LineOfSight(a, b int) bool { return true }
func (p aiSearchPop) Angle1(u, c int) float64   { return 0 }
func (p aiSearchPop) Angle2(u, c int) float64   { return 0 }
func (p aiSearchPop) Rand(n int) int            { return p.rt.Rand(n) }
