package structure

import (
	"joanofarc/internal/physics"
	"joanofarc/internal/world"
)

// Walk-mesh blockers of the structures [C: dq.py f / dis.sh of 0x48D4B0,
// 0x48C670, 0x48C4D0, 0x493060, 0x4289B0, 0x493680, 0x478B40, 0x4A9180,
// 0x4386B0, 0x6AFB10, 0x6AF710].
//
//   - GATE 0x48D4B0(insert): nothing for a notBlock type. A type with
//     HasBoundingBox writes its box T+0x1C7 through 0x6AFB10 (any vertex,
//     dis 0x48D75B: push 0); any other gate writes the one polygon under its
//     position through 0x6AF710 and, when that succeeded, switches the model
//     collision kind (T+0x1E9 on insert, 0 on removal). The show path
//     0x48C670 inserts for a closed gate and removes for an open one; the
//     tick 0x48C4D0 removes when the open clip ends and retries the insert
//     of a pending close until it succeeds.
//   - OBSTACLE 0x493060(insert): the box T+0x1C7 whatever HasBoundingBox
//     says, world-aligned at the item position when the item has no
//     rotation, else in the rotation + position frame (no model scale), any
//     vertex (dis 0x49314F: push 0); on success the model collision kind
//     follows (T+0x1E9 / 0). The show path 0x4289B0 inserts; the handler
//     0x493680 removes once the obstacle is destroyed.
//   - WALL 0x478B40(state): only with HasBoundingBox; the box in the model
//     matrix, every vertex (dis 0x478BEF: push 1). The flag +0xE4
//     (NavApplied) is set by the tick 0x4A9180 for a wall with level > 0 that
//     is shown, whatever the write returned, and cleared with a removal when
//     the add-model's fade ends; the show hook 0x4386B0 re-applies it.
//   - HOUSE: no caller of either writer.
//
// The layer argument comes from ItemUsage T+0x1E7: AI (1) -> 1, MAIN (2) ->
// 0, BOTH (0) -> -1.

// navLayer maps ItemUsage to the layer argument of the writers.
func (p *Proto) navLayer() int {
	switch p.ItemUsage {
	case 1:
		return 1
	case 2:
		return 0
	}
	return -1
}

// modelBox is the type's navigation box in the model matrix (0x60EF80 of the
// item model: position, heading, scale), as the gate and wall writers pass
// it. An identity matrix takes the writer's world-aligned branch (0x6AB4E0
// compares the matrix with the identity).
func (s *Structure) modelBox() world.NavBox {
	b := world.NavBox{Pos: s.Pos, Yaw: s.Yaw, Scale: s.Scale}
	copy(b.Min[:], s.Proto.NavBox[:3])
	copy(b.Max[:], s.Proto.NavBox[3:])
	b.Oriented = s.Pos != [3]float32{} || s.Yaw != 0 || s.Scale != 1
	return b
}

// obstacleBox is the box 0x493060 passes: both corners plus the item
// position and no matrix for an item without rotation, else the rotation and
// position frame.
func (s *Structure) obstacleBox() world.NavBox {
	var b world.NavBox
	copy(b.Min[:], s.Proto.NavBox[:3])
	copy(b.Max[:], s.Proto.NavBox[3:])
	if s.Yaw == 0 {
		for i := range 3 {
			b.Min[i] += s.Pos[i]
			b.Max[i] += s.Pos[i]
		}
		return b
	}
	b.Oriented, b.Pos, b.Yaw, b.Scale = true, s.Pos, s.Yaw, 1
	return b
}

// writeBox runs 0x6AFB10 for s and keeps the ids of the polygons s holds
// blocked. Without a mesh host the write succeeds with no polygon, as the
// original's does with no footprint record.
func (st *Set) writeBox(s *Structure, b world.NavBox, blocked, allVerts bool) bool {
	if st.NavBox == nil {
		return true
	}
	ok, ids := st.NavBox(b, s.Proto.navLayer(), blocked, allVerts)
	if !ok {
		return false
	}
	if blocked {
		s.NavPolys = append(s.NavPolys, ids...)
	} else {
		s.NavPolys = nil
	}
	return true
}

// gateBlock is 0x48D4B0(on) past the occupied test: true when the write
// happened. A set without a mesh host keeps the flag only.
func (st *Set) gateBlock(s *Structure, on bool) bool {
	if s.Proto.NotBlock {
		return false
	}
	switch {
	case s.Proto.HasBox:
		if !st.writeBox(s, s.modelBox(), on, false) {
			return false
		}
	case st.NavPoint != nil:
		id := st.NavPoint(s.Pos, s.Proto.navLayer(), on)
		if id == 0 {
			return false
		}
		if on {
			s.NavPolys = []int32{id}
		} else {
			s.NavPolys = nil
		}
		// 0x48D4B0: on success for a gate without HasBoundingBox, switches
		// model collision kind (+0xB8 = T+0x1E9 on insert, 0 on removal).
		s.CollisionOff = !on
	default:
		s.CollisionOff = !on
	}
	if s.Blockers != on {
		s.Blockers = on
		st.changed(s)
	}
	return true
}

// obstacleBlock is 0x493060(on): the box write and, on success, the model
// collision kind.
func (st *Set) obstacleBlock(s *Structure, on bool) bool {
	if !st.writeBox(s, s.obstacleBox(), on, false) {
		return false
	}
	s.NavRemoved, s.CollisionOff = !on, !on
	st.changed(s)
	return true
}

// wallBlock is 0x478B40(on).
func (st *Set) wallBlock(s *Structure, on bool) bool {
	if !s.Proto.HasBox {
		return false
	}
	return st.writeBox(s, s.modelBox(), on, true)
}

// wallNavTick is the tail of the wall tick 0x4A9180: a standing wall whose
// flag is clear requests its block and sets the flag, whatever the writer
// answered (a body in the box leaves the flag set without a block).
func (st *Set) wallNavTick(s *Structure) {
	if s.Level > 0 && !s.NavApplied {
		st.wallBlock(s, true)
		s.NavApplied = true
	}
}

// SyncNav is the show path of every structure (the model creation slot
// vtbl+0x10 and the wall's show hook vtbl+0x2C, both run by the base show
// 0x4227C0): a closed gate inserts and an open one removes (0x48C670), an
// obstacle inserts (0x4289B0), and a wall re-applies its flag (0x4386B0:
// flag clear -> removal; flag set with HP 0 -> flag cleared and removal;
// else insert). The engine calls it once the mesh host is attached and
// after a save restore; the port shows every structure of the loaded stage
// [PORT: no per-sector hide / show].
func (st *Set) SyncNav() {
	for _, s := range st.items {
		if s.Removed {
			continue
		}
		switch s.Proto.Class {
		case ClassGate:
			switch s.State {
			case GateOpen:
				st.gateBlock(s, false)
			case GateClosed:
				if s.Proto.NotBlock || st.GatewayBlocked == nil || !st.GatewayBlocked(s) {
					st.gateBlock(s, true)
				}
			}
		case ClassObstacle:
			st.obstacleBlock(s, true)
		case ClassWall:
			switch {
			case !s.NavApplied:
				st.wallBlock(s, false)
			case s.HP == 0:
				s.NavApplied = false
				st.wallBlock(s, false)
			default:
				st.wallBlock(s, true)
			}
		}
	}
}

// Reshow is the show path after a save load (0x41EA60 deletes and re-reads
// the items and units, then the stage shows them again): SyncNav with the
// body generation advanced, since every physics body is rebuilt asleep and
// holds no walk polygon until it wakes.
func (st *Set) Reshow() {
	st.Generation++
	st.SyncNav()
}

// BlocksMoveAt reports whether a body of wall clearance r at p (stage-local,
// the mesh's frame) is refused by a walk polygon s holds blocked: a closed
// gate (0x48D4B0), a standing obstacle (0x493060) or a wall with its
// navigation box applied (0x478B40). The original has no such query: the
// polygon test 0x6718C0 gives a blocked polygon no point and, for a body
// with a clearance radius (0x6B08E0: 0 for bodies on foot, a third of the
// larger extent for mounts, the larger extent for vehicles), fails within
// that radius of a side whose far polygon is blocked (walking through open
// neighbours, 0x671CB0). The port uses the same two tests to attribute a
// refused step to a structure. Houses never block: no house code calls a
// state writer.
func BlocksMoveAt(s *Structure, nav *world.NavMesh, p [3]float32, r float32) bool {
	if s == nil || s.Removed || nav == nil || len(s.NavPolys) == 0 {
		return false
	}
	for _, id := range s.NavPolys {
		if q := nav.Poly(id); q != nil && q.State == world.PolyBlocked && nav.Contains(q, p[0], p[1], 0, true) {
			return true
		}
	}
	if r <= 0 {
		return false
	}
	return nav.BlockedWithin(nav.GlobalPolygon(p[0], p[1], p[2]), p[0], p[1], r, func(id int32) bool {
		for _, own := range s.NavPolys {
			if own == id {
				return true
			}
		}
		return false
	})
}

// Solid is the structure's entry in the physics body list for the model
// overlap 0x6A31D0: an item whose type has NeedCollision (T+0x1C2) owns a
// body once shown (0x4227C0 -> 0x6ADBF0), with the shape of the .pro
// CollisionType block (T+0x1E9, copied to model +0xB8 by 0x41E850) in the
// model matrix. ok is false for an item without a body; a removed blocker
// (CollisionOff: model +0xB8 = 0) has kind none and never overlaps.
// [PORT] A NeedCollision type without a CollisionType block (shipped:
// Trapdoor.pro only) gets the model file's bounding sphere from 0x41E850 in
// the original; the port gives it no shape.
func (s *Structure) Solid() (physics.Solid, bool) {
	if s.Removed || !s.Proto.NeedCollision {
		return physics.Solid{}, false
	}
	b := physics.Solid{Pose: physics.Pose{Pos: s.Pos, Yaw: s.Yaw, Scale: s.Scale}}
	if s.Proto.HasShape && !s.CollisionOff {
		b.Shape = s.Proto.Shape
	}
	return b, true
}
