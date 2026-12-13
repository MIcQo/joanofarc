package input

import (
	"math"
	"testing"

	"joanofarc/internal/resources"
)

// rtsTemplates are synthetic rts.cm templates shaped like the shipped ones
// (5 keys, 0..1600 ms).
func rtsTemplates() (aim, deinit, init *resources.CameraTrack) {
	mk := func(name string, v [5]float32, dist [5]float32) *resources.CameraTrack {
		t := &resources.CameraTrack{TrackName: name}
		for i := 0; i < 5; i++ {
			t.Keyframes = append(t.Keyframes, resources.CameraKeyframe{FrameTimeMS: float32(400 * i), VDir: v[i], CamDist: dist[i]})
		}
		return t
	}
	aim = mk(RTSAimTrack, [5]float32{45, 45, 45, 40, 45}, [5]float32{800, 800, 800, 800, 800})
	deinit = mk(RTSDeinitTrack, [5]float32{45, 40, 30, 25, 25}, [5]float32{900, 600, 400, 250, 200})
	init = mk(RTSInitTrack, [5]float32{20, 30, 40, 45, 45}, [5]float32{200, 400, 600, 800, 900})
	return
}

func rtsExitCam() *Camera {
	c := NewCamera()
	c.RTSAim, c.RTSDeinit, c.RTSInit = rtsTemplates()
	c.Mode = CameraRTS
	c.Pose = Pose{X: 100, Y: 100, Z: 20, HDir: 30, VDir: 45, Roll: 0, Dist: 1000}
	c.YawOffset = 17
	return c
}

func near32(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-3 }

// i63 Q1: the exit aim track pans to the hero at current + 800 distance (key 0
// keeps the current distance) and plays only beyond 200; deinit follows from
// the pose it ended on, then the follow yaw snaps to the hero heading.
func TestRTSExitAimTrack(t *testing.T) {
	c := rtsExitCam()
	hero := [3]float32{600, 100, 5}
	c.SetMode(CameraFollow)
	if c.Mode != CameraTrack || c.rtsPhase != rtsPhasePending {
		t.Fatalf("exit pending: mode %v phase %d", c.Mode, c.rtsPhase)
	}
	c.Update(&Frame{}, hero, 90, 0)
	if c.rtsPhase != rtsPhaseAim {
		t.Fatalf("hero 500 away must play the aim track, phase %d", c.rtsPhase)
	}
	ks := c.track.Track.Keyframes
	if ks[0].CamDist != 1000 || ks[1].CamDist != 1800 || ks[4].CamDist != 1800 {
		t.Fatalf("aim dists %v %v %v", ks[0].CamDist, ks[1].CamDist, ks[4].CamDist)
	}
	if !near32(ks[2].X, 350) || ks[4].X != 600 || ks[2].Z != 20 || ks[3].VDir != 40 || ks[0].VDir != 45 || ks[2].HDir != 30 {
		t.Fatalf("aim key 2 %+v key 3 %+v", ks[2], ks[3])
	}
	c.Update(&Frame{}, hero, 90, 1600)
	if c.rtsPhase != rtsPhaseDeinit {
		t.Fatalf("aim done: phase %d", c.rtsPhase)
	}
	d := c.track.Track.Keyframes
	if d[0].X != 600 || d[0].CamDist != 1800 || d[0].VDir != 45 || d[0].HDir != 30 {
		t.Fatalf("deinit key 0 must be the current pose: %+v", d[0])
	}
	if d[1].Z != 55 || d[1].CamDist != 600 || !near32(d[2].HDir, 60) || d[4].CamDist != c.Follow.Dist || d[4].VDir != c.basePitch() {
		t.Fatalf("deinit keys %+v %+v %+v", d[1], d[2], d[4])
	}
	c.Update(&Frame{}, hero, 90, 1600)
	if c.Mode != CameraFollow || c.YawOffset != 0 || c.rtsPhase != rtsPhaseNone {
		t.Fatalf("finalise: mode %v yaw offset %v", c.Mode, c.YawOffset)
	}
}

func TestRTSExitNearHeroSkipsAim(t *testing.T) {
	c := rtsExitCam()
	c.SetMode(CameraFollow)
	c.Update(&Frame{}, [3]float32{250, 100, 0}, 0, 0) // 150 away
	if c.rtsPhase != rtsPhaseDeinit {
		t.Fatalf("within 200: deinit at once, phase %d", c.rtsPhase)
	}
	c = rtsExitCam()
	c.RTSAim = nil
	c.SetMode(CameraFollow)
	c.Update(&Frame{}, [3]float32{900, 100, 0}, 0, 0)
	if c.rtsPhase != rtsPhaseDeinit {
		t.Fatal("no rts_aim template: deinit only")
	}
	c = rtsExitCam()
	c.LeaveRTSInstant()
	if c.Mode != CameraFollow || c.track != nil {
		t.Fatal("0x42DF50(0) leaves without tracks")
	}
}

// The exit pose depends only on elapsed time, not on the frame length.
func TestRTSExitFrameLengthIndependent(t *testing.T) {
	run := func(dt int) Pose {
		c := rtsExitCam()
		hero := [3]float32{600, 400, 5}
		c.SetMode(CameraFollow)
		for ms := 0; ms < 2310; ms += dt {
			c.Update(&Frame{}, hero, 90, dt)
		}
		return c.Pose
	}
	a, b := run(2), run(33) // 2310 = 1155*2 = 70*33
	if !near32(a.X, b.X) || !near32(a.Y, b.Y) || !near32(a.Z, b.Z) || !near32(a.HDir, b.HDir) || !near32(a.Dist, b.Dist) {
		t.Fatalf("2 ms %+v vs 33 ms %+v", a, b)
	}
}
