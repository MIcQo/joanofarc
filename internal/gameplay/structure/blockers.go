package structure

// BlocksMoveAt reports whether the structure stops a unit of radius r at p
// (same frame as itemPos): a closed gate with its navigation blockers in
// place (Blockers, 0x48D4B0) or an obstacle whose navigation box was not
// removed (0x493060), tested on the footprint rectangle grown by r [H: the
// original inserts the blockers into the navigation data (0x6AFB10) and the
// physics body collides with the model; walls and houses are part of the
// stage navigation mesh and are not tested here].
func BlocksMoveAt(s *Structure, itemPos, p [3]float32, r float32) bool {
	if s == nil || s.Removed {
		return false
	}
	switch s.Proto.Class {
	case ClassGate:
		if !s.Blockers {
			return false
		}
	case ClassObstacle:
		if s.NavRemoved || s.CollisionOff {
			return false
		}
	default:
		return false
	}
	if s.Proto.Width <= 0 || s.Proto.Height <= 0 {
		return false
	}
	return footprint(s, itemPos, p, int(r))
}
