package engine

import (
	"reflect"
	"sort"
	"testing"

	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/world"
)

// gridCells is a 2 x 2 grid of 1024 sectors plus a water sector.
func gridCells() *sceneCells {
	sc := &sceneCells{stages: []*world.Stage{{Size: [2]float32{2048, 2048}}}}
	for _, o := range [][2]float32{{0, 0}, {1024, 0}, {0, 1024}, {1024, 1024}} {
		sc.cells = append(sc.cells, sceneCell{
			member: [6]float32{o[0], o[1], -1000, o[0] + 1024, o[1] + 1024, 2000},
			bounds: [6]float32{o[0] - 128, o[1] - 128, -1000, o[0] + 1152, o[1] + 1152, 2000},
		})
	}
	sc.cells = append(sc.cells, sceneCell{bounds: [6]float32{400, 400, 5, 600, 600, 5}})
	sc.rebuild()
	return sc
}

func sorted(s []int) []int {
	s = append([]int{}, s...)
	sort.Ints(s)
	return s
}

// 0x5EF610: the tree reports exactly the sectors whose bounds hold the point;
// the bounds overlap by the 128 margin.
func TestSceneCellQuery(t *testing.T) {
	sc := gridCells()
	for _, c := range []struct {
		p    [3]float32
		want []int
	}{
		{[3]float32{500, 300, 0}, []int{0}},
		{[3]float32{500, 500, 5}, []int{0, 4}}, // on the water plane
		{[3]float32{1000, 500, 0}, []int{0, 1}},
		{[3]float32{1152, 500, 0}, []int{0, 1}}, // inclusive edge of the margin
		{[3]float32{1153, 500, 0}, []int{1}},
		{[3]float32{1024, 1024, 0}, []int{0, 1, 2, 3}},
		{[3]float32{500, 500, 2001}, []int{}},
		{[3]float32{-200, 0, 0}, []int{}},
	} {
		got := sc.cellsAt(c.p)
		if got == nil || !reflect.DeepEqual(sorted(got), c.want) {
			t.Fatalf("cellsAt(%v) = %v, want %v", c.p, got, c.want)
		}
	}
	// The walk agrees with a plain scan for every sector count.
	for n := 1; n <= len(sc.cells); n++ {
		part := &sceneCells{cells: sc.cells[:n]}
		part.rebuild()
		for x := float32(-200); x <= 2300; x += 97 {
			for y := float32(-200); y <= 2300; y += 89 {
				p := [3]float32{x, y, 5}
				var want []int
				for i := range part.cells {
					if boxHas(&part.cells[i].bounds, p) {
						want = append(want, i)
					}
				}
				if got := sorted(part.cellsAt(p)); len(got) != len(want) || len(want) > 0 && !reflect.DeepEqual(got, want) {
					t.Fatalf("%d sectors, %v: %v, want %v", n, p, got, want)
				}
			}
		}
	}
}

// The EnlargeSceneSector step of 0x4F3DF0: only the sector whose member box
// holds the item grows, by (size / 2) * 1.2 around the item on x and y.
func TestSceneCellEnlarge(t *testing.T) {
	sc := gridCells()
	sc.enlarge([3]float32{1000, 500, 0}, 501) // 250 * 1.2 = 300
	if b := sc.cells[0].bounds; b != [6]float32{-128, -128, -1000, 1300, 1152, 2000} {
		t.Fatalf("grown bounds %v", b)
	}
	if b := sc.cells[1].bounds; b != [6]float32{896, -128, -1000, 2176, 1152, 2000} {
		t.Fatalf("the neighbour grew: %v", b)
	}
	if got := sorted(sc.cellsAt([3]float32{1250, 500, 0})); !reflect.DeepEqual(got, []int{0, 1}) {
		t.Fatalf("query after the enlargement: %v", got)
	}
	// A small item changes nothing; one outside every member box neither.
	before := append([]sceneCell{}, sc.cells...)
	sc.enlarge([3]float32{500, 500, 0}, 10)
	sc.enlarge([3]float32{-50, 500, 0}, 4000)
	if !reflect.DeepEqual(before, sc.cells) {
		t.Fatal("bounds changed")
	}
}

// 0x54A2C0: a unit keeps its sector while the member box holds it, takes the
// first sector of the list that holds it otherwise and keeps the old link
// when none does.
func TestSceneCellUnitLink(t *testing.T) {
	sc := gridCells()
	c := sc.linkUnit(0, [3]float32{500, 500, 0})
	if c != 1 {
		t.Fatalf("first link %d", c)
	}
	if c = sc.linkUnit(c, [3]float32{1024, 500, 0}); c != 1 {
		t.Fatalf("on the shared edge the link moved to %d", c)
	}
	if c = sc.linkUnit(c, [3]float32{1025, 500, 0}); c != 2 {
		t.Fatalf("past the edge: %d", c)
	}
	if c = sc.linkUnit(c, [3]float32{1024, 500, 0}); c != 2 {
		t.Fatalf("back on the edge: %d", c)
	}
	if c = sc.linkUnit(0, [3]float32{1024, 1024, 0}); c != 1 {
		t.Fatalf("fresh unit on the corner: %d", c)
	}
	if c = sc.linkUnit(3, [3]float32{500, 1500, 2500}); c != 3 {
		t.Fatalf("above every sector the link changed to %d", c)
	}
	if c = sc.linkUnit(0, [3]float32{500, 1500, 2500}); c != 0 {
		t.Fatalf("an unlinked unit above every sector got %d", c)
	}
	// The water sector's member box is the zero box.
	if c = sc.linkUnit(0, [3]float32{500, 500, 5}); c != 1 {
		t.Fatalf("a unit on the water plane linked to %d", c)
	}
}

// Mission 1: 256 sectors and 5 waters; a unit linked to a sector that does
// not hold the tent starts no clip even inside the trigger radius.
func TestPlayAnimationTriggerNeedsSceneCell(t *testing.T) {
	t.Parallel()
	ps := bootPlayTest(t, BootOptions{})
	settle(ps)
	cb := ps.cb
	if len(cb.scene.cells) != 261 {
		t.Fatalf("%d scene sectors, want 261", len(cb.scene.cells))
	}
	tr := cb.animTrigs[0]
	it := tr.item
	ps.pos = cb.structLocal(tr.pos)
	ps.placeHero()
	h := ps.heroCU()
	h.action = 0x0B
	cb.linkSceneCells()
	own := cb.unitCell[h.rec]
	if own == 0 || !boxHas(&cb.scene.cells[own-1].member, tr.pos) {
		t.Fatalf("hero sector %d", own)
	}
	cells := cb.scene.cellsAt(it.pos)
	if !intsHave(cells, own-1) {
		t.Fatalf("tent sectors %v lack the hero's %d", cells, own-1)
	}
	// Move the tent's sector list away: the hero is no candidate.
	other := 0
	for intsHave(cells, other) {
		other++
	}
	it.cells = []int{other}
	cb.tickTriggers()
	if it.starts != 0 {
		t.Fatal("a unit of another sector started the clip")
	}
	it.cells = nil
	cb.tickTriggers()
	if it.starts != 1 || it.loop {
		t.Fatalf("starts %d loop %v", it.starts, it.loop)
	}
	h.action = 0
}

// The model starts looping "default" (0x42F210): the first unit starts the
// clip whatever the clock; afterwards the clip must be over.
func TestPlayAnimationTriggerInitialLoop(t *testing.T) {
	it := &trigItem{clipMs: 1000, hasClip: true, loop: true}
	// 0x41D280 on the looping model is not 0, the handler does not ask it.
	if blocked := !it.loop && it.remaining(5) != 0; blocked || it.remaining(5) == 0 {
		t.Fatal("initial state")
	}
	it.stamp, it.loop = 100, false
	if it.remaining(600) != 500 || it.remaining(1100) != 0 {
		t.Fatalf("remaining %d / %d", it.remaining(600), it.remaining(1100))
	}
}

// The nation unit lists follow the team routines on the live mission: every
// unit of a valid nation is in list 0 exactly when it owns a team object and
// in list 1 exactly when it has neither a leader nor a team (0x4B5E40), and
// the undying hold's 0x42DD70 moves a leader and its members to list 1.
func TestNationListsFollowTeams(t *testing.T) {
	t.Parallel()
	ps := bootPlayTest(t, BootOptions{})
	settle(ps)
	ents := ps.mp.ents
	check := func(when string) {
		t.Helper()
		for rec := int32(1); rec <= int32(ents.Units.Slots()); rec++ {
			u, ok := ents.Units.Get(rec)
			if !ok {
				continue
			}
			n, ok := ents.Nations.Get(int32(rdI16(u.Raw[:], entities.UnitOffNationID)))
			if !ok {
				continue
			}
			has := func(li int) bool {
				for _, v := range n.ExtraLists[li] {
					if v == uint16(rec) {
						return true
					}
				}
				return false
			}
			team, lead := u.Sub33 != nil, rdI16(u.Raw[:], entities.UnitOffLeader) != 0
			if has(0) != team || has(1) != (!team && !lead) {
				t.Fatalf("%s: unit %d team %v leader %v: lists %v / %v", when, rec, team, lead, has(0), has(1))
			}
		}
	}
	check("boot")
	var v *cunit
	for _, rec := range ps.cb.order {
		cu := ps.cb.units[rec]
		if cu == nil || cu.hero || cu.act == nil || !ps.cb.alive(cu) {
			continue
		}
		if r := ps.cb.record(cu); r != nil && r.Sub33 != nil && len(teamList(r.Sub33[:])) > 0 {
			v = cu
			break
		}
	}
	if v == nil {
		t.Fatal("no AI leader with members")
	}
	vr := ps.cb.record(v)
	members := teamList(vr.Sub33[:])
	wrI32(vr.Raw[:], unitOffNoDelete, 1)
	v.flag, v.hp = 0, 0
	ps.cb.syncRecord(v)
	ps.cb.afterDamage(v, ps.heroCU())
	if vr.Sub33 != nil {
		t.Fatal("the team object survived the hold")
	}
	check("hold")
	n, _ := ents.Nations.Get(int32(rdI16(vr.Raw[:], entities.UnitOffNationID)))
	for _, rec := range append([]int{v.rec}, members...) {
		i := sort.Search(len(n.ExtraLists[1]), func(k int) bool { return int(n.ExtraLists[1][k]) >= rec })
		if mr, ok := ents.Units.Get(int32(rec)); ok && rdI16(mr.Raw[:], entities.UnitOffNationID) == rdI16(vr.Raw[:], entities.UnitOffNationID) &&
			(i == len(n.ExtraLists[1]) || int(n.ExtraLists[1][i]) != rec) {
			t.Fatalf("unit %d is not in the free list %v", rec, n.ExtraLists[1])
		}
	}
	// A deleted unit leaves the lists (0x461F10 -> 0x4B5CC0).
	gscript.JoinTeam(ps.mp.script.unitsHost, members[0], 0)
	ps.mp.script.unitsHost.DeleteUnit(members[0])
	for li := 0; li < 2; li++ {
		for _, x := range n.ExtraLists[li] {
			if int(x) == members[0] {
				t.Fatalf("deleted unit still in list %d", li)
			}
		}
	}
	check("delete")
}

// Class 13 is a structure class: a stage SWITCH lands in the set.
func TestSwitchIsStructureClass(t *testing.T) {
	if !structureClass(structure.ClassSwitch) || structure.ClassSwitch != 13 {
		t.Fatal("class 13 is not in the structure set")
	}
}
