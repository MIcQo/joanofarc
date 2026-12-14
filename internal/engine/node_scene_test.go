package engine

import (
	"testing"

	"joanofarc/internal/world"
)

// nodeActors are the shown actors linked to node n.
func nodeActors(ps *playSession, n *streamNode) []*missionActor {
	var out []*missionActor
	for _, a := range ps.mp.actors {
		if ps.mp.stream.links[a.recno] == n {
			out = append(out, a)
		}
	}
	return out
}

// sceneHas reports whether every sector of the node's drawn part is in the
// scene and its terrain batches are there moved by the node's origin.
func sceneHas(ps *playSession, st *world.Stage) bool {
	p := ps.nodeScenes.parts[st]
	if p == nil {
		return false
	}
	scene := ps.pv.stage.Scene
	in := map[any]bool{}
	for _, sec := range scene.Sectors {
		in[sec] = true
	}
	for _, sec := range p.part.Sectors {
		if !in[sec] {
			return false
		}
	}
	o := ps.mp.stage.Origin
	want := [2]float32{st.Origin[0] - o[0], st.Origin[1] - o[1]}
	n := 0
	for _, b := range scene.Terrain.Batches {
		if b.Offset == want && b.Sector != nil && in[b.Sector] {
			n++
		}
	}
	return n == len(p.part.Batches) && n > 0
}

// Mission 2 starts with its second node loaded next to the stage in play:
// that node's scene is drawn (its sectors and moved terrain batches are in
// the scene's draw lists) and its units are shown, simulated by the combat
// sim and the AI and advanced every frame.
func TestStreamLoadedNeighbourDrawnAndTicked(t *testing.T) {
	_, ps := bootPlay(t, 2, false)
	s := ps.mp.stream
	if s == nil || len(s.nodes) < 2 {
		t.Fatal("mission 2 has no node stream")
	}
	var nb *streamNode
	for _, n := range s.nodes {
		if n.stage != ps.mp.stage && n.state != nodeUnloaded {
			nb = n
		}
	}
	if nb == nil {
		t.Fatal("no loaded neighbour at the start of mission 2")
	}
	ps.pv.refreshActors() // the frame's draw lists (node_scene.go sync)
	if !sceneHas(ps, nb.stage) {
		t.Fatal("loaded neighbour not in the scene draw lists")
	}
	acts := nodeActors(ps, nb)
	if len(acts) == 0 {
		t.Fatal("no shown unit on the loaded neighbour")
	}
	// A shown neighbour unit takes a move order on its node's mesh and walks
	// it: the mover steps, the body lands on that mesh.
	var a *missionActor
	var goal [3]float32
	for _, c := range acts {
		if ps.cb.units[int(c.recno)] == nil || ps.ai.ents[int(c.recno)] == nil {
			t.Fatal("neighbour unit not simulated")
		}
		nav, nd := ps.mp.unitNav(c.recno, c.pos)
		if nav != nb.stage.Nav {
			t.Fatal("neighbour unit not on its node's mesh")
		}
		for _, d := range [][2]float32{{150, 0}, {-150, 0}, {0, 150}, {0, -150}} {
			g := [3]float32{c.pos[0] + d[0], c.pos[1] + d[1], c.pos[2]}
			lx, ly := nd.ToLocal(g[0], g[1])
			if nav.FindPolygon(lx, ly, g[2], 0) != nil && ps.mp.orderMove(c, g) {
				a, goal = c, g
				break
			}
		}
		if a != nil {
			break
		}
	}
	if a == nil {
		t.Fatal("no neighbour unit could be ordered")
	}
	from := a.pos
	d0 := dist2(from, goal)
	runTicks(ps, 30)
	if a.pos == from || dist2(a.pos, goal) >= d0 {
		t.Fatalf("neighbour unit did not walk: %v -> %v (goal %v)", from, a.pos, goal)
	}
	if ps.mp.bodyPolygon(a) == nil || a.bodyNav != nb.stage.Nav {
		t.Fatal("neighbour body not placed on its node's mesh")
	}
	// Its point lights are its own node's sector's (the moved copy drawn).
	ps.pv.refreshActors()
	sec, own := ps.unitSector(a.recno), false
	for _, x := range ps.nodeScenes.parts[nb.stage].part.Sectors {
		own = own || x == sec
	}
	if sec == nil || !own {
		t.Fatalf("neighbour unit's sector %v is not its node's drawn sector", sec)
	}
	cu, en, mv := ps.cb.units[int(a.recno)], ps.ai.ents[int(a.recno)], a.mover
	// The unload hides its units and takes its scene out.
	s.unload(nb)
	ps.showByNode()
	ps.pv.refreshActors()
	if len(nodeActors(ps, nb)) != 0 || ps.cb.units[int(a.recno)] != nil || ps.ai.ents[int(a.recno)] != nil {
		t.Fatal("unloaded node's unit still simulated")
	}
	if ps.nodeScenes.drawn(nb.stage) {
		t.Fatal("unloaded node still drawn")
	}
	for _, b := range ps.pv.stage.Scene.Terrain.Batches {
		if b.Offset != ([2]float32{}) {
			t.Fatal("unloaded node's terrain still drawn")
		}
	}
	if got, _ := ps.mp.unitNav(a.recno, a.pos); got != nil {
		t.Fatal("unloaded node's mesh still read")
	}
	// The reload shows the same unit with the state it had (0x41FCC0 and
	// 0x42AC40 leave the record as it was).
	at := a.pos
	s.load(nb)
	ps.showByNode()
	if ps.mp.actorByRecno(a.recno) != a || ps.cb.units[int(a.recno)] != cu || ps.ai.ents[int(a.recno)] != en || a.mover != mv || a.pos != at {
		t.Fatal("reshown unit lost its state")
	}
	ps.pv.refreshActors()
	if !sceneHas(ps, nb.stage) {
		t.Fatal("reloaded neighbour not drawn")
	}
}

func dist2(a, b [3]float32) float32 {
	dx, dy := a[0]-b[0], a[1]-b[1]
	return dx*dx + dy*dy
}

// Mission 3 starts with its second node unloaded: nothing of it is drawn,
// none of its units has an actor, and its mesh is not read.
func TestStreamUnloadedNeighbourUntouched(t *testing.T) {
	_, ps := bootPlay(t, 3, false)
	s := ps.mp.stream
	var nb *streamNode
	for _, n := range s.nodes {
		if n.stage != ps.mp.stage && n.state == nodeUnloaded {
			nb = n
		}
	}
	if nb == nil {
		t.Fatal("no unloaded neighbour at the start of mission 3")
	}
	ps.pv.refreshActors()
	nsec := len(ps.pv.stage.Scene.Sectors)
	runTicks(ps, 5)
	ps.pv.refreshActors()
	if ps.nodeScenes.drawn(nb.stage) || len(ps.pv.stage.Scene.Sectors) != nsec {
		t.Fatal("unloaded node drawn")
	}
	for _, b := range ps.pv.stage.Scene.Terrain.Batches {
		if b.Offset != ([2]float32{}) {
			t.Fatal("unloaded node's terrain drawn")
		}
	}
	if len(nodeActors(ps, nb)) != 0 {
		t.Fatal("unloaded node has shown units")
	}
	linked := 0
	for _, n := range s.links {
		if n == nb {
			linked++
		}
	}
	if linked == 0 {
		t.Fatal("no unit linked to the unloaded node")
	}
	o := ps.mp.stage.Origin
	c := [3]float32{nb.stage.Origin[0] + 10 - o[0], nb.stage.Origin[1] + 10 - o[1], 0} // play frame
	if nav, _ := ps.mp.navAt(c); nav != nil {
		t.Fatal("unloaded node's mesh read")
	}
}

// 0x54A2C0: the unit keeps its sector while the sector holds the point;
// else the first loaded node (the current one first) with a sector holding
// it; else the current node when its box holds it, else the first node
// holding it, else none (the link stays).
func TestStreamSectorLookup(t *testing.T) {
	a := &world.Stage{Size: [2]float32{1000, 1000},
		Sectors: []world.SectorBox{{Min: [3]float32{0, 0, -100}, Max: [3]float32{500, 1000, 100}}}}
	b := &world.Stage{Origin: [2]float32{1000, 0}, Size: [2]float32{1000, 1000},
		Sectors: []world.SectorBox{{Min: [3]float32{990, 0, -100}, Max: [3]float32{1500, 1000, 100}}}}
	s := newNodeStream([]*world.Stage{a, b})
	na, nb := s.nodes[0], s.nodes[1]
	na.state, nb.state = nodeLoaded, nodeLoaded
	if n := s.link(1, [3]float32{100, 100, 0}); n != na || s.sectors[1].n != na {
		t.Fatal("sector of node a not found")
	}
	// x = 995: only a's box holds it and a has no sector there: a stays.
	if n := s.link(1, [3]float32{995, 100, 0}); n != na || s.sectors[1] != (sectorRef{na, 0}) {
		t.Fatal("box of the current node not kept")
	}
	// x = 1000: both boxes hold it (inclusive), b's sector wins over a's box.
	if n := s.link(1, [3]float32{1000, 100, 0}); n != nb || s.sectors[1] != (sectorRef{nb, 0}) {
		t.Fatal("b's sector does not win over a's box")
	}
	// Kept while b's sector holds the point, back inside a's box only.
	if n := s.link(1, [3]float32{995, 100, 0}); n != nb {
		t.Fatal("sector not kept")
	}
	// An unloaded node has no sectors: the box decides (current first).
	nb.state = nodeUnloaded
	s.dropSectors(nb)
	if n := s.link(2, [3]float32{1000, 100, 0}); n != na {
		t.Fatal("first box holding the point not taken")
	}
	if _, ok := s.sectors[2]; ok {
		t.Fatal("sector stored without a sector")
	}
	// Outside every box: the link stays.
	if n := s.link(2, [3]float32{5000, 5000, 0}); n != na {
		t.Fatal("link not kept outside every box")
	}
}

// 0x425FC0 keeps the focus point of every loaded node's camera set while
// the zone switch is on, and the bow range mode switches it on the hero's
// node (0x427CC0).
func TestNodeCamSetSamplesFocus(t *testing.T) {
	_, ps := bootPlay(t, 1, true)
	n := ps.mp.stream.links[ps.recno]
	if n == nil || !n.cam.zones || n.cam.zOff != nodeCamZOff {
		t.Fatal("hero node camera set not seeded")
	}
	runTicks(ps, 2)
	p, _ := ps.focusPoint(n.focus)
	if n.cam.last != [3]float32{p[0], p[1], p[2] + nodeCamZOff} {
		t.Fatalf("focus point %v not sampled (%v)", n.cam.last, p)
	}
	ps.setHeroZones(false)
	old := n.cam.last
	ps.pos[0] += 100
	runTicks(ps, 1)
	if n.cam.last != old {
		t.Fatal("sampled with the zone switch off")
	}
}
