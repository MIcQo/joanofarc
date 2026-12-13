package world

// Polygon segment walk 0x6736E0 [C i67 Q3a] (used by the share-mode path copy
// 0x6AC050). All coordinates are the record-local ints of the mesh.

// Walk results.
const (
	WalkInside = 0 // B lies inside the polygon, or degenerate (no exit side / tOut <= tIn)
	WalkExit   = 1 // the segment leaves through a side at C
	WalkMiss   = 2 // the segment does not overlap the polygon (not "blocked")
)

// Walk casts A -> B against polygon p (0x6736E0). On WalkExit, next is the
// 1-based id of the neighbour across the exit side (0 for a wall) and (cx, cy)
// the crossing point A + trunc((B-A)*tOut). next is 0 for every other result.
//
// Per side j (vertex j -> j+1, neighbour j) with den != 0 and 0 <= s <= den,
// t = num/den is a float32; the sign of the cross product (B-A) x (V1-V0)
// decides entry (cr < 0 -> tIn = t) or exit (tOut = t, next = the neighbour
// when it exists). The last matching side wins [C]. Products use int32
// arithmetic (wrap as 0x664B70). The float32 forms equal the original at
// 24-bit FPU precision (D3D default) [S i67 Q3a].
func (m *NavMesh) Walk(p *NavPoly, ax, ay, bx, by int32) (r int, next int32, cx, cy int32) {
	tIn, tOut := float32(1e10), float32(-1e10) // 0x501502F9 / 0xD01502F9
	n := len(p.Verts)
	for j := 0; j < n; j++ {
		v0, v1 := m.Points[p.Verts[j]], m.Points[p.Verts[(j+1)%n]]
		ex, ey := v1[0]-v0[0], v1[1]-v0[1]
		den := (by-ay)*ex - (bx-ax)*ey
		num := (v0[1]-ay)*ex - (v0[0]-ax)*ey
		sNum := (bx-ax)*(v0[1]-ay) - (by-ay)*(v0[0]-ax)
		if den < 0 {
			den, num, sNum = -den, -num, -sNum
		}
		if den == 0 || sNum < 0 || sNum > den {
			continue
		}
		t := float32(float64(num) / float64(den))
		cr := (bx-ax)*ey - (by-ay)*ex
		if cr < 0 {
			tIn = t
		} else {
			tOut = t
			if nb := p.Neighbors[j]; nb >= 0 {
				next = nb + 1
			}
		}
	}
	if !(tOut > tIn) {
		return WalkInside, 0, 0, 0
	}
	if tOut < 0 || tIn > 1 {
		return WalkMiss, 0, 0, 0
	}
	if tOut <= 1 {
		cx = ax + int32(float32(bx-ax)*tOut)
		cy = ay + int32(float32(by-ay)*tOut)
		return WalkExit, next, cx, cy
	}
	return WalkInside, 0, 0, 0
}
