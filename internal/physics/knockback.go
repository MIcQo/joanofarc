package physics

import (
	"math"

	"joanofarc/internal/world"
)

// KnockBack pushes pos away from source by dist units along the ground
// [H: the original knock-back motion was not decoded; S09 holds the knock-down
// force rules]. On a stage with navigation the push stops at the last point
// that still lies on a walkable polygon, so units are never knocked through
// walls or off wall walks. It returns the new position.
func KnockBack(w *world.World, pos, source [3]float32, dist float32) [3]float32 {
	dx, dy := float64(pos[0]-source[0]), float64(pos[1]-source[1])
	d := math.Hypot(dx, dy)
	if d == 0 || dist <= 0 {
		return pos
	}
	ux, uy := dx/d, dy/d
	const steps = 8
	out := pos
	for i := 1; i <= steps; i++ {
		s := float64(dist) * float64(i) / steps
		cand := [3]float32{pos[0] + float32(ux*s), pos[1] + float32(uy*s), out[2]}
		if w != nil {
			st := w.StageAt(cand[0], cand[1])
			if st == nil || st.Nav == nil {
				break
			}
			lx, ly := st.ToLocal(cand[0], cand[1])
			p := st.Nav.FindPolygon(lx, ly, out[2], 0)
			if p == nil {
				break
			}
			cand[2] = st.Nav.PolyHeight(p, lx, ly)
		}
		out = cand
	}
	return out
}
