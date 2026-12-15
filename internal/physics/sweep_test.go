package physics

import (
	"math"
	"testing"
)

func nearT(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-3 }

func TestSweptSphereSphereBoxCylinder(t *testing.T) {
	// Sphere R 20 at (100, 0, 0), scale 2 -> radius 40; moving sphere r 10.
	sp := Solid{Shape: Shape{Kind: ShapeSphere, Radius: 20}, Pose: Pose{Pos: [3]float32{100, 0, 0}, Scale: 2}}
	if tt, ok := SweptSphere(sp, [3]float32{0, 0, 0}, [3]float32{100, 0, 0}, 10); !ok || !nearT(tt, 0.5) {
		t.Fatalf("sphere t %v %v, want 0.5", tt, ok)
	}
	if _, ok := SweptSphere(sp, [3]float32{0, 60, 0}, [3]float32{200, 60, 0}, 10); ok {
		t.Fatal("sphere passed at 60 > 50 hit")
	}
	// Box -10..10 rotated 90 degrees at x 200, scale 1: face at x 190, sphere r 10 touches at x 180.
	bx := Solid{Shape: Shape{Kind: ShapeBox, Min: [3]float32{-10, -10, 0}, Max: [3]float32{10, 10, 40}}, Pose: Pose{Pos: [3]float32{200, 0, 0}, Yaw: math.Pi / 2, Scale: 1}}
	if tt, ok := SweptSphere(bx, [3]float32{0, 0, 20}, [3]float32{400, 0, 20}, 10); !ok || !nearT(tt, 0.45) {
		t.Fatalf("box t %v %v, want 0.45", tt, ok)
	}
	// The side face at y = 10: a path at y = 17.5 is within r.
	if _, ok := SweptSphere(bx, [3]float32{0, 17.5, 20}, [3]float32{400, 17.5, 20}, 10); !ok {
		t.Fatal("box side within r missed")
	}
	if _, ok := SweptSphere(bx, [3]float32{0, 0, 55}, [3]float32{400, 0, 55}, 10); ok {
		t.Fatal("box hit 15 above its top with r 10")
	}
	// Cylinder r 15 h 80 centre z 40 at (0, 100): moving along y from 0.
	cy := Solid{Shape: Shape{Kind: ShapeCylinder, Center: [3]float32{0, 0, 40}, Radius: 15, Height: 80}, Pose: Pose{Pos: [3]float32{0, 100, 0}, Scale: 1}}
	if tt, ok := SweptSphere(cy, [3]float32{0, 0, 40}, [3]float32{0, 100, 40}, 10); !ok || !nearT(tt, 0.75) {
		t.Fatalf("cylinder t %v %v, want 0.75", tt, ok)
	}
	if tt, ok := SweptSphere(cy, [3]float32{0, 100, 40}, [3]float32{0, 200, 40}, 10); !ok || tt != 0 {
		t.Fatalf("start inside: t %v %v", tt, ok)
	}
	if _, ok := SweptSphere(Solid{Pose: Pose{Scale: 1}}, [3]float32{}, [3]float32{1, 0, 0}, 10); ok {
		t.Fatal("kind 0 hit")
	}
}
