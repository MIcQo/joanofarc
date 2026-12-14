package engine

import (
	"path"
	"strings"

	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/world"
)

// The scene sectors ("cells") of the en3d scene (scene.cpp) and the link of
// each unit to one of them.
//
// A stage file creates one sector per CreateSceneSector block (0x551440) and
// one per CreateWater block (0x4F5210), in file order, into the node's list
// (+0x6C, 0x42B270) and the scene's (+0x2C, 0x5EA460). A sector has two
// boxes: the member box +0x20 (X1..X2, Y1..Y2, Z1..Z2 plus the stage origin;
// all zero for a water sector) and the bounds +8 (the member box grown by 128
// on x and y; the water rectangle). The stage item loader 0x4F3DF0 grows the
// bounds further: an item whose type has EnlargeSceneSector (+0x1E1), is not
// a WAVE (type[0] == 0xC) and not a grass object (type[1] == 6) takes the
// sectors whose bounds hold its position (0x5EF610), and the first of them
// whose member box holds it gets its x and y bounds widened to the position
// -+ (max(WIDTH, LENGTH, HEIGHT, 0) / 2) * 1.2 (integer halving, 0x9D8290).
//
// 0x5EF610(box) answers through a tree built by 0x5EA730 / 0x5EA9D0 over the
// scene's sector list and rebuilt after every change (0x5EB030): a node holds
// the union of the bounds of its range; one sector makes a leaf; otherwise
// the range is split on the longest axis of the box of the bounds' centres
// (x when it is not shorter than y and z, else y when it is not shorter than
// z, else z) at that box's centre with the unstable partition 0x5EADD0
// (centre < split stays, anything else is swapped with the last unsorted
// entry), or in the middle when all centres coincide. The query 0x5EB370
// walks node, first child, second child and reports the leaves whose box
// overlaps (0x60D6B0, inclusive).
//
// A unit is linked to a sector by its position commit 0x4FEE60 through
// 0x54A2C0 (unit +0x345, the list its model sits in, sector +0xCA): it keeps
// its sector while the member box holds the position (0x60D5F0, inclusive on
// all three axes); else the nodes whose box holds the position are searched,
// the unit's own node first, for the first sector of the node's list whose
// member box holds it; when there is none the link stays as it was.
//
// The port keeps every stage of the mission world (as the structures and the
// item bodies do), so the scene list is the sectors of all stages in stage
// order and a node box is the stage rectangle with z -5000..5000: the .wor
// CreateNode reader 0x47AD40 writes the literals -5000.0 and 5000.0 into the
// box z (l.103 / l.124) before 0x439FF0 stores it (i67 Q1).
//
// Known gaps:
//   - Node order. 0x54A2C0 takes its candidate nodes from 0x429090, which
//     fills the list with the recursive walk 0x54AD90 over the world's node
//     tree (+0x82); the list order is that walk's. linkUnit visits the nodes
//     in stage order instead, so where two node boxes overlap and both hold
//     a sector for the point, the sector chosen can differ.
//   - .WOR water. A CreateWater block of the world file (0x553AA0) adds a
//     sector to the scene list through 0x42CE10 -> 0x5EA460, outside every
//     node list. buildSceneCells reads only the stage files, so those
//     sectors are missing from cellsAt.

// sceneCell is one scene sector in the world frame.
type sceneCell struct {
	member [6]float32 // sector +0x20
	bounds [6]float32 // sector +8
	stage  int        // index of the owning stage (node)
	name   string     // scene_id (CreateLight scene_name)
}

// sceneCells is the scene sector list with its query tree.
type sceneCells struct {
	cells  []sceneCell
	stages []*world.Stage
	root   *cellNode
}

type cellNode struct {
	box  [6]float32
	cell int // leaf: sector index; -1 on an inner node
	l, r *cellNode
}

// boxHas is 0x60D5F0 for a point: b.min <= p <= b.max on the three axes.
func boxHas(b *[6]float32, p [3]float32) bool {
	return b[0] <= p[0] && p[0] <= b[3] && b[1] <= p[1] && p[1] <= b[4] && b[2] <= p[2] && p[2] <= b[5]
}

func boxCentre(b *[6]float32) [3]float32 {
	return [3]float32{(b[0] + b[3]) * 0.5, (b[1] + b[4]) * 0.5, (b[2] + b[5]) * 0.5}
}

// rebuild is 0x5EA730: the tree over a copy of the scene list.
func (sc *sceneCells) rebuild() {
	idx := make([]int, len(sc.cells))
	for i := range idx {
		idx[i] = i
	}
	sc.root = sc.build(idx)
}

// build is 0x5EA9D0 on the range idx.
func (sc *sceneCells) build(idx []int) *cellNode {
	if len(idx) == 0 {
		return nil
	}
	n := &cellNode{box: sc.cells[idx[0]].bounds, cell: -1}
	c := boxCentre(&n.box)
	cb := [6]float32{c[0], c[1], c[2], c[0], c[1], c[2]} // box of the centres
	for _, i := range idx[1:] {
		b := &sc.cells[i].bounds
		for a := 0; a < 3; a++ {
			n.box[a] = min(n.box[a], b[a])
			n.box[a+3] = max(n.box[a+3], b[a+3])
		}
		c := boxCentre(b)
		for a := 0; a < 3; a++ {
			cb[a] = min(cb[a], c[a])
			cb[a+3] = max(cb[a+3], c[a])
		}
	}
	if len(idx) == 1 {
		n.cell = idx[0]
		return n
	}
	split := boxCentre(&cb)
	ex, ey, ez := cb[3]-cb[0], cb[4]-cb[1], cb[5]-cb[2]
	axis := 0
	if ex < ey || ex < ez {
		axis = 1
		if ey < ez {
			axis = 2
		}
	}
	mid := len(idx) / 2
	if ex != 0 || ey != 0 || ez != 0 {
		// 0x5EADD0 with the comparator of the axis (0x5EAEC0 / 0x5EAF30 /
		// 0x5EAFB0: negative when centre - split < 0).
		i, m := 0, len(idx)
		for i < m {
			if boxCentre(&sc.cells[idx[i]].bounds)[axis]-split[axis] < 0 {
				i++
			} else {
				idx[i], idx[m-1] = idx[m-1], idx[i]
				m--
			}
		}
		mid = m
	}
	n.l, n.r = sc.build(idx[:mid]), sc.build(idx[mid:])
	return n
}

// cellsAt is 0x5EF610 for a point box: the sectors whose bounds hold p, in
// the order of the tree walk 0x5EB370. The result is never nil.
func (sc *sceneCells) cellsAt(p [3]float32) []int {
	out := []int{}
	if sc == nil {
		return out
	}
	var walk func(n *cellNode)
	walk = func(n *cellNode) {
		if n == nil || !boxHas(&n.box, p) {
			return
		}
		if n.cell >= 0 {
			out = append(out, n.cell)
		}
		walk(n.l)
		walk(n.r)
	}
	walk(sc.root)
	return out
}

// enlarge is the EnlargeSceneSector step of 0x4F3DF0 for an item at p whose
// largest block size is size.
func (sc *sceneCells) enlarge(p [3]float32, size int) {
	for _, i := range sc.cellsAt(p) {
		c := &sc.cells[i]
		if !boxHas(&c.member, p) {
			continue
		}
		h := float64(size/2) * float64(float32(1.2)) // fild; fmul dword 0x9D8290
		c.bounds[0] = min(c.bounds[0], float32(float64(p[0])-h))
		c.bounds[1] = min(c.bounds[1], float32(float64(p[1])-h))
		c.bounds[3] = max(c.bounds[3], float32(h+float64(p[0])))
		c.bounds[4] = max(c.bounds[4], float32(h+float64(p[1])))
		sc.rebuild() // 0x5EB030 drops the tree, the next query rebuilds it
		return
	}
}

// buildSceneCells runs the sector, water and object blocks of every stage of
// the mission world in file order.
func buildSceneCells(vf *vfs.FS, w *world.World) *sceneCells {
	sc := &sceneCells{}
	if vf == nil || w == nil {
		return sc
	}
	types, err := loadObjectTypes(vf)
	if err != nil {
		return sc
	}
	std, err := resources.LoadSTDSet(vf)
	if err != nil {
		return sc
	}
	cls := map[string]int{}
	for i, r := range std.ItemClas {
		cls[strings.ToUpper(r.Code)] = i + 1
	}
	sc.stages = w.Stages
	for si, st := range w.Stages {
		rel := path.Join("map", w.MapDir, st.Node.Name+".stg")
		cells, err := resources.LoadStageSceneCells(vf, rel)
		if err != nil {
			continue
		}
		objs, _ := resources.LoadStageObjects(vf, rel)
		ox, oy := float32(int32(st.Origin[0])), float32(int32(st.Origin[1]))
		add := func(c resources.StageSceneCell) {
			n := sceneCell{member: c.Member, bounds: c.Bounds, stage: si, name: c.Name}
			for _, a := range [2]int{0, 3} {
				n.bounds[a] += ox
				n.bounds[a+1] += oy
				if !c.Water { // a water sector's member box stays zero
					n.member[a] += ox
					n.member[a+1] += oy
				}
			}
			sc.cells = append(sc.cells, n)
			sc.rebuild() // 0x5EA460 ends with 0x5EB030
		}
		next := 0
		for oi := 0; oi <= len(objs); oi++ {
			for next < len(cells) && cells[next].Objects <= oi {
				add(cells[next])
				next++
			}
			if oi == len(objs) {
				break
			}
			o := objs[oi]
			ty, ok := types.Lookup(o.Path, o.ObjectFile)
			if !ok || !ty.EnlargeSceneSector {
				continue
			}
			if cls[strings.ToUpper(ty.ItemClass)] == itemClassWave || itemTypeRow(std, ty) == itemTypeGrass {
				continue
			}
			sc.enlarge([3]float32{o.X + ox, o.Y + oy, o.Z}, max(o.Width, o.Length, o.Height, 0))
		}
	}
	return sc
}

// nodeHolds is 0x60D5F0 on the box +8 of world node si for the point p: the
// stage rectangle with z -5000..5000 (0x47AD40), inclusive.
func (sc *sceneCells) nodeHolds(si int, p [3]float32) bool {
	st := sc.stages[si]
	return st.Origin[0] <= p[0] && p[0] <= st.Origin[0]+st.Size[0] &&
		st.Origin[1] <= p[1] && p[1] <= st.Origin[1]+st.Size[1] && -5000 <= p[2] && p[2] <= 5000
}

// inWorld reports that 0x54A2C0 finds a node for p (unit +0x339 != 0): some
// node box holds the point.
func (sc *sceneCells) inWorld(p [3]float32) bool {
	for si := range sc.stages {
		if sc.nodeHolds(si, p) {
			return true
		}
	}
	return false
}

// linkUnit is 0x54A2C0 for a unit at world position p linked to sector cur
// (index + 1, 0 = none): the new link.
func (sc *sceneCells) linkUnit(cur int, p [3]float32) int {
	if cur > 0 && boxHas(&sc.cells[cur-1].member, p) {
		return cur
	}
	own := -1
	if cur > 0 {
		own = sc.cells[cur-1].stage
	}
	inNode := func(si int) bool { return sc.nodeHolds(si, p) }
	find := func(si int) int {
		for i := range sc.cells {
			if sc.cells[i].stage == si && boxHas(&sc.cells[i].member, p) {
				return i + 1
			}
		}
		return 0
	}
	if own >= 0 && inNode(own) {
		if c := find(own); c != 0 {
			return c
		}
	}
	for si := range sc.stages {
		if si != own && inNode(si) {
			if c := find(si); c != 0 {
				return c
			}
		}
	}
	return cur
}

// linkSceneCells brings the sector link of every unit up to its position and
// forgets the units that are gone.
func (cb *combatSim) linkSceneCells() {
	if cb.scene == nil || len(cb.scene.cells) == 0 {
		return
	}
	var org [2]float32
	if cb.ps != nil && cb.ps.mp != nil && cb.ps.mp.stage != nil {
		org = cb.ps.mp.stage.Origin
	}
	for _, rec := range cb.order {
		u := cb.units[rec]
		if u == nil || !u.hero && u.act == nil {
			continue
		}
		p := cb.pos(u)
		cb.unitCell[rec] = cb.scene.linkUnit(cb.unitCell[rec], [3]float32{p[0] + org[0], p[1] + org[1], p[2]})
	}
	for rec := range cb.unitCell {
		if cb.units[rec] == nil {
			delete(cb.unitCell, rec)
		}
	}
}

func intsHave(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
