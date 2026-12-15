package engine

import (
	"slices"

	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/ui"
	"joanofarc/internal/world"
)

// World node streaming [C i67 Q1, i69 Q7; dis 0x44CB00..0x44CC08].
//
// Every `.wor` CreateNode is a world node record (0x41B5C0, 0xAC bytes; the
// world element DAT_00A45F3E holds the node array at +0x7A and the count at
// +0x72). Its byte +0x43 is the stream state: 0 unloaded, 1 loaded; 2 (load
// pending) and 3 (loaded and still wanted) exist only inside 0x547630.
//
//   - 0x547630(load box, keep box): nodes overlapping the load box go
//     0 -> 2, nodes overlapping the keep box go 1 -> 3; every node still at 1
//     is unloaded (0x42AC40); then, in node order, a 2 becomes 0 and is
//     loaded (0x4329E0 -> 0x4F2F80), a 3 becomes 1. So
//     loaded' = overlaps(load) || (loaded && overlaps(keep)).
//   - 0x5479A0 only asks whether 0x547630 would change anything: a node in
//     the load box is unloaded, or a loaded node is outside the keep box.
//   - The boxes are centre ± 8000.0 (0x9CF7A4) and ± 16000.0 (0x9CF7A0) on
//     every axis; the node box is its CreateNode square with z -5000..+5000;
//     the overlap 0x60D6B0 is inclusive on every axis.
//   - Mission start 0x41C810: centre = the controlled unit's position,
//     0x547630 at once. Per frame 0x44C800: centre = the current camera
//     slot's output pivot (+0x54), and the step below.
//
// The per-frame step of 0x44C800 (this = the mission object, +0x20 pending,
// +0x21 after-cut-scene) [C dis 0x44CAD0..0x44CC08]:
//   - while the cut-scene byte DAT_00A5D384 is set: 0x547630 at once,
//     pending = 0, +0x21 = 1;
//   - else with +0x21 set: 0x547630 at once, pending = 0, +0x21 = 0;
//   - else, nothing pending: when 0x5479A0 reports a change, pending = 1 and
//     SMS row 13 "Loading map..." is queued with kind 1, flag 0
//     (0x4DD920 -> 0x6E5700 on the ticker 0xA48AE8);
//   - else, pending: once the ticker's state +0x176 (DAT_00A48C5E) is 3 (the
//     line has slid in and is held), 0x547630 runs, pending = 0 and row 14
//     "Map loaded." replaces the shown text (0x4DD950 -> 0x6298C0 on the
//     ticker's text widget 0xA48AF0).
//
// Every loaded node is in play: its walk mesh is read by the position
// queries (missionPreview.navAt / unitNav, each node in its own frame), the
// units linked to it are shown (showByNode: a mission actor, drawn and
// simulated) and its scene is drawn with the stage in play (node_scene.go).
// An unloaded node has none of these: its units are hidden, its mesh is not
// read and the body polygons on it are cleared (0x42AC40 -> 0x449780 ->
// 0x6AD450, onUnload). Every stage's data is read with the world, so the
// load itself is the state flip plus the show of its units. The play frame
// is the frame of missionPreview.stage (the node the main character starts
// on); positions stay in it when the hero walks onto a neighbour.

// Stream box half sizes (0x9CF7A4, 0x9CF7A0) and the node box z extent.
const (
	streamLoadHalf = 8000.0
	streamKeepHalf = 16000.0
	nodeBoxHalfZ   = 5000.0
)

// Stream states of node +0x43 (0x547630).
const (
	nodeUnloaded = 0
	nodeLoaded   = 1
	nodePending  = 2 // inside 0x547630 only
	nodeKept     = 3 // inside 0x547630 only
)

// box3 is an axis-aligned box {min xyz, max xyz} (the 6-float boxes of
// 0x60D430 / 0x60D6B0).
type box3 struct{ min, max [3]float32 }

// overlaps is 0x60D6B0: inclusive on every axis.
func (a box3) overlaps(b box3) bool {
	for i := 0; i < 3; i++ {
		if a.min[i] > b.max[i] || b.min[i] > a.max[i] {
			return false
		}
	}
	return true
}

// has is 0x60D5F0 for a point: inclusive on both ends, 3-D.
func (a box3) has(p [3]float32) bool {
	for i := 0; i < 3; i++ {
		if p[i] < a.min[i] || p[i] > a.max[i] {
			return false
		}
	}
	return true
}

// streamCube is the centre point c grown by half on every axis (0x60D430 and
// the six fadd / fsub of 0x44C800 / 0x41C810).
func streamCube(c [3]float32, half float32) box3 {
	return box3{
		min: [3]float32{c[0] - half, c[1] - half, c[2] - half},
		max: [3]float32{c[0] + half, c[1] + half, c[2] + half},
	}
}

// nodeBox3 is the node box +8 of st: its CreateNode square (Origin ..
// Origin+Size) with z fixed at -5000..+5000.
func nodeBox3(st *world.Stage) box3 {
	return box3{
		min: [3]float32{st.Origin[0], st.Origin[1], -nodeBoxHalfZ},
		max: [3]float32{st.Origin[0] + st.Size[0], st.Origin[1] + st.Size[1], nodeBoxHalfZ},
	}
}

// streamNode is the stream part of one world node record.
type streamNode struct {
	stage *world.Stage
	// rel is stage with its origin taken relative to the play frame (the
	// frame of missionPreview.stage): rel.ToLocal maps a play-frame point
	// into the node's mesh frame. It shares the node's mesh.
	rel *world.Stage
	// cam is the node's camera set +0x60 (node_camera.go).
	cam nodeCamSet
	box box3
	// state is +0x43 (nodeUnloaded / nodeLoaded outside apply).
	state uint8
	// focus is the unit id of the node's camera set +0x60 (its word [0],
	// written by 0x428B00). The set exists only while the node is loaded:
	// 0x4F2F80 allocates it (0x425DC0) and 0x425E20 seeds the focus with the
	// controlled unit (0x4203C0); 0x449780 frees it on unload.
	focus int32
}

// nodeStream is the world's node list with the per-frame stream state of
// 0x44C800.
type nodeStream struct {
	nodes []*streamNode
	// tree is the leaf order of the world node tree +0x7E (node_tree.go),
	// built on the first query.
	tree []*streamNode
	// pending is mission object +0x20 (a change is waiting for the ticker),
	// afterCut +0x21 (the cut-scene branch ran: stream at once next frame).
	pending, afterCut bool
	// framed: every node has its play-frame stage (setFrame).
	framed bool
	// links is unit +0x339 by unit id: the node the unit was last linked to
	// (0x437770), kept when the unit leaves every node box.
	links map[int32]*streamNode
	// sectors is unit +0x345 by unit id: the scene sector the unit was last
	// linked to (0x54A2C0 return 2); cleared when the unit is hidden
	// (0x41FCC0), so on the unload of its node.
	sectors map[int32]sectorRef

	// held reports the SMS ticker state +0x176 == 3 (the shown line has slid
	// in and holds); nil without a ticker.
	held func() bool
	// notice queues a ticker line through WorldState.Notices; nil without a
	// mission script.
	notice func(n gscript.SMSNotice)
	// controlled is the controlled unit id (0x4203C0) the camera set of a
	// freshly loaded node follows (0x425E20).
	controlled func() int32
	// onUnload runs the body side of the unload 0x42AC40 for the node.
	onUnload func(st *world.Stage)
	// onLoad runs after the load 0x4329E0 of the node (its scene is added
	// to the drawn world, node_scene.go).
	onLoad func(st *world.Stage)
}

// newNodeStream builds the node list of a world in CreateNode order, every
// node unloaded (ctor memset 0x41B5C0).
func newNodeStream(stages []*world.Stage) *nodeStream {
	s := &nodeStream{links: map[int32]*streamNode{}, sectors: map[int32]sectorRef{}}
	for _, st := range stages {
		if st == nil {
			continue
		}
		s.nodes = append(s.nodes, &streamNode{stage: st, box: nodeBox3(st)})
	}
	return s
}

// node returns the stream record of st, nil when st is not one of the world's
// nodes.
func (s *nodeStream) node(st *world.Stage) *streamNode {
	if s == nil || st == nil {
		return nil
	}
	for _, n := range s.nodes {
		if n.stage == st {
			return n
		}
	}
	return nil
}

// holding is the first node (node order) whose box holds the world point p
// in x and y, inclusive (the mesh search 0x6AAE70 has no z window); nil when
// none does.
func (s *nodeStream) holding(p [3]float32) *streamNode {
	if s == nil {
		return nil
	}
	for _, n := range s.nodes {
		if p[0] >= n.box.min[0] && p[0] <= n.box.max[0] && p[1] >= n.box.min[1] && p[1] <= n.box.max[1] {
			return n
		}
	}
	return nil
}

// setFrame gives every node its stage relative to the play frame whose
// world origin is o.
func (s *nodeStream) setFrame(o [2]float32) {
	for _, n := range s.nodes {
		c := *n.stage
		c.Origin = [2]float32{n.stage.Origin[0] - o[0], n.stage.Origin[1] - o[1]}
		n.rel = &c
	}
	s.framed = true
}

// relOf is n's stage relative to the play frame with world origin o (built
// on first use for a stream made without startStream).
func (s *nodeStream) relOf(n *streamNode, o [2]float32) *world.Stage {
	if !s.framed {
		s.setFrame(o)
	}
	return n.rel
}

// loaded is the +0x43 != 0 test of the node of st.
func (s *nodeStream) loaded(st *world.Stage) bool {
	n := s.node(st)
	return n != nil && n.state != nodeUnloaded
}

// wouldChange is 0x5479A0 for the centre c.
func (s *nodeStream) wouldChange(c [3]float32) bool {
	load, keep := streamCube(c, streamLoadHalf), streamCube(c, streamKeepHalf)
	for _, n := range s.nodes {
		if n.state == nodeUnloaded && n.box.overlaps(load) {
			return true
		}
	}
	for _, n := range s.nodes {
		if n.state == nodeLoaded && !n.box.overlaps(keep) {
			return true
		}
	}
	return false
}

// apply is 0x547630 for the centre c: it reports whether any node was loaded
// or unloaded.
func (s *nodeStream) apply(c [3]float32) bool {
	load, keep := streamCube(c, streamLoadHalf), streamCube(c, streamKeepHalf)
	for _, n := range s.nodes {
		if n.state == nodeUnloaded && n.box.overlaps(load) {
			n.state = nodePending
		}
	}
	for _, n := range s.nodes {
		if n.state == nodeLoaded && n.box.overlaps(keep) {
			n.state = nodeKept
		}
	}
	changed := false
	for _, n := range s.nodes {
		if n.state == nodeLoaded {
			s.unload(n)
			changed = true
		}
	}
	for _, n := range s.nodes {
		switch n.state {
		case nodePending:
			n.state = nodeUnloaded
			s.load(n)
			changed = true
		case nodeKept:
			n.state = nodeLoaded
		}
	}
	return changed
}

// load is 0x4329E0: state 1, then the stage loader 0x4F2F80 builds the
// camera set +0x60 with the controlled unit as its focus (0x425E20).
func (s *nodeStream) load(n *streamNode) {
	if n.state != nodeUnloaded {
		return
	}
	n.state = nodeLoaded
	n.focus = 0
	if s.controlled != nil {
		n.focus = s.controlled()
	}
	n.cam = nodeCamSet{zones: true, zOff: nodeCamZOff} // 0x425E20: +0x16 = 1 (0x427CC0), +0x34 = 50.0
	if s.onLoad != nil {
		s.onLoad(n.stage)
	}
}

// unload is 0x42AC40: the stage data is freed (0x449780 clears the bodies on
// its mesh, 0x6AD450, and frees the camera set) and the state drops to 0.
func (s *nodeStream) unload(n *streamNode) {
	if n.state == nodeUnloaded {
		return
	}
	if s.onUnload != nil {
		s.onUnload(n.stage)
	}
	s.dropSectors(n)
	n.focus = 0
	n.cam = nodeCamSet{}
	n.state = nodeUnloaded
}

// reseed is the re-stream of a load: the section reader zeroes every node's
// +0x43 and 0x41EA60 then runs 0x547630 around the loaded controlled unit
// (0x41EA60 l.95 / 437, i63 Q3.6), so afterwards exactly the nodes that meet
// the load box are loaded. A loaded node outside it drops to 0 (unload), an
// unloaded one inside is loaded. It returns the nodes inside the box in node
// order: each of them posts its .stg triggers again.
func (s *nodeStream) reseed(c [3]float32) []*world.Stage {
	if s == nil {
		return nil
	}
	load := streamCube(c, streamLoadHalf)
	var in []*world.Stage
	for _, n := range s.nodes {
		if n.box.overlaps(load) {
			in = append(in, n.stage)
		} else if n.state == nodeLoaded {
			s.unload(n)
		}
	}
	for _, n := range s.nodes {
		if n.state == nodeUnloaded && n.box.overlaps(load) {
			s.load(n)
		}
	}
	return in
}

// seed is the mission-start stream of 0x41C810 around the controlled unit's
// world position.
func (s *nodeStream) seed(c [3]float32) {
	if s == nil {
		return
	}
	s.apply(c)
}

// frame is the stream part of 0x44C800 for the camera pivot c (world
// coordinates); cut is the cut-scene byte DAT_00A5D384.
func (s *nodeStream) frame(c [3]float32, cut bool) {
	if s == nil || len(s.nodes) == 0 {
		return
	}
	switch {
	case cut:
		// 0x44C800 brackets this immediate apply with 0x63C6D0(0) / (1)
		// when 0x5479A0 reports a change: every dialog entry's voice
		// (+0x340) is paused (0x470C90) and resumed (0x4CED90) around the
		// load, in the same frame, so the voices do not play through the
		// load stall. The port's apply loads nothing from disk: no audio
		// time passes between the two, and the pair leaves the voices as
		// they were.
		s.apply(c)
		s.pending, s.afterCut = false, true
	case s.afterCut:
		s.apply(c)
		s.pending, s.afterCut = false, false
	case !s.pending:
		if s.wouldChange(c) {
			s.pending = true
			if s.notice != nil {
				s.notice(gscript.SMSNotice{Row: ui.SMSLoading, Kind: 1, Flag: 0}) // 0x4DD920 -> 0x6E5700(text, 1, 0)
			}
		}
	case s.tickerHeld():
		s.apply(c)
		s.pending = false
		if s.notice != nil {
			s.notice(gscript.SMSNotice{Row: ui.SMSLoaded, Retext: true}) // 0x4DD950 -> 0x6298C0 on the text widget
		}
	}
}

// tickerHeld is the DAT_00A48C5E == 3 gate. [PORT] Without an SMS ticker
// (headless sessions) the pending change runs on the next frame.
func (s *nodeStream) tickerHeld() bool {
	if s.held == nil {
		return true
	}
	return s.held()
}

// sectorRef is a unit's scene sector: sector i of node n's stage.
type sectorRef struct {
	n *streamNode
	i int
}

// sectorBox is the member box +0x20 of the sector.
func (r sectorRef) box() box3 {
	b := r.n.stage.Sectors[r.i]
	return box3{min: b.Min, max: b.Max}
}

// link is the node lookup 0x54A2C0 and relink 0x437770 of the position
// commit 0x4FEE60 for unit id at the world point p (lookup); a found node
// different from the current one is linked, a found sector stored. On a
// relink a camera set that followed the unit moves to the new node
// (0x4FEE60 dis 0x4FF0A2..0x4FF0F0): old focus == unit and the new node has
// a set.
func (s *nodeStream) link(id int32, p [3]float32) *streamNode {
	if s == nil {
		return nil
	}
	cur := s.links[id]
	next, sec, found := s.lookup(id, p)
	if found {
		s.sectors[id] = sec
	}
	if next == nil || next == cur {
		return cur
	}
	if cur != nil && cur.state != nodeUnloaded && cur.focus == id && next.state != nodeUnloaded {
		next.focus = id
	}
	s.links[id] = next
	return next
}

// nodeAt is the lookup half of link without the commit: the node unit id
// would be linked to at p. Read-only queries (the planner's +0x339 reads)
// use it so they neither relink nor move a focus.
func (s *nodeStream) nodeAt(id int32, p [3]float32) *streamNode {
	if s == nil {
		return nil
	}
	if n, _, _ := s.lookup(id, p); n != nil {
		return n
	}
	return s.links[id]
}

// lookup is 0x54A2C0 (dis 0x54A2C0..0x54A422) for unit id at p:
//  1. the current node and sector are kept when the sector's member box
//     +0x20 holds p (0x60D5F0, inclusive, 3-D);
//  2. the candidates are the nodes whose box holds p (0x429090); the scan
//     starts at the current node when its box +8 holds p, then the
//     candidates in order: the first scene sector (+0x6C, count +0x64) whose
//     member box holds p gives node and sector (found);
//  3. else the node is the current one when its box holds p, else the first
//     candidate, else nil (0x4FEE60 then keeps +0x339), the sector unchanged.
//
// Only a loaded node has sectors (the load 0x4F2F80 creates them, the
// unload 0x449780 frees them). 0x429090 fills the candidates by the
// pre-order walk 0x54AD90 of the world's node tree with the degenerate box
// of p (node_tree.go) [C i71 Q4a]; the order differs from the node list
// only where node boxes overlap.
func (s *nodeStream) lookup(id int32, p [3]float32) (*streamNode, sectorRef, bool) {
	cur := s.links[id]
	if sec, ok := s.sectors[id]; ok && cur != nil && sec.n != nil && sec.box().has(p) {
		return cur, sec, true
	}
	cands := s.candidates(box3{min: p, max: p})
	inCur := cur != nil && cur.box.has(p)
	scan := cands
	if inCur {
		scan = append([]*streamNode{cur}, cands...)
	}
	for _, n := range scan {
		if n.state == nodeUnloaded {
			continue
		}
		for i := range n.stage.Sectors {
			if r := (sectorRef{n, i}); r.box().has(p) {
				return n, r, true
			}
		}
	}
	switch {
	case inCur:
		return cur, sectorRef{}, false
	case len(cands) > 0:
		return cands[0], sectorRef{}, false
	}
	return nil, sectorRef{}, false
}

// dropSectors clears the sector of every unit in node n's sectors (the
// hide 0x41FCC0 of its units on the unload, +0x345 = 0).
func (s *nodeStream) dropSectors(n *streamNode) {
	for id, r := range s.sectors {
		if r.n == n {
			delete(s.sectors, id)
		}
	}
}

// switchFocus is the camera-set write of 0x42F9C0 (dis 0x42FACE..0x42FAF6):
// when the new controlled unit's node (+0x339) has a camera set (+0x60, i.e.
// the node is loaded), the set follows the new unit (0x428B00).
func (s *nodeStream) switchFocus(id int32, p [3]float32) {
	if n := s.link(id, p); n != nil && n.state != nodeUnloaded {
		n.focus = id
	}
}

// startStream builds the node stream of the session's world and runs the
// mission-start stream of 0x41C810 around the main character (unit +0xE,
// 0x41B3C0(0x4203C0())). The unload hook clears the body polygons on the
// node's mesh for the mission actors and the combat units (0x6AD450).
func (ps *playSession) startStream() {
	mp := ps.mp
	if mp == nil || mp.world == nil || mp.stage == nil || len(mp.world.Stages) == 0 {
		return
	}
	s := newNodeStream(mp.world.Stages)
	if s.node(mp.stage) == nil {
		return // a stage outside the world's node list (tests)
	}
	s.setFrame(mp.stage.Origin)
	s.controlled = func() int32 { return ps.recno }
	s.onUnload = func(st *world.Stage) {
		mp.clearBodiesOn(st.Nav)
		ps.cb.clearBodiesOn(st.Nav)
		ps.nodeScenes.hide(st) // node_scene.go
		ps.streamChanged()
	}
	s.onLoad = func(st *world.Stage) {
		ps.nodeScenes.show(st)
		ps.streamChanged()
		if sc := mp.script; sc != nil && !sc.streamQuiet {
			sc.noteStreamIn(st) // 0x4F2F80 -> 0x450EA0: the node's .stg triggers (section 19)
		}
	}
	if sc := mp.script; sc != nil {
		s.notice = func(n gscript.SMSNotice) {
			ws := sc.State()
			ws.Notices = append(ws.Notices, n)
		}
	}
	mp.stream = s
	ps.nodeScenes = newNodeScenes(ps) // node_scene.go
	s.link(ps.recno, mp.worldPoint(ps.pos))
	for _, a := range mp.actors { // the spawn position commits (0x4FED00 -> 0x4FEE60)
		s.link(a.recno, mp.worldPoint(a.pos))
	}
	if mp.ents != nil { // the units without an actor commit at their record position
		mp.ents.Units.ForEachLive(func(recno int32, u *entities.Unit) {
			if recno != ps.recno && mp.actorByRecno(recno) == nil {
				s.link(recno, [3]float32{u.X, u.Y, u.Z})
			}
		})
	}
	s.seed(mp.worldPoint(ps.pos))
	ps.showByNode() // 0x4329E0 shows the units linked to each loaded node
}

// showByNode is the show / hide of the units by the stream state of their
// node (+0x339 -> +0x43): the position commit 0x4FEE60 shows a hidden unit
// (+0x2ED == 0) linked to a loaded node (0x442820) and hides a shown one
// linked to an unloaded node (0x41FCC0); the node load 0x4329E0 shows the
// units of its list (+0x8C) and the unload 0x42AC40 hides them (+0x90). In
// the port a shown unit is one with a mission actor (drawn, run by the AI
// and the combat sim), as for the script's unit changes (mission_script.go):
// a unit linked to a loaded node gets one, a unit linked to an unloaded node
// loses it, a unit never linked keeps its state. The main character is
// always shown. Units go in recno order; the actor cap of mission_preview
// holds.
func (ps *playSession) showByNode() {
	mp := ps.mp
	s, sc := mp.stream, mp.script
	if s == nil || mp.ents == nil || mp.nodeActor == nil {
		return
	}
	added := false
	shown := make(map[int32]*missionActor, len(mp.actors))
	for _, a := range mp.actors {
		shown[a.recno] = a
	}
	mp.ents.Units.ForEachLive(func(recno int32, _ *entities.Unit) {
		if recno == ps.recno || (sc != nil && int(recno) == sc.main) {
			return
		}
		n := s.links[recno]
		if n == nil {
			return
		}
		a := shown[recno]
		switch {
		case n.state == nodeUnloaded && a != nil:
			ps.parkActor(a) // 0x41FCC0
		case n.state != nodeUnloaded && a == nil && len(mp.actors) < maxMissionActors:
			if ps.unpark(recno) != nil { // 0x442820
				added = true
			} else if a := mp.nodeActor(recno); a != nil {
				mp.actors = append(mp.actors, a)
				if ps.cb != nil && ps.cb.addUnit != nil {
					ps.cb.addUnit(int(recno), a, a.unit, false, a.nation)
				}
				if ps.ai != nil {
					ps.ai.addActor(a)
				}
				added = true
			}
		}
	})
	if added {
		if ps.cb != nil {
			sortInts(ps.cb.order)
		}
		if ps.ai != nil {
			sortInts(ps.ai.order)
		}
	}
}

// parkedUnit is a hidden unit's simulation state: its actor (position,
// mover and orders), combat unit and AI entry, kept while its node is
// unloaded.
type parkedUnit struct {
	a       *missionActor
	cu      *cunit
	en      *aiEnt
	inOrder bool // en was in the AI tick order
}

// parkActor is the hide 0x41FCC0 of a shown unit on an unloaded node: the
// unit leaves the drawn world (+0x2ED = 0; its models leave their scene
// sectors, 0x5EFDB0, and its sector link +0x345 is cleared) but its record
// stays as it was: neither the hide nor the unload 0x42AC40 touches the
// unit's orders, AI state or position. The port takes the actor out of the
// drawn and simulated lists and keeps its state (parked) for the next show.
// [PORT] The original keeps running a hidden unit's update (no +0x2ED test
// in the unit update; only the hit, reach and interaction gates 0x5048B0,
// 0x5051E0, 0x49A010, 0x505820 skip it); the port freezes it until shown.
func (ps *playSession) parkActor(a *missionActor) {
	rec := int(a.recno)
	p := &parkedUnit{a: a}
	if ps.cb != nil {
		p.cu = ps.cb.units[rec]
	}
	if ps.ai != nil {
		p.en = ps.ai.ents[rec]
		p.inOrder = slices.Contains(ps.ai.order, rec)
	}
	ps.removeMissionActor(a)
	if ps.parked == nil {
		ps.parked = map[int32]*parkedUnit{}
	}
	ps.parked[a.recno] = p
}

// unpark is the show 0x442820 of a parked unit: the same actor, combat unit
// and AI entry return with the state they had; nil when recno is not parked.
func (ps *playSession) unpark(recno int32) *missionActor {
	p := ps.parked[recno]
	if p == nil {
		return nil
	}
	delete(ps.parked, recno)
	rec := int(recno)
	ps.mp.actors = append(ps.mp.actors, p.a)
	if ps.cb != nil && p.cu != nil {
		ps.cb.units[rec] = p.cu
		ps.cb.order = append(ps.cb.order, rec)
		sortInts(ps.cb.order)
	}
	if ps.ai != nil && p.en != nil {
		ps.ai.ents[rec] = p.en
		if p.inOrder {
			ps.ai.order = append(ps.ai.order, rec)
			sortInts(ps.ai.order)
		}
	}
	return p.a
}

// shownAt is the show state a script position set leaves unit recno in
// (the commit 0x4FEE60 at the record position): with a node stream, linked
// to a loaded node (a unit outside every node box keeps its node, a unit
// never linked stays hidden); without one, on the stage in play.
func (ps *playSession) shownAt(recno int32, u *entities.Unit) bool {
	s := ps.mp.stream
	if s == nil {
		return ps.mp.stage.Contains(u.X, u.Y)
	}
	n := s.link(recno, [3]float32{u.X, u.Y, u.Z})
	return n != nil && n.state != nodeUnloaded
}

// streamChanged drops what was built from the loaded nodes when one loads
// or unloads: the AI's sight quads (anti-portals and gate polygons of the
// loaded meshes, search_los.go).
func (ps *playSession) streamChanged() {
	if ps.ai != nil {
		ps.ai.losBuilt, ps.ai.losSet, ps.ai.losNode, ps.ai.losByNode = false, nil, nil, nil
		if ps.ai.paths != nil {
			ps.ai.paths.nav = nil // the Displace walk world (path_block.go navWorld)
		}
	}
}

// wireStreamTicker gates the deferred stream on the HUD's SMS ticker: the
// change runs once "Loading map..." has reached the ticker and holds
// (DAT_00A48C5E == 3). A row 13 line still waiting in WorldState.Notices has
// not been pushed (0x6E5700 resets the state at once in the original).
func (ps *playSession) wireStreamTicker(sc *missionScript, hud *hudRuntime) {
	s := ps.mp.stream
	if s == nil || hud == nil {
		return
	}
	s.held = func() bool {
		if sc != nil {
			for _, n := range sc.State().Notices {
				if n.Table == "" && n.Row == ui.SMSLoading && !n.Retext {
					return false
				}
			}
		}
		return hud.sms.Holding()
	}
}

// streamFrame is the per-frame node stream of 0x44C800: the node links of
// the main character and the mission actors (the position commit 0x4FEE60 of
// the unit updates that ran this frame), then the stream step around the
// camera pivot (the current slot's output pivot +0x54, world coordinates)
// with the cut-scene byte DAT_00A5D384.
func (ps *playSession) streamFrame() {
	s := ps.mp.stream
	if s == nil {
		return
	}
	s.link(ps.recno, ps.mp.worldPoint(ps.pos))
	for _, a := range ps.mp.actors {
		s.link(a.recno, ps.mp.worldPoint(a.pos))
	}
	p := ps.cam.Pose
	s.frame(ps.mp.worldPoint([3]float32{p.X, p.Y, p.Z}), ps.cutActive())
	ps.showByNode()
	ps.sampleZones() // 0x425FC0 on every loaded node's camera set (node_camera.go)
}

// streamSwitchFocus is the camera-set focus write of the rebind 0x42F9C0 for
// the new controlled unit at its position.
func (ps *playSession) streamSwitchFocus(target int32) {
	if s := ps.mp.stream; s != nil {
		s.switchFocus(target, ps.mp.worldPoint(ps.pos))
	}
}
