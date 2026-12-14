package minimap

import "testing"

// TestClickWorld: 0x717650 / 0x717700 with the S1 numbers (one 200x200 tile,
// 16384 world units at zoom 0) for the four rotations.
func TestClickWorld(t *testing.T) {
	v := NewView(5000, 6000, 8192, 8192) // zoom-1 window, origin (904, 10096)
	c := Click{ScreenW: 1024, W: 200, H: 200, Ex0: 16384, Ey0: 16384, View: v}
	if !c.Hit(813, 10) || !c.Hit(1013, 210) || c.Hit(812, 10) || c.Hit(1014, 100) || c.Hit(900, 9) || c.Hit(900, 211) {
		t.Fatal("hit rect (813,10)-(1013,210) inclusive")
	}
	for _, tc := range []struct {
		rot, cx, cy int
		x, y        float32
	}{
		{0, 823, 30, 904 + 819, 10096 - 1638},    // lx 10, ly 20: 10*16384/200 = 819, 20*16384/200 = 1638
		{1, 823, 30, 904 + 14745, 10096 - 819},   // lx 210-30 = 180, ly 10
		{2, 823, 30, 904 + 15564, 10096 - 14745}, // lx 1013-823 = 190, ly 180
		{3, 823, 30, 904 + 1638, 10096 - 15564},  // lx 20, ly 190
	} {
		c.Rot = tc.rot
		x, y, ok := c.World(tc.cx, tc.cy)
		if !ok || x != tc.x || y != tc.y {
			t.Fatalf("rot %d: (%v, %v, %v) want (%v, %v)", tc.rot, x, y, ok, tc.x, tc.y)
		}
	}
	c.Rot = -1
	if _, _, ok := c.World(823, 30); ok {
		t.Fatal("rotation -1 has no case")
	}
}

// TestTileHolds: the record rectangle of 0x71B6A0 (2x2 grid, 8192 tiles).
func TestTileHolds(t *testing.T) {
	if !TileHolds(0, 16384, 1, 1, 2, 8192, 8192) || !TileHolds(8191, 8191, 1, 1, 2, 8192, 8192) {
		t.Fatal("r1c1 holds x 0..8191, y 8191..16384")
	}
	if TileHolds(8192, 9000, 1, 1, 2, 8192, 8192) || TileHolds(100, 8190, 1, 1, 2, 8192, 8192) {
		t.Fatal("r1c1 ends")
	}
	if !TileHolds(8192, 0, 2, 2, 2, 8192, 8192) || TileHolds(16384, 0, 2, 2, 2, 8192, 8192) || TileHolds(9000, -1, 2, 2, 2, 8192, 8192) {
		t.Fatal("r2c2 holds x 8192..16383, y 0..8192")
	}
}
