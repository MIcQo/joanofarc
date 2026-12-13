package physics

import "joanofarc/internal/world"

// WorldGround adapts a world for movers.
func WorldGround(w *world.World) GroundFunc {
	return func(x, y, z float32) (float32, bool) { return w.GroundHeight(x, y, z) }
}
