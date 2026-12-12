package engine

import "testing"

type fu struct {
	x, y             float32
	nation, class    int
	dead, hidden     bool
	main, obj, place bool
	target, leader   int
	hp, rank, beh    int
	a1, a2           float64
}

type fakePop struct {
	u    map[int]*fu
	rand int // value Rand returns (modulo n)
}

func (p *fakePop) Units() []int {
	var out []int
	for i := 1; i <= 20; i++ {
		if p.u[i] != nil {
			out = append(out, i)
		}
	}
	return out
}
func (p *fakePop) Valid(u int) bool            { return p.u[u] != nil }
func (p *fakePop) Dead(u int) bool             { return p.u[u].dead }
func (p *fakePop) Hidden(u int) bool           { return p.u[u].hidden }
func (p *fakePop) Pos(u int) (x, y, z float32) { return p.u[u].x, p.u[u].y, 0 }
func (p *fakePop) Class(u int) int             { return p.u[u].class }
func (p *fakePop) Ranking(u int) int           { return p.u[u].rank }
func (p *fakePop) HP(u int) int                { return p.u[u].hp }
func (p *fakePop) Behaviour(u int) int         { return p.u[u].beh }
func (p *fakePop) Target(u int) int            { return p.u[u].target }
func (p *fakePop) SetTarget(u, t int)          { p.u[u].target = t }
func (p *fakePop) PlaceValid(place int) bool   { return place != 0 }
func (p *fakePop) Leader(u int) int            { return p.u[u].leader }
func (p *fakePop) Main(u int) bool             { return p.u[u].main }
func (p *fakePop) IsObject(u int) bool         { return p.u[u].obj }
func (p *fakePop) InPlace(place, u int) bool   { return p.u[u].place }
func (p *fakePop) LineOfSight(a, b int) bool   { return true }
func (p *fakePop) Angle1(u, c int) float64     { return p.u[c].a1 }
func (p *fakePop) Angle2(u, c int) float64     { return p.u[c].a2 }
func (p *fakePop) Rand(n int) int              { return p.rand % n }
func (p *fakePop) Hostile(a, b int) bool {
	na, nb := p.u[a].nation, p.u[b].nation
	return na != nb && (na == 0 || nb == 0 || true)
}
func (p *fakePop) Friend(a, b int) bool { return p.u[a].nation == p.u[b].nation }

func newPop() *fakePop {
	return &fakePop{u: map[int]*fu{
		1: {nation: 2},                               // me
		2: {x: 500, nation: 1, hp: 10},               // far enemy
		3: {x: 100, nation: 1, hp: 90},               // near enemy
		4: {x: 50, nation: 2},                        // near friend
		5: {x: 70, nation: 1, dead: true},            // dead
		6: {x: 300, nation: 1, class: 8},             // enemy structure
		7: {x: 20, nation: 2, main: true, obj: true}, // main char, object
		8: {x: 5000, nation: 1},                      // out of default range
	}}
}

func TestSearchFilters(t *testing.T) {
	p := newPop()
	cases := []struct {
		name string
		a    searchArgs
		want int
	}{
		{"enemy nearest", searchArgs{Filter: "E"}, 3},
		{"second letter ignored", searchArgs{Filter: "EK"}, 3},
		{"EGC == E", searchArgs{Filter: "EGC"}, 3},
		{"enemy small range", searchArgs{Filter: "E", Range: 50}, 0},
		{"structure", searchArgs{Filter: "S"}, 6},
		{"main", searchArgs{Filter: "P"}, 7},
		{"friend", searchArgs{Filter: "F"}, 7}, // lowest-nearest friend: 7 at 20
		{"object", searchArgs{Filter: "O"}, 7},
		{"K accepts anyone, nearest living", searchArgs{Filter: "K"}, 7},
		{"default range 1600 excludes 8", searchArgs{Filter: "E", Range: 0}, 3},
		{"explicit range reaches 8", searchArgs{Filter: "E", Range: 6000}, 3},
	}
	for _, c := range cases {
		p.rand = 0
		if got := searchForUnit(p, 1, c.a); got != c.want {
			t.Errorf("%s: got %d want %d", c.name, got, c.want)
		}
	}
	if searchForUnit(p, 99, searchArgs{Filter: "E"}) != 0 {
		t.Error("invalid unit")
	}
}

func TestSearchTargetLeaderPlaceAngles(t *testing.T) {
	p := newPop()
	p.u[1].target = 2
	if got := searchForUnit(p, 1, searchArgs{Filter: "T"}); got != 2 {
		t.Errorf("T: %d", got)
	}
	p.u[2].dead = true
	if got := searchForUnit(p, 1, searchArgs{Filter: "T"}); got != 2 {
		t.Errorf("T tests existence only, a dead target is returned: %d", got)
	}
	if got := searchForUnit(p, 1, searchArgs{Filter: "L"}); got != -1 {
		t.Errorf("L no leader: %d", got)
	}
	p.u[1].leader = 4
	if got := searchForUnit(p, 1, searchArgs{Filter: "L"}); got != 4 {
		t.Errorf("L: %d", got)
	}
	if got := searchForUnit(p, 1, searchArgs{Filter: "L", Range: 10}); got != 0 {
		t.Errorf("L out of range: %d", got)
	}
	// Place filter: only candidates inside the place.
	p.u[6].place = true
	p.u[6].class = 0
	if got := searchForUnit(p, 1, searchArgs{Filter: "EP", Place: 3}); got != 6 {
		t.Errorf("EP: %d", got)
	}
	// Angles reject.
	p = newPop()
	p.u[3].a1 = 80
	if got := searchForUnit(p, 1, searchArgs{Filter: "E", Angle1: 45}); got == 3 {
		t.Errorf("angle1 should reject 3: %d", got)
	}
	p.u[3].a2 = 10
	p.u[3].a1 = 0
	if got := searchForUnit(p, 1, searchArgs{Filter: "E", Angle2: 5}); got == 3 {
		t.Errorf("angle2 should reject 3: %d", got)
	}
	// From leader: the centre moves to the leader (unit 6 at x=300).
	p = newPop()
	p.u[1].leader = 6
	if got := searchForUnit(p, 1, searchArgs{Filter: "E", Range: 120}); got != 3 {
		t.Errorf("own centre: %d", got)
	}
	if got := searchForUnit(p, 1, searchArgs{Filter: "E", FromLeader: 1, Range: 120}); got != 0 {
		t.Errorf("leader centre: %d", got)
	}
}

func TestSearchBehaviourAndStickiness(t *testing.T) {
	p := newPop()
	p.u[1].beh = 2 // weakest
	p.rand = 0     // 51% roll always passes
	if got := searchForUnit(p, 1, searchArgs{Filter: "E", Range: 1000}); got != 2 {
		t.Errorf("weakest: %d", got)
	}
	p.rand = 99 // roll fails: first candidate stays
	if got := searchForUnit(p, 1, searchArgs{Filter: "E", Range: 1000}); got != 2 {
		t.Errorf("first candidate kept: %d", got)
	}
	// Stickiness: current target kept (roll 0 < 96) though not the nearest.
	p = newPop()
	p.u[1].target = 2
	p.rand = 0
	if got := searchForUnit(p, 1, searchArgs{Filter: "E", Range: 1000}); got != 2 {
		t.Errorf("sticky: %d", got)
	}
	p.rand = 97
	if got := searchForUnit(p, 1, searchArgs{Filter: "E", Range: 1000}); got != 2 && got != 3 {
		t.Errorf("not sticky: %d", got)
	}
}
