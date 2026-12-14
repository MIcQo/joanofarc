package physics

import (
	"math"
	"testing"
)

func solid(s Shape, x, y, z, yawDeg, scale float32) Solid {
	return Solid{Shape: s, Pose: Pose{Pos: [3]float32{x, y, z}, Yaw: yawDeg * math.Pi / 180, Scale: scale}}
}

var (
	footCyl  = Shape{Kind: ShapeCylinder, Center: [3]float32{0, 0, 40}, Radius: 15, Height: 80}
	horseBox = Shape{Kind: ShapeBox, Min: [3]float32{-60, -20, 0}, Max: [3]float32{60, 20, 100}}
	ball     = Shape{Kind: ShapeSphere, Radius: 10}
)

// Kind 0 on either side never overlaps (0x6A31D0 case 0).
func TestOverlapKindNone(t *testing.T) {
	a := solid(footCyl, 0, 0, 0, 0, 1)
	if Overlap(a, solid(Shape{}, 0, 0, 0, 0, 1)) || Overlap(solid(Shape{}, 0, 0, 0, 0, 1), a) {
		t.Fatal("kind 0 overlapped")
	}
}

// 0x69D160: radii inclusive, half the summed heights against |dz|.
func TestCylinderCylinder(t *testing.T) {
	a := solid(footCyl, 0, 0, 0, 0, 1)
	if !Overlap(a, solid(footCyl, 30, 0, 0, 0, 1)) {
		t.Fatal("touching cylinders (d = ra + rb) overlap")
	}
	if Overlap(a, solid(footCyl, 30.01, 0, 0, 0, 1)) {
		t.Fatal("apart")
	}
	if !Overlap(a, solid(footCyl, 0, 0, 80, 0, 1)) || Overlap(a, solid(footCyl, 0, 0, 80.5, 0, 1)) {
		t.Fatal("height span: (ha + hb) / 2 >= |dz|")
	}
	// The model scale multiplies radius and height.
	if !Overlap(a, solid(footCyl, 44, 0, 0, 0, 2)) || Overlap(a, solid(footCyl, 46, 0, 0, 0, 2)) {
		t.Fatal("scale 2: r = 30")
	}
}

// 0x69D390 in the box's frame: the box turns with its model.
func TestCylinderBox(t *testing.T) {
	// Horse along +X: a foot unit 70 ahead touches the 60-long half (r 15).
	h := solid(horseBox, 0, 0, 0, 0, 1)
	if !Overlap(h, solid(footCyl, 70, 0, 0, 0, 1)) || !Overlap(solid(footCyl, 70, 0, 0, 0, 1), h) {
		t.Fatal("unit at the horse's head")
	}
	if Overlap(h, solid(footCyl, 0, 40, 0, 0, 1)) {
		t.Fatal("unit beside the horse (20 + 15 < 40)")
	}
	// Turned 90 degrees the long side lies along Y.
	h90 := solid(horseBox, 0, 0, 0, 90, 1)
	if Overlap(h90, solid(footCyl, 70, 0, 0, 0, 1)) || !Overlap(h90, solid(footCyl, 0, 70, 0, 0, 1)) {
		t.Fatal("box did not turn with the heading")
	}
	// Height span: top >= box min z and box max z >= bottom.
	if Overlap(h, solid(footCyl, 0, 0, 101, 0, 1)) || !Overlap(h, solid(footCyl, 0, 0, 100, 0, 1)) {
		t.Fatal("z span")
	}
	// Corner: outside both slabs, the corner distance decides.
	if !Overlap(h, solid(footCyl, 70, 30, 0, 0, 1)) || Overlap(h, solid(footCyl, 72, 32, 0, 0, 1)) {
		t.Fatal("corner distance")
	}
}

// 0x69D5D0: inside the grown box, the first axis whose slab holds the centre
// answers yes without a distance test.
func TestSphereBoxEarlyHit(t *testing.T) {
	lo, hi := [3]float32{0, 0, 0}, [3]float32{10, 10, 10}
	// x inside its slab; y and z both outside by 9 with r = 10: the true
	// distance to the edge is sqrt(162) > 10, the original still reports a hit.
	if !sphereBox([3]float32{5, 19, 19}, 10, lo, hi) {
		t.Fatal("x-slab early hit")
	}
	// Outside on all three axes the corner distance is tested.
	if sphereBox([3]float32{19, 19, 19}, 10, lo, hi) || !sphereBox([3]float32{15, 15, 15}, 10, lo, hi) {
		t.Fatal("corner distance")
	}
	if sphereBox([3]float32{5, 21, 5}, 10, lo, hi) {
		t.Fatal("outside the grown box")
	}
}

// 0x69D540 subtracts b.z from a.x in its third term.
func TestSphereSphereThirdTerm(t *testing.T) {
	a := solid(ball, 0, 0, 0, 0, 1)
	// Same x and y, 100 apart in z: d2 = (a.x - b.z)^2 = 100^2.
	if Overlap(a, solid(ball, 0, 0, 100, 0, 1)) {
		t.Fatal("apart")
	}
	// a.x == b.z hides any z distance: a at x = 100, b at z = 100, same x.
	if !sphereSphere([3]float32{100, 0, 0}, 10, [3]float32{100, 0, 100}, 10) {
		t.Fatal("third term is a.x - b.z")
	}
	if !Overlap(a, solid(ball, 20, 0, 0, 0, 1)) {
		t.Fatal("touching spheres")
	}
}

// 0x69D210: the sphere's planar radius shrinks above the top and below the
// bottom of the cylinder.
func TestCylinderSphere(t *testing.T) {
	c := [3]float32{0, 0, 40}
	if !cylinderSphere(c, 15, 80, [3]float32{25, 0, 40}, 10) || cylinderSphere(c, 15, 80, [3]float32{25.1, 0, 40}, 10) {
		t.Fatal("inside the span: cr + sr")
	}
	// 6 above the top: planar radius sqrt(100 - 36) = 8.
	if !cylinderSphere(c, 15, 80, [3]float32{23, 0, 86}, 10) || cylinderSphere(c, 15, 80, [3]float32{23.5, 0, 86}, 10) {
		t.Fatal("cap radius above")
	}
	if !cylinderSphere(c, 15, 80, [3]float32{23, 0, -6}, 10) || cylinderSphere(c, 15, 80, [3]float32{0, 0, -10}, 10) {
		t.Fatal("cap radius below; sr away is a miss (strict)")
	}
	if cylinderSphere(c, 15, 80, [3]float32{0, 0, 90}, 10) {
		t.Fatal("top + sr is a miss (strict)")
	}
}

// 0x69E4E0: edges of a against b, then b's edges in a's frame; a box wholly
// inside the other is found by its centre.
func TestBoxBox(t *testing.T) {
	a := solid(horseBox, 0, 0, 0, 0, 1)
	if !Overlap(a, solid(horseBox, 100, 0, 0, 0, 1)) || Overlap(a, solid(horseBox, 121, 0, 0, 0, 1)) {
		t.Fatal("aligned boxes")
	}
	// Crossed boxes: neither centre is in the other, no corner either.
	if !Overlap(a, solid(horseBox, 0, 0, 0, 90, 1)) {
		t.Fatal("crossed boxes")
	}
	// Turned 45 degrees a corner region reaches where the aligned box does not.
	if Overlap(a, solid(horseBox, 0, 85, 0, 0, 1)) || !Overlap(a, solid(horseBox, 0, 75, 0, 45, 1)) {
		t.Fatal("rotated box")
	}
	small := Shape{Kind: ShapeBox, Min: [3]float32{-1, -1, 10}, Max: [3]float32{1, 1, 12}}
	if !Overlap(a, solid(small, 50, 10, 0, 30, 1)) || !Overlap(solid(small, 50, 10, 0, 30, 1), a) {
		t.Fatal("contained box, both orders")
	}
	big := Shape{Kind: ShapeBox, Min: [3]float32{-500, -500, -500}, Max: [3]float32{500, 500, 500}}
	if !Overlap(solid(big, 0, 0, 0, 0, 1), solid(small, 300, 300, 0, 0, 1)) {
		t.Fatal("small box away from the big one's centre: second pass")
	}
	if Overlap(a, solid(horseBox, 0, 0, 101, 0, 1)) {
		t.Fatal("stacked apart in z")
	}
}

// 0x68D760: clip order and inclusive bounds.
func TestSegBoxHit(t *testing.T) {
	lo, hi := [3]float32{0, 0, 0}, [3]float32{10, 10, 10}
	if !segBoxHit([3]float32{-5, 5, 5}, [3]float32{15, 5, 5}, lo, hi) {
		t.Fatal("through")
	}
	if segBoxHit([3]float32{-5, 12, 5}, [3]float32{15, 12, 5}, lo, hi) {
		t.Fatal("shared outside bit")
	}
	if segBoxHit([3]float32{-5, 5, 5}, [3]float32{5, 25, 5}, lo, hi) {
		t.Fatal("passes the corner outside")
	}
	if !segBoxHit([3]float32{-5, 10, 5}, [3]float32{15, 10, 5}, lo, hi) {
		t.Fatal("on the face (inclusive)")
	}
}
