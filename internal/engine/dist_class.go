package engine

import (
	"joanofarc/internal/entities"
	"joanofarc/internal/physics"
)

// unitOffDistClass is unit +0x22 (i32): the distance class 0x508880 that the
// unit loop 0x51E280 stores for every unit of the current world before the
// unit's update and AI think (`*(iVar4 + 0x22) = 0x508880()`, 0x51E280 l.49-50)
// [C FACTS i36].
const unitOffDistClass = 0x22

// storeDistClasses is that write, run before the AI tick. 0x508880: no main
// character record (0x428B70(DAT_00A5B9E8)) gives 4; the main character
// itself 1; otherwise the planar d^2 from the reference point gives 1 / 2 /
// 3 / 4 by 4e6 / 1.6e7 / 6.4e7 (physics.DistanceClass). The reference is the
// main character's feet (+0x0E, +0x12), or in the RTS controller mode
// (DAT_00A5B9F8 == 4) the render camera pose x, y: 0x6140A0 copies the ten
// pose dwords at camera +0xA0 ({mode, x, y, z, h, v, roll, dist, fov, ortho},
// i1 4.2 / FACTS l.185) and 0x508880 reads words 1 and 2 (dis 0x5088D8-
// 0x5088FF), the port's camera Pose.X / Pose.Y. Positions are the stage-local
// actor positions; a unit without an actor uses its record position.
func (ps *playSession) storeDistClasses() {
	if ps == nil || ps.mp == nil || ps.mp.ents == nil {
		return
	}
	units := ps.mp.ents.Units
	main := ps.recno
	_, heroPresent := units.Get(main)
	ref := ps.pos
	if ps.rts != nil && ps.rts.Active && ps.cam != nil {
		ref = [3]float32{ps.cam.Pose.X, ps.cam.Pose.Y, ps.cam.Pose.Z}
	}
	st := ps.mp.stage
	units.ForEachLive(func(r int32, u *entities.Unit) {
		c := 4
		switch {
		case !heroPresent:
		case r == main:
			c = 1
		default:
			var p [3]float32
			if a := ps.mp.actorByRecno(r); a != nil {
				p = a.pos
			} else if st != nil {
				p[0], p[1] = st.ToLocal(u.X, u.Y)
			} else {
				p[0], p[1] = u.X, u.Y
			}
			dx, dy := ref[0]-p[0], ref[1]-p[1]
			c = physics.DistanceClass(dy*dy+dx*dx, false, true)
		}
		wrI32(u.Raw[:], unitOffDistClass, c)
	})
}
