package engine

import (
	"cmp"
	"math"
	"slices"

	"joanofarc/internal/entities"
	"joanofarc/internal/physics"
)

// AI world queries: the grid line of sight 0x5130A0, the incoming-projectile
// scan 0x467C30, the aim test 0x652F80, the mounted / far test behind the
// RTS_MOVE_TO radius and the unit +0x114 read of the special-general attack.

// losStep is the ray step and grid cell of 0x5130A0: _DAT_009D0748 = 64.0
// (dis 0x51311A, 0x5131FB, 0x513218). It is the PFD height-grid cell of every
// shipped stage (257 x 257 / 221 x 221 vertices, node +0x4C = 256 / 220
// cells of 64 units [C i12 2.4, doc 04 .pfd]).
const losStep = 64.0

// losEyeZ is the start height above the shooter's feet: _DAT_009CFC18 = 50.0
// (dis 0x513180-0x513189).
const losEyeZ = 50.0

// TerrainBlocked is 0x5130A0 (this = u, arg t) [C: decompile + dis
// 0x5130A0-0x5133CC]:
//   - t without a unit record (0x428B70) is blocked (returns 1);
//   - n = ftol(|t - u| / 64.0) over the 3-D feet positions; n == 0 is clear;
//   - the ray starts at u's feet with z + 50 and advances by (t - u) / n per
//     sample (float32 steps, so it ends at t's feet + 50); the first sample is
//     u's own position;
//   - each sample reads the node height grid (unit +0x339 node, only when its
//     stream state +0x43 != 0 and 0x5600C0(1) gives a PFD): cell =
//     ftol((x - node +0x44) / 64.0), ftol((y - node +0x48) / 64.0); the walk
//     stops (not blocked) when a cell index is > the node grid dims (+0x4C /
//     +0x4E) or < 0; it is blocked when float(int16 grid value 0x4C59D0) > z.
//   - a second walk continues from the same sample index on t's node.
//
// Port: positions are in the play frame (the frame of the stage in play), so
// the node origin is the node's origin relative to that frame; the node is
// the unit's +0x339 (sectorOf, path_share.go) and its grid is read only while
// it is loaded (nodeLoaded); the node dims are the PFD grid's W / H
// (Cols-1 / Rows-1, the same .stg CreateGrid values [C i12 2.4]). When u has
// no node the original reads an uninitialised counter for the second walk
// (-0x24(%ebp) is set only at 0x5131CE); the port starts that walk at sample
// 0, which is unreachable for an AI shooter (it always has a body on a
// loaded node).
func (rt *aiRuntime) TerrainBlocked(u, t int) bool {
	te, ok := rt.ents[t]
	if !ok {
		return true // 0x428B70(t) != 0
	}
	ue := rt.get(u)
	a, b := rt.stagePos(ue), rt.stagePos(te)
	dx, dy, dz := float64(b[0]-a[0]), float64(b[1]-a[1]), float64(b[2]-a[2])
	l := float32(math.Sqrt(dx*dx + dy*dy + dz*dz)) // D3DXVec3Length, fstps -0xC
	n := int32(float64(l) / losStep)               // __ftol truncates
	if n == 0 {
		return false
	}
	// fidivl n then fstps: one rounding to float32.
	sx := float32((float64(b[0]) - float64(a[0])) / float64(n))
	sy := float32((float64(b[1]) - float64(a[1])) / float64(n))
	sz := float32((float64(b[2]) - float64(a[2])) / float64(n))
	x, y, z := a[0], a[1], a[2]+losEyeZ
	i := int32(0)
	walk := func(en *aiEnt) bool {
		st := rt.sectorOf(en)
		if st == nil || st.Nav == nil || st.Nav.Grid == nil || !rt.nodeLoaded(st) {
			return false
		}
		g := st.Nav.Grid
		w, h := g.Cols-1, g.Rows-1
		o := rt.ps.mp.stage.Origin
		ox, oy := st.Origin[0]-o[0], st.Origin[1]-o[1] // node +0x44 / +0x48 in the play frame
		for ; i < n; i++ {
			cx := int32(float64(x-ox) / losStep)
			cy := int32(float64(y-oy) / losStep)
			if cx > w || cy > h || cx < 0 || cy < 0 {
				return false
			}
			if float32(int16(g.At(int(cx), int(cy)))) > z {
				return true
			}
			x += sx
			y += sy
			z += sz
		}
		return false
	}
	return walk(ue) || walk(te)
}

// HeroGateRecno114 is the i32 at unit +0x114 of u itself (0x53ABD0, dis
// 0x53AD50-0x53AD5F: `cmpl $0, 0x114(ecx = u)`, then `cmpl $-2`). 0 for a
// unit without a record (the field's ctor value).
func (rt *aiRuntime) HeroGateRecno114(u int) int {
	r := rt.rec(u)
	if r == nil {
		return 0
	}
	return int(rdI32(r.Raw[:], entities.UnitOffHPRegenEnable))
}

// NearestHostileProjectile is 0x467C30("E", rng) with this = u [C: decompile
// + dis 0x467C30-0x467DBC; record layout from the ctor 0x507FC0]:
// throw_item_array 0xA48500 is walked from the slot count down to 1, skipping
// free slots, records whose flight item (+8) is gone (0x425D50), records whose
// shooter (+0x2A, written from the shooter's recno by 0x507FC0) has no unit
// record (0x428B70), and, when u has a target (+0x2D7 != 0), records whose
// shooter is not that target. Filter 'E' keeps shooters for which 0x5094D0(u,
// shooter) holds: the shooter is alive or the main character, and hostile.
// Among those with 3-D length_sq(u feet - item +0x56) <= float(rng*rng) the
// first one seeds the best and a later one replaces it only when strictly
// nearer, so ties keep the highest recno. The result is the flight item's
// recno (+4); the port's flight item is the shot itself, so it is the shot's
// slot recno (shot_slots.go), which RotationToProjectile resolves. Every
// caller (0x538C90, 0x539A40, 0x53A060, 0x5392D0) passes "E".
func (rt *aiRuntime) NearestHostileProjectile(u, rng int) int {
	if rt.cb == nil || len(rt.cb.shots) == 0 {
		return 0
	}
	me := rt.get(u)
	p := rt.stagePos(me)
	lim := float32(rng * rng)
	shots := slices.Clone(rt.cb.shots)
	slices.SortFunc(shots, func(a, b *shot) int { return cmp.Compare(b.recno, a.recno) })
	best, found := float32(-1), 0
	for _, sh := range shots {
		if sh.dead {
			continue // flight item removed (0x425D50)
		}
		se, ok := rt.ents[sh.shooter]
		if !ok {
			continue // 0x428B70(+0x2A)
		}
		if me.target != 0 && sh.shooter != me.target {
			continue
		}
		if rt.cb.dead(sh.shooter) && sh.shooter != rt.hero {
			continue // 0x5094D0: a dead shooter other than the main character
		}
		if !rt.hostile(me, se) {
			continue
		}
		q := sh.pr.Pos
		dx, dy, dz := float64(q[0]-p[0]), float64(q[1]-p[1]), float64(q[2]-p[2])
		d2 := float32(dx*dx + dy*dy + dz*dz) // D3DXVec3LengthSq
		if d2 <= lim {
			if best == -1 {
				found, best = int(sh.recno), d2
			}
			if d2 < best {
				found, best = int(sh.recno), d2
			}
		}
	}
	return found
}

// RotationToProjectile is 0x653000(u, item) for the flight item returned by
// NearestHostileProjectile (0x538C90 l.106, 0x539A40 l.90, 0x53A060 l.93,
// 0x5392D0 l.91): the turn toward the item's position (+0x56, the shot's
// current position), in the same signed form as RotationToItem. 0 when the
// shot has gone.
func (rt *aiRuntime) RotationToProjectile(u, p int) int {
	if rt.cb == nil {
		return 0
	}
	sh := rt.cb.shotByRecno(p)
	if sh == nil {
		return 0
	}
	en := rt.get(u)
	return int(wrap180(physics.HeadingTo(rt.stagePos(en), sh.pr.Pos) - rt.heading(en)))
}

// AimError is 0x652F80(u, e) [C: decompile + dis 0x652F80-0x652FDB]: 0 when
// either unit has no record (0x428B70), else ftol(0x505960(u, e)): the
// relative angle heading - bearing wrapped to [-180, 180] (0x505A00 [C i17
// Q4.16], the same angle as the search's ang1 test), 0 when the feet x and y
// coincide, truncated toward zero.
func (rt *aiRuntime) AimError(u, e int) float32 {
	ue, ok1 := rt.ents[u]
	ee, ok2 := rt.ents[e]
	if !ok1 || !ok2 {
		return 0
	}
	a, b := rt.stagePos(ue), rt.stagePos(ee)
	if a[0] == b[0] && a[1] == b[1] {
		return 0 // 0x505A00 keeps local_30 = 0.0
	}
	rel := wrap180(rt.heading(ue) - physics.HeadingTo(a, b))
	return float32(int32(rel))
}

// BigReach is the non-class part of the RTS_MOVE_TO radius gate of 0x545EA0
// [C FACTS l.300, i30e R2]: 0x430190 != 0 (it returns the dword at unit
// +0x1E2, the mount link [C i21, i1]) or the stored unit +0x22 > 1 (the
// distance class 0x51E280 writes, storeDistClasses). The caller adds type
// class 8.
func (rt *aiRuntime) BigReach(u int) bool {
	r := rt.rec(u)
	if r == nil {
		return false
	}
	return rdI32(r.Raw[:], unitOffMount) != 0 || rdI32(r.Raw[:], unitOffDistClass) > 1
}
