package engine

import (
	"testing"

	"joanofarc/internal/input"
)

func TestRTSProbeCorners(t *testing.T) {
	t.Parallel()
	got := rtsProbeCorners(1024, 768)
	want := [4][2]float32{{0, 0}, {0, 767}, {1023, 0}, {1023, 767}}
	if got != want {
		t.Fatalf("corners %v, want %v", got, want)
	}
}

// TestRTSProbeLive: 0x453930 on mission 1. A 45 deg pose over the hero sees
// ground in all four corners inside the zoom-0 window; a pose off the map, a
// pose outside RTS mode and a pose while a camera track plays are refused;
// zoom 1 skips the window test (0x717910 returns 1).
func TestRTSProbeLive(t *testing.T) {
	t.Parallel()
	_, ps, h := bootHUD(t, 1)
	ps.mm.hasMap = func() bool { return h.minimapLoaded(ps) }
	ps.mm.window = func(x, y float32) bool { return h.minimapWindowHolds(ps, x, y) }
	ps.mm.zoom = 0
	ps.rts.Active = true
	ps.cam.Mode = input.CameraRTS
	p := input.Pose{X: ps.pos[0], Y: ps.pos[1], Z: ps.pos[2], HDir: 30, VDir: 45, Dist: 187.5}
	if !ps.rtsProbe(p) {
		t.Fatalf("pose over the hero refused: %+v", p)
	}
	off := p
	off.X, off.Y = -50000, -50000
	if ps.rtsProbe(off) {
		t.Fatal("pose off the map accepted")
	}
	// The zoom-0 window is centred on the hero: far enough away the
	// corners leave it although they see ground.
	far := p
	far.Dist = 2500
	if ps.rtsProbe(far) {
		t.Fatal("2500 at 45 deg sees past the zoom-0 window")
	}
	ps.mm.zoom = 1
	if !ps.rtsProbe(p) {
		t.Fatal("zoom 1: the window test passes")
	}
	ps.mm.zoom = 0
	ps.rts.Active = false
	if ps.rtsProbe(p) {
		t.Fatal("outside RTS mode 0x717910 returns 0")
	}
	ps.rts.Active = true

	// The minimap jump walks the distance down until the probe accepts.
	ps.cam.Pose = p
	ps.cam.Pose.Dist = 900
	tx, ty := ps.pos[0]+300, ps.pos[1]
	if ps.minimapJump(tx, ty) {
		if ps.cam.Pose.X != tx || !ps.rtsProbe(ps.cam.Pose) || ps.cam.Pose.Dist > 900 {
			t.Fatalf("jump pose %+v", ps.cam.Pose)
		}
	} else if ps.cam.Pose.X != p.X {
		t.Fatal("refused jump moved the camera")
	}
}
