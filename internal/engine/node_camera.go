package engine

// The per-frame camera-set step of every loaded world node: 0x44C800 calls
// 0x425FC0 for each node with +0x43 != 0 and a camera set +0x60 (node
// order, dis 0x44C840..0x44C8A4) [C: dq 0x44C800 l.46-50, 0x425FC0].
//
// The camera set (0x425DC0 memset 0x4C, filled by 0x425E20 on the node
// load 0x4F2F80) holds the focus unit [0] (nodeStream: streamNode.focus),
// the zone switch +0x16 (0x427CC0: 1 at the load; the bow range mode clears
// it on the hero's node in 0x42B3C0 and sets it again in 0x42B6E0 /
// 0x42AD50), the running track +0x18 (1-based, 0 none), the last sampled
// focus position +0x28..+0x30 and the z raise +0x34 = 50.0 (0x42480000).
//
// 0x425FC0(set):
//  1. a running animated track (+0x18 != 0 and record +2 == 1, i.e. a
//     start_cut_scene_camera track on this node's set) plays through
//     0x427D90 and nothing else happens;
//  2. else, when the focus unit exists (0x428B70) and +0x16 != 0: the focus
//     position is the unit's +0xE with z taken from its body floor +0x218
//     when it has a body (+0x2F5 -> +0x5C), plus +0x34;
//     - unchanged (0x60CED0, exact) while a zone runs: nothing;
//     - else the zone is kept while its box (record +0x48: x1 + ox, y1 + oy,
//       z1, x2 + ox, y2 + oy, z2, 0x429110) holds the point, otherwise the
//       first type-0 track (CreateCameraTrack, record +2 == 0) named
//       "SAMPLE" (map_name, record +0x27, 0x7C07B0) whose box holds it
//       (0x429BB0, 1-based);
//     - no zone: a zone that ran is left (0x429860(0)); a zone: the same
//       one is updated (0x426450), a new one started (0x4271F0, after
//       0x429860(2) when none ran);
//     - +0x18 = the zone, +0x28 = the point.
//
// No shipped stage .cm holds a CreateCameraTrack (type-0) block (34 files:
// size-0 arrays and the seven CreateCameraAnimatedTrack blocks of S2L1.cm,
// TestShippedNodeCamSetsHaveNoZones), so the zone search finds none and the
// step reduces to storing the focus point. [PORT] The zone camera calls
// 0x4271F0 / 0x426450 / 0x429860 and the type-0 box are not ported; a .cm
// with a type-0 "SAMPLE" track would not start a zone camera.

// nodeCamZOff is the camera set +0x34 = 50.0 written by 0x425E20.
const nodeCamZOff = 50.0

// nodeCamSet is the 0x425FC0 state of a node's camera set +0x60.
type nodeCamSet struct {
	zones bool       // +0x16
	zone  int        // +0x18 as a zone (1-based track index, 0 none)
	last  [3]float32 // +0x28..+0x30, world coordinates
	zOff  float32    // +0x34
}

// sampleZones is the 0x425FC0 loop of 0x44C800 over the loaded nodes.
func (ps *playSession) sampleZones() {
	s := ps.mp.stream
	if s == nil {
		return
	}
	for _, n := range s.nodes {
		if n.state != nodeUnloaded {
			ps.sampleZone(n)
		}
	}
}

// sampleZone is 0x425FC0 on the camera set of node n.
func (ps *playSession) sampleZone(n *streamNode) {
	if cc := ps.cutCam; cc != nil && cc.stage && cc.node == n {
		return // branch 1: the node's track plays (cutCamera.advance, 0x427D90)
	}
	set := &n.cam
	p, ok := ps.focusPoint(n.focus)
	if !ok || !set.zones {
		return
	}
	p[2] += set.zOff
	if p == set.last && set.zone != 0 {
		return
	}
	set.zone = 0 // no type-0 "SAMPLE" track in any shipped node (see above)
	set.last = p
}

// focusPoint is the focus unit's +0xE in world coordinates with the body
// floor +0x218 as z when the unit has a placed body (bodyFloorOf: the
// main character's combat body, a shown unit's actor body; a hidden unit
// has none); false when the unit does not exist (0x428B70).
func (ps *playSession) focusPoint(rec int32) ([3]float32, bool) {
	mp := ps.mp
	var p [3]float32
	switch {
	case rec == 0:
		return p, false
	case rec == ps.recno:
		p = mp.worldPoint(ps.pos)
	case mp.actorByRecno(rec) != nil:
		p = mp.worldPoint(mp.actorByRecno(rec).pos)
	default:
		if mp.ents == nil {
			return p, false
		}
		u, live := mp.ents.Units.Get(rec)
		if !live {
			return p, false
		}
		return [3]float32{u.X, u.Y, u.Z}, true
	}
	if ps.cb != nil {
		if f, ok := ps.cb.bodyFloorOf(rec); ok {
			p[2] = f
		}
	}
	return p, true
}

// setHeroZones is 0x427CC0(on) on the camera set of the main character's
// node (+0x339 -> +0x60; nothing while that node is unloaded): a change
// clears the running zone +0x18.
func (ps *playSession) setHeroZones(on bool) {
	s := ps.mp.stream
	if s == nil {
		return
	}
	n := s.links[ps.recno]
	if n == nil || n.state == nodeUnloaded {
		return
	}
	if n.cam.zones != on {
		n.cam.zone = 0
	}
	n.cam.zones = on
}
