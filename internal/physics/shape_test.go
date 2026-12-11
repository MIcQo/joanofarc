package physics

import (
	"math"
	"testing"
)

func TestShapeFromRaw(t *testing.T) {
	c, ok := ShapeFromRaw(map[string]string{"collisiontype": "Cylinder", "cylindercenterx": "0", "cylindercentery": "0",
		"cylindercenterz": "40", "cylinderradius": "15", "cylinderheight": "80"})
	if !ok || c.Kind != ShapeCylinder || c.Center[2] != 40 || c.Radius != 15 || c.Height != 80 {
		t.Fatalf("cylinder %+v %v", c, ok)
	}
	b, ok := ShapeFromRaw(map[string]string{"collisiontype": " Box3d", "box3dinfx": "-15", "box3dinfy": "-12", "box3dinfz": "0",
		"box3dsupx": "80", "box3dsupy": "12", "box3dsupz": "70"})
	if !ok || b.Kind != ShapeBox || b.Min != [3]float32{-15, -12, 0} || b.Max != [3]float32{80, 12, 70} {
		t.Fatalf("box %+v %v", b, ok)
	}
	if n, ok := ShapeFromRaw(map[string]string{"collisiontype": "None"}); !ok || n.Kind != ShapeNone {
		t.Fatalf("none %+v %v", n, ok)
	}
	if _, ok := ShapeFromRaw(map[string]string{}); ok {
		t.Fatal("missing block must report !ok")
	}
}

func TestShapeSegmentHitCylinder(t *testing.T) {
	c := Shape{Kind: ShapeCylinder, Center: [3]float32{0, 0, 40}, Radius: 15, Height: 80}
	pos := [3]float32{100, 0, 10}
	// Horizontal shot at chest height: enters at x = 85.
	tHit, ok := c.SegmentHit(pos, 0, [3]float32{0, 0, 50}, [3]float32{200, 0, 50})
	if !ok || math.Abs(float64(tHit)-85.0/200) > 1e-4 {
		t.Fatalf("t %v ok %v", tHit, ok)
	}
	// Over the head (z 10 + 80 = 90 top).
	if _, ok := c.SegmentHit(pos, 0, [3]float32{0, 0, 95}, [3]float32{200, 0, 95}); ok {
		t.Fatal("hit above the cylinder")
	}
	// Beside it.
	if _, ok := c.SegmentHit(pos, 0, [3]float32{0, 20, 50}, [3]float32{200, 20, 50}); ok {
		t.Fatal("hit beside the cylinder")
	}
	// Falling into the top: enters through the top cap.
	tHit, ok = c.SegmentHit(pos, 0, [3]float32{100, 0, 190}, [3]float32{100, 0, -10})
	if !ok || math.Abs(float64(tHit)-0.5) > 1e-4 {
		t.Fatalf("top t %v ok %v", tHit, ok)
	}
	if _, ok := (Shape{}).SegmentHit(pos, 0, [3]float32{0, 0, 50}, [3]float32{200, 0, 50}); ok {
		t.Fatal("ShapeNone hit")
	}
}

// TestShapeSegmentHitBoxOriented: the horse box (-15..80 along the body) turns
// with the heading.
func TestShapeSegmentHitBoxOriented(t *testing.T) {
	b := Shape{Kind: ShapeBox, Min: [3]float32{-15, -12, 0}, Max: [3]float32{80, 12, 70}}
	pos := [3]float32{0, 0, 0}
	// Heading 90: the body points along +Y; a shot along x at y = 60 crosses it.
	tHit, ok := b.SegmentHit(pos, 90, [3]float32{-100, 60, 30}, [3]float32{100, 60, 30})
	if !ok || math.Abs(float64(tHit)-(88.0/200)) > 1e-4 {
		t.Fatalf("t %v ok %v", tHit, ok)
	}
	// Heading 0: y = 60 is beside the box.
	if _, ok := b.SegmentHit(pos, 0, [3]float32{-100, 60, 30}, [3]float32{100, 60, 30}); ok {
		t.Fatal("heading 0 hit at y 60")
	}
	// Start inside: t = 0.
	if tHit, ok := b.SegmentHit(pos, 0, [3]float32{10, 0, 30}, [3]float32{300, 0, 30}); !ok || tHit != 0 {
		t.Fatalf("inside t %v ok %v", tHit, ok)
	}
}

// TestMoverMoveCallback: the Move callback replaces the free move; a cut
// landing does not pass the waypoint, Blocked carries the contact flag and a
// slide turn sets the desired heading of a shape-rate mover.
func TestMoverMoveCallback(t *testing.T) {
	m := Mover{Pos: [3]float32{0, 0, 0}, Speed: 10}
	m.Follow([][3]float32{{0, 0, 0}, {5, 0, 0}})
	m.Move = func(from [3]float32, step [2]float32) MoveResult {
		return MoveResult{Pos: [3]float32{from[0] + step[0]/2, from[1] + step[1]/2}, Blocked: true}
	}
	m.Step(nil)
	if m.Arrived() || !m.Blocked || m.Pos[0] != 2.5 {
		t.Fatalf("cut landing: arrived %v blocked %v pos %v", m.Arrived(), m.Blocked, m.Pos)
	}
	m.Move = func(from [3]float32, step [2]float32) MoveResult {
		return MoveResult{Pos: [3]float32{from[0] + step[0], from[1] + step[1]}}
	}
	m.Step(nil)
	if !m.Arrived() || m.Blocked {
		t.Fatalf("free landing: arrived %v blocked %v pos %v", m.Arrived(), m.Blocked, m.Pos)
	}

	s := Mover{Pos: [3]float32{0, 0, 0}, Speed: 5, ShapeRate: 20, StallWhileTurning: true}
	s.Follow([][3]float32{{0, 0, 0}, {100, 0, 0}})
	s.Move = func(from [3]float32, step [2]float32) MoveResult {
		return MoveResult{Pos: [3]float32{from[0] + step[0], from[1]}, Blocked: true, SlideTurn: true, SlideHeading: 45}
	}
	s.Step(nil)
	if s.Desired != 45 || s.Heading != 0 {
		t.Fatalf("slide turn: desired %v heading %v", s.Desired, s.Heading)
	}
}
