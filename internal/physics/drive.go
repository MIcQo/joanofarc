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

// Drive moves a directly controlled unit one tick [C: speeds are the unit.res
// m/s fields × 1.3 × 46.1 per second, see Speed; H: the direct-control
// function 0x43DAB0 and the ground-snap (0x6ADFD0/0x6AE2A0) are not ported]:
// turn first, then move along the heading (forward: RunSpeed, or
// WalkSpeed with Walk; back: ShiftBackSpeed) or sideways (ShiftLeft/
// RightSpeed); diagonals use the forward speed. The unit stays on walkable
// polygons of w: a move that leaves them slides along the blocking edge, then
// tries the 0.2 rad fan (wallSlide), else is dropped. A unit already off the mesh
// moves freely over the terrain until it is back on it. Overlapping cylinders in
// others push the unit out. ground snaps the height.
func Drive(w *world.World, def resources.UnitDef, pos [3]float32, heading float32, in DriveInput, self world.Cylinder, others []world.Cylinder) DriveResult {
	return DriveDT(w, def, pos, heading, in, self, others, DefaultTickMs)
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
	d := Displace(w, pos, [2]float32{float32(dx / n * speed), float32(dy / n * speed)}, self, others)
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
	if w != nil {
		if st := w.StageAt(pos[0], pos[1]); st != nil && st.Nav != nil {
			lx, ly := st.ToLocal(pos[0], pos[1])
			offMesh = st.Nav.FindPolygon(lx, ly, pos[2], 0) == nil
		}
	}

	if w != nil && offMesh == false && clear > 0 {
		if st := w.StageAt(pos[0], pos[1]); st != nil && st.Nav != nil {
			lx, ly := st.ToLocal(pos[0], pos[1])
			if st.Nav.FindPolygon(lx, ly, pos[2], clear) == nil {
				clear = 0
			}
		}
	}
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
		p := st.Nav.FindPolygon(lx, ly, pos[2], clear)
		if p == nil {
			if offMesh {
				c[2] = st.Nav.GridHeight(lx, ly)
				return c, true
			}
			return c, false
		}
		c[2] = st.Nav.PolyHeight(p, lx, ly)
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
