package engine

import (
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
// [PORT] The port renders and simulates one stage (missionPreview.stage, the
// node the main character starts on); the other nodes carry their stream
// state, their camera-set focus and the unit links only. Loading a node is
// its state flip (every stage's data is read with the world); unloading one
// also clears the body polygons on its mesh (0x42AC40 -> 0x449780 ->
// 0x6AD450, onUnload).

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
	box   box3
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
	// pending is mission object +0x20 (a change is waiting for the ticker),
	// afterCut +0x21 (the cut-scene branch ran: stream at once next frame).
	pending, afterCut bool
	// links is unit +0x339 by unit id: the node the unit was last linked to
	// (0x437770), kept when the unit leaves every node box.
	links map[int32]*streamNode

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
}

// newNodeStream builds the node list of a world in CreateNode order, every
// node unloaded (ctor memset 0x41B5C0).
func newNodeStream(stages []*world.Stage) *nodeStream {
	s := &nodeStream{links: map[int32]*streamNode{}}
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
	n.focus = 0
	n.state = nodeUnloaded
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

// link is the node lookup 0x54A2C0 and relink 0x437770 of the position
// commit 0x4FEE60 for unit id at the world point p: the current node when its
// box holds p (inclusive, 0x60D5F0), else the first node whose box holds it,
// else the current node (a unit outside every box keeps its node, nil for a
// unit never linked). [PORT] The scene-sector boxes (node +0x6C) the
// original scans first are not loaded by the port; they lie inside their node,
// so they only break ties on the edges the square nodes share. On a relink a
// camera set that followed the unit moves to the new node (0x4FEE60
// dis 0x4FF0A2..0x4FF0F0): old focus == unit and the new node has a set.
func (s *nodeStream) link(id int32, p [3]float32) *streamNode {
	if s == nil {
		return nil
	}
	cur := s.links[id]
	next := s.nodeAt(id, p)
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
// would be linked to at p (its current node when the box holds p, else the
// first node holding p, else the current node). Read-only queries (the
// planner's +0x339 reads) use it so they neither relink nor move a focus.
func (s *nodeStream) nodeAt(id int32, p [3]float32) *streamNode {
	if s == nil {
		return nil
	}
	cur := s.links[id]
	if cur != nil && cur.box.has(p) {
		return cur
	}
	for _, n := range s.nodes {
		if n.box.has(p) {
			return n
		}
	}
	return cur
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
	s.controlled = func() int32 { return ps.recno }
	s.onUnload = func(st *world.Stage) {
		mp.clearBodiesOn(st.Nav)
		ps.cb.clearBodiesOn(st.Nav)
	}
	if sc := mp.script; sc != nil {
		s.notice = func(n gscript.SMSNotice) {
			ws := sc.State()
			ws.Notices = append(ws.Notices, n)
		}
	}
	mp.stream = s
	s.link(ps.recno, mp.worldPoint(ps.pos))
	for _, a := range mp.actors { // the spawn position commits (0x4FED00 -> 0x4FEE60)
		s.link(a.recno, mp.worldPoint(a.pos))
	}
	s.seed(mp.worldPoint(ps.pos))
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
}

// streamSwitchFocus is the camera-set focus write of the rebind 0x42F9C0 for
// the new controlled unit at its position.
func (ps *playSession) streamSwitchFocus(target int32) {
	if s := ps.mp.stream; s != nil {
		s.switchFocus(target, ps.mp.worldPoint(ps.pos))
	}
}
