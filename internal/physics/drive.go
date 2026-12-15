package physics

import (
	"math"

	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

// DriveInput is a directly controlled unit's movement request for one tick
// (the engine fills it from input.MoveIntent).
type DriveInput struct {
	Forward int     // +1 forward, −1 back
	Strafe  int     // +1 right, −1 left
	TurnDeg float32 // heading change, counter-clockwise positive
	Walk    bool
	// DexFactor is the dexterity speed bonus (DexSpeedFactor) for the walk, run
	// and diagonal gaits [C: 0x4F0B50]; 0 means no bonus (1).
	DexFactor float32
	// Body is the stored walk polygon of the driven body (DisplaceBody); nil
	// keeps the stateless polygon lookup of Displace.
	Body *BodyPoly
}

// BodyPoly is the stored walk polygon of a physics body that the substep of
// 0x6A45A0 checks with 0x6AE610 -> 0x6AE8E0 (the hero, body type 0) [C i69
// Q1]: Poly is +0x20E (nil = off the mesh), Floor is +0x218, the height of
// Poly under the body at the last relocation (0 when off the mesh, 0x6ADFD0).
type BodyPoly struct {
	Poly  *world.NavPoly
	Floor float32
}

// DriveResult reports what a drive step did.
type DriveResult struct {
	Pos     [3]float32
	Heading float32
	Moving  bool
	Gait    Gait // the speed used (Run, Walk, ShiftBack, ShiftLeft, ShiftRight, Diagonal)
	Blocked bool // the move was cut short by a wall
	// SlideTurn is set when the move slid along a blocking edge at
	// |cos| > 0.707 to the requested direction: the original then sets the
	// unit's desired heading (+0x1E) to SlideHeading (degrees) and, for the
	// controlled hero, lets the camera yaw follow [C: 0x6A9570, i34 3.1].
	SlideTurn    bool
	SlideHeading float32
}

// DriveDT is Drive for a step of dtMs game milliseconds: the distance moved is
// the per-second speed times dtMs (Drive is DriveDT at the nominal 33 ms).
func DriveDT(w *world.World, def resources.UnitDef, pos [3]float32, heading float32, in DriveInput, self world.Cylinder, others []world.Cylinder, dtMs int) DriveResult {
	r := DriveResult{Pos: pos, Heading: heading}
	r.Heading = float32(math.Mod(float64(heading+in.TurnDeg)+360, 360))
	if in.Forward == 0 && in.Strafe == 0 {
		return r
	}
	rad := float64(r.Heading) * math.Pi / 180
	fx, fy := math.Cos(rad), math.Sin(rad)
	rx, ry := fy, -fx // right of the heading
	dx := float64(in.Forward)*fx + float64(in.Strafe)*rx
	dy := float64(in.Forward)*fy + float64(in.Strafe)*ry
	n := math.Hypot(dx, dy)
	if n == 0 {
		return r
	}
	switch {
	case in.Forward != 0 && in.Strafe != 0:
		// Tasks 0x11-0x14 (fwd/back + left/right) all use the ShiftLeft speed
		// (+0xA4) [C: 0x4F0B50 cases 0x11..0x14], not the run speed.
		r.Gait = Diagonal
	case in.Forward > 0 && in.Walk:
		r.Gait = Walk
	case in.Forward > 0:
		r.Gait = Run
	case in.Forward < 0:
		r.Gait = ShiftBack
	case in.Strafe > 0:
		r.Gait = ShiftRight
	default:
		r.Gait = ShiftLeft
	}
	speed := float64(Speed(def, r.Gait)) * float64(TickScale(dtMs))
	if in.DexFactor > 0 && r.Gait != ShiftLeft && r.Gait != ShiftRight && r.Gait != ShiftBack {
		speed *= float64(in.DexFactor) // not for actions 0x0E/0x0F/0x10 [C: 0x4F0B50]
	}
	d := DisplaceBody(w, pos, [2]float32{float32(dx / n * speed), float32(dy / n * speed)}, self, others, in.Body)
	r.Pos, r.Moving, r.Blocked = d.Pos, d.Moving, d.Blocked
	r.SlideTurn, r.SlideHeading = d.SlideTurn, d.SlideHeading
	return r
}

// Displace moves a unit by step (world units) with the same wall, slide and
// push-out rules as Drive: a move that leaves the walkable polygons slides
// along the blocking edge or, failing that, along the fan (wallSlide), else
// is dropped. The wall clearance is self.WallRadius: 0 for the hero and AI
// units on foot, so their move is a point-in-polygon test and the slide uses
// the segment crossing (0x664C60) [C i58 Q5, CORRECTS i25 sec 3]. A body with
// a clearance tests walls within it (0x6718C0/0x671FB0) [C; H: a body already
// inside its clearance band tests with radius 0 so it cannot get stuck].
// self.Radius is only the cylinder push-out against others.
func Displace(w *world.World, pos [3]float32, step32 [2]float32, self world.Cylinder, others []world.Cylinder) DriveResult {
	return DisplaceBody(w, pos, step32, self, others, nil)
}

// DisplaceBody is Displace for a body that keeps its walk polygon (body !=
// nil): every candidate of the step (the move, the wall-slide candidates and
// the push-outs) is checked by relocating from the polygon the body held at
// the start of the step, as the substep of 0x6A45A0 does with 0x6AE610 and
// the wall slide 0x6A9570 does with the saved polygon (local_1ac / local_1b0,
// 0x6A45A0 l.1072-1093) [C i69 Q1]. The relocation is NavMesh.Relocate (rings
// 0..3 from the stored polygon, radius 0 for the hero; the global search
// GlobalPolygon when the body holds none). The accepted candidate's polygon
// and floor are stored in body; a rejected step leaves body unchanged, the
// restore of the saved state (block copy +0xC -> +0x142, l.1096-1104).
// Without a stored polygon the body moves as in Displace off the mesh.
func DisplaceBody(w *world.World, pos [3]float32, step32 [2]float32, self world.Cylinder, others []world.Cylinder, body *BodyPoly) DriveResult {
	r := DriveResult{Pos: pos}
	step := [2]float64{float64(step32[0]), float64(step32[1])}
	if step[0] == 0 && step[1] == 0 {
		return r
	}
	clear := self.WallRadius

	// A unit that is not on the mesh (placed by hand or knocked off) may move
	// freely over the terrain until it is back on a polygon, instead of being
	// frozen in place.
	offMesh := false
	if body != nil {
		offMesh = body.Poly == nil
	} else if w != nil {
		if st := w.StageAt(pos[0], pos[1]); st != nil && st.Nav != nil {
			lx, ly := st.ToLocal(pos[0], pos[1])
			// Use containment rather than the planner's narrow Z window.
			// A stale elevation must not make a valid foothold lose its
			// edge checks. Only genuinely off-mesh placements may recover
			// via the height grid until they enter the walk mesh.
			offMesh = st.Nav.GlobalPolygon(lx, ly, pos[2]) == nil
		}
	}

	if body == nil && w != nil && offMesh == false && clear > 0 {
		if st := w.StageAt(pos[0], pos[1]); st != nil && st.Nav != nil {
			lx, ly := st.ToLocal(pos[0], pos[1])
			if st.Nav.FindPolygon(lx, ly, pos[2], clear) == nil {
				clear = 0
			}
		}
	}
	var saved BodyPoly
	if body != nil {
		saved = *body
	}
	accepted := saved
	try := func(sx, sy float64) ([3]float32, bool) {
		c := [3]float32{pos[0] + float32(sx), pos[1] + float32(sy), pos[2]}
		if w == nil {
			return c, true
		}
		st := w.StageAt(c[0], c[1])
		if st == nil || st.Nav == nil {
			return c, false
		}
		lx, ly := st.ToLocal(c[0], c[1])
		var p *world.NavPoly
		var floor float32
		if body != nil {
			p, floor = st.Nav.Relocate(saved.Poly, lx, ly, pos[2])
		} else if p = st.Nav.FindPolygon(lx, ly, pos[2], clear); p != nil {
			floor = st.Nav.PolyHeight(p, lx, ly)
		}
		if p == nil {
			if offMesh {
				c[2] = st.Nav.GridHeight(lx, ly)
				accepted = BodyPoly{}
				return c, true
			}
			return c, false
		}
		c[2] = floor
		accepted = BodyPoly{Poly: p, Floor: floor}
		return c, true
	}
	next, ok := try(step[0], step[1])
	if !ok {
		r.Blocked = true
		next, ok = wallSlide(w, pos, step, clear, try, &r)
	}
	if !ok {
		return r
	}
	self.X, self.Y, self.Z = next[0], next[1], next[2]
	for _, o := range others {
		if sx, sy := self.Separation(o); sx != 0 || sy != 0 {
			if pushed, ok := try(float64(next[0]-pos[0]+sx), float64(next[1]-pos[1]+sy)); ok {
				next = pushed
				self.X, self.Y = next[0], next[1]
			}
		}
	}
	r.Pos = next
	r.Moving = next[0] != pos[0] || next[1] != pos[1]
	if body != nil {
		*body = accepted
	}
	return r
}

// Wall slide constants of 0x6A9570 [C: 0x9DD770 = 0.707, 0x9CFBB4 = 0.2].
const (
	slideTurnCos = 0.707
	fanStart     = 0.01
	fanStep      = 0.2
)

// wallSlide is the blocked-move rule of 0x6A9570 [C: docs/ghidra/i34 3.1]:
//
//  1. Edge slide: e = the blocking edge direction (flipped onto the move
//     side), c = dot(m, e) for the move direction m; the unit moves by
//     e * |step| * |c| (speed * |cos|). When |c| > 0.707 the slide turns the
//     unit (SlideTurn / SlideHeading).
//  2. Fan: the full step rotated by -0.01, +0.21, -0.21, +0.41, ... rad
//     until a candidate is walkable or the angle passes pi/2; directions
//     against the move (dot < 0) are skipped. The fan does not turn the unit.
//
// The original scales a candidate shorter than one world unit
// (eps 0.0216919746 m) by n = 2..99 in step 1 (confirmed, l.273-279) and by trunc(eps / max|v*dt|)
// in step 2; both make the slide depend on the frame time (and the fan's n is
// 0 for a step of a unit or more, leaving the move to the integrator). The
// port moves exactly one step (step 1: scaled by |c|) so that 2 ms and 33 ms
// frames slide the same distance per second.
func wallSlide(w *world.World, pos [3]float32, step [2]float64, clear float32, try func(sx, sy float64) ([3]float32, bool), r *DriveResult) ([3]float32, bool) {
	speed := math.Hypot(step[0], step[1])
	if speed == 0 {
		return pos, false
	}
	mx, my := step[0]/speed, step[1]/speed
	if w != nil {
		if st := w.StageAt(pos[0], pos[1]); st != nil && st.Nav != nil {
			fx, fy := st.ToLocal(pos[0], pos[1])
			tx, ty := st.ToLocal(pos[0]+float32(step[0]), pos[1]+float32(step[1]))
			if a, b, ok := st.Nav.BlockingSide(fx, fy, tx, ty, clear); ok {
				ex, ey := float64(b[0]-a[0]), float64(b[1]-a[1])
				if l := math.Hypot(ex, ey); l > 0 {
					ex, ey = ex/l, ey/l
					c := mx*ex + my*ey
					if c < 0 {
						ex, ey, c = -ex, -ey, -c
					}
					vx, vy := ex*speed*c, ey*speed*c
					if vx != 0 || vy != 0 {
						if next, ok := try(vx, vy); ok {
							if c > slideTurnCos {
								r.SlideTurn = true
								r.SlideHeading = HeadingTo([3]float32{}, [3]float32{float32(vx), float32(vy)})
							}
							return next, true
						}
					}
				}
			}
		}
	}
	a := fanStart
	for {
		a = -a
		if a > 0 {
			a += fanStep
		}
		if a > math.Pi/2 {
			return pos, false
		}
		sn, cs := math.Sincos(a)
		vx, vy := step[0]*cs-step[1]*sn, step[0]*sn+step[1]*cs
		if mx*vx+my*vy < 0 {
			continue
		}
		if next, ok := try(vx, vy); ok {
			return next, true
		}
	}
}
