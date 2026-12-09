package input

import (
	"math"

	"joanofarc/internal/resources"
)

// Pose is the original's orbit camera pose (S03 §5): pivot, yaw (HDir), pitch
// (VDir, positive looks down), roll and distance from the pivot. Angles are
// degrees. The engine converts it to rendering.Pose field by field.
type Pose struct {
	X, Y, Z    float32
	HDir, VDir float32
	Roll       float32
	Dist       float32
}

// CameraMode selects the camera controller.
type CameraMode int

const (
	CameraFollow CameraMode = iota // third person behind the controlled hero
	CameraRTS                      // overview for RTS mode
	CameraTrack                    // .cm cut-scene track
)

// FollowTuning holds the follow-camera parameters [H: Q2.6, the original's
// follow distance, height, damping and limits are not decoded; these values
// are chosen to frame a 78-unit character like the shipped .cm track (cam_dist 200)].
type FollowTuning struct {
	Dist, MinDist, MaxDist float32
	Pitch                  float32 // degrees down
	PivotHeight            float32 // pivot above the hero's feet
	ZoomStep               float32 // units per tick while zoom is held
	RotateStep             float32 // degrees per tick while rotate is held
	// Lag is the fraction of the remaining yaw/pivot error closed per tick
	// (1 = rigid).
	Lag float32
}

// DefaultFollowTuning returns the [H] defaults.
func DefaultFollowTuning() FollowTuning {
	return FollowTuning{Dist: 260, MinDist: 120, MaxDist: 900, Pitch: 22, PivotHeight: 60,
		ZoomStep: 12, RotateStep: 3, Lag: 0.25}
}

// RTSTuning holds the RTS overview parameters [H].
type RTSTuning struct {
	Dist, MinDist, MaxDist float32
	Pitch                  float32
	PanStep                float32 // units per tick
	ZoomStep, RotateStep   float32
}

// DefaultRTSTuning returns the [H] defaults.
func DefaultRTSTuning() RTSTuning {
	return RTSTuning{Dist: 1400, MinDist: 500, MaxDist: 3000, Pitch: 55, PanStep: 40, ZoomStep: 40, RotateStep: 3}
}

// Camera drives the view from action frames. Follow mode trails the hero and
// keeps a yaw offset that the rotate actions change; "centre camera" snaps the
// offset back behind the hero. RTS mode pans freely. Track mode plays a .cm
// track and ignores input.
type Camera struct {
	Mode   CameraMode
	Pose   Pose
	Follow FollowTuning
	RTS    RTSTuning
	// YawOffset is the follow camera's yaw relative to the hero heading.
	YawOffset float32
	track     *TrackPlayer
	inited    bool
}

// NewCamera creates a follow camera.
func NewCamera() *Camera {
	return &Camera{Follow: DefaultFollowTuning(), RTS: DefaultRTSTuning()}
}

func clamp(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// wrapDiff returns the signed shortest difference b − a in degrees.
func wrapDiff(a, b float32) float32 {
	return float32(math.Mod(float64(b-a)+540, 360) - 180)
}

// SetMode switches controller; entering RTS keeps the current pivot.
func (c *Camera) SetMode(m CameraMode) {
	if m == CameraRTS && c.Mode != CameraRTS {
		c.Pose.Dist = c.RTS.Dist
		c.Pose.VDir = c.RTS.Pitch
	}
	if m == CameraFollow && c.Mode != CameraFollow {
		c.Pose.Dist = c.Follow.Dist
		c.Pose.VDir = c.Follow.Pitch
		c.inited = false
	}
	c.Mode = m
}

// PlayTrack starts a cut-scene track.
func (c *Camera) PlayTrack(t *TrackPlayer) {
	c.track = t
	c.Mode = CameraTrack
}

// Track returns the playing track, if any.
func (c *Camera) Track() *TrackPlayer { return c.track }

// Update advances one tick. hero is the controlled unit's feet position and
// heading (degrees); dtMs is the tick length.
func (c *Camera) Update(f *Frame, hero [3]float32, heading float32, dtMs int) {
	switch c.Mode {
	case CameraTrack:
		if c.track != nil {
			c.track.Advance(dtMs)
			c.Pose = c.track.Pose()
		}
	case CameraRTS:
		c.updateRTS(f)
	default:
		c.updateFollow(f, hero, heading)
	}
}

func (c *Camera) updateFollow(f *Frame, hero [3]float32, heading float32) {
	t := c.Follow
	if f.IsDown(ActZoomIn) {
		c.Follow.Dist -= t.ZoomStep
	}
	if f.IsDown(ActZoomOut) {
		c.Follow.Dist += t.ZoomStep
	}
	if f.Zoom != 0 {
		c.Follow.Dist -= float32(f.Zoom) * t.ZoomStep * 4
	}
	c.Follow.Dist = clamp(c.Follow.Dist, t.MinDist, t.MaxDist)
	if f.IsDown(ActRotateCW) {
		c.YawOffset -= t.RotateStep
	}
	if f.IsDown(ActRotateCCW) {
		c.YawOffset += t.RotateStep
	}
	if f.IsPressed(ActCenterCamera) {
		c.YawOffset = 0
	}
	wantYaw := heading + c.YawOffset
	want := Pose{X: hero[0], Y: hero[1], Z: hero[2] + t.PivotHeight, HDir: wantYaw, VDir: t.Pitch, Dist: c.Follow.Dist}
	if !c.inited || f.IsPressed(ActCenterCamera) {
		c.Pose = want
		c.inited = true
		return
	}
	k := clamp(t.Lag, 0, 1)
	c.Pose.X += (want.X - c.Pose.X) * k
	c.Pose.Y += (want.Y - c.Pose.Y) * k
	c.Pose.Z += (want.Z - c.Pose.Z) * k
	c.Pose.HDir += wrapDiff(c.Pose.HDir, want.HDir) * k
	c.Pose.VDir, c.Pose.Dist, c.Pose.Roll = want.VDir, want.Dist, 0
}

func (c *Camera) updateRTS(f *Frame) {
	t := c.RTS
	rad := float64(c.Pose.HDir) * math.Pi / 180
	fx, fy := float32(math.Cos(rad)), float32(math.Sin(rad))
	rx, ry := fy, -fx
	move := func(dx, dy float32) { c.Pose.X += dx * t.PanStep; c.Pose.Y += dy * t.PanStep }
	if f.IsDown(ActMoveForward) {
		move(fx, fy)
	}
	if f.IsDown(ActMoveBack) {
		move(-fx, -fy)
	}
	if f.IsDown(ActTurnRight) || f.IsDown(ActStrafeRight) {
		move(rx, ry)
	}
	if f.IsDown(ActTurnLeft) || f.IsDown(ActStrafeLeft) {
		move(-rx, -ry)
	}
	if f.IsDown(ActZoomIn) {
		c.Pose.Dist -= t.ZoomStep
	}
	if f.IsDown(ActZoomOut) {
		c.Pose.Dist += t.ZoomStep
	}
	if f.Zoom != 0 {
		c.Pose.Dist -= float32(f.Zoom) * t.ZoomStep * 4
	}
	c.Pose.Dist = clamp(c.Pose.Dist, t.MinDist, t.MaxDist)
	if f.IsDown(ActRotateCW) {
		c.Pose.HDir -= t.RotateStep
	}
	if f.IsDown(ActRotateCCW) {
		c.Pose.HDir += t.RotateStep
	}
	c.Pose.VDir = t.Pitch
}

// TrackPlayer plays one .cm CreateCameraAnimatedTrack. Every pose field is
// interpolated linearly on its raw value between the two keys around the
// current time, so the unwrapped h_dir (up to 532° in S2L1) turns the long way
// exactly as authored; at a key time the pose equals that key [S: the
// original's interpolation mode (linear vs spline) is not decoded].
type TrackPlayer struct {
	Track  resources.CameraTrack
	TimeMs float64
}

// NewTrackPlayer starts track t at time 0.
func NewTrackPlayer(t resources.CameraTrack) *TrackPlayer { return &TrackPlayer{Track: t} }

// Advance moves the clock by dtMs.
func (tp *TrackPlayer) Advance(dtMs int) { tp.TimeMs += float64(dtMs) }

// Duration returns the last key's frame time in ms.
func (tp *TrackPlayer) Duration() float64 {
	if n := len(tp.Track.Keyframes); n > 0 {
		return float64(tp.Track.Keyframes[n-1].FrameTimeMS)
	}
	return 0
}

// Done reports whether the clock has passed the last key.
func (tp *TrackPlayer) Done() bool { return tp.TimeMs >= tp.Duration() }

// Pose returns the interpolated pose at the current time (clamped to the
// first and last keys).
func (tp *TrackPlayer) Pose() Pose { return tp.PoseAt(tp.TimeMs) }

// PoseAt returns the interpolated pose at time ms.
func (tp *TrackPlayer) PoseAt(ms float64) Pose {
	ks := tp.Track.Keyframes
	if len(ks) == 0 {
		return Pose{}
	}
	key := func(k resources.CameraKeyframe) Pose {
		return Pose{X: k.X, Y: k.Y, Z: k.Z, HDir: k.HDir, VDir: k.VDir, Roll: k.RotA, Dist: k.CamDist}
	}
	if ms <= float64(ks[0].FrameTimeMS) {
		return key(ks[0])
	}
	for i := 1; i < len(ks); i++ {
		t1 := float64(ks[i].FrameTimeMS)
		if ms > t1 {
			continue
		}
		t0 := float64(ks[i-1].FrameTimeMS)
		if t1 <= t0 {
			return key(ks[i])
		}
		u := float32((ms - t0) / (t1 - t0))
		a, b := key(ks[i-1]), key(ks[i])
		lerp := func(x, y float32) float32 { return x + (y-x)*u }
		return Pose{X: lerp(a.X, b.X), Y: lerp(a.Y, b.Y), Z: lerp(a.Z, b.Z),
			HDir: lerp(a.HDir, b.HDir), VDir: lerp(a.VDir, b.VDir), Roll: lerp(a.Roll, b.Roll), Dist: lerp(a.Dist, b.Dist)}
	}
	return key(ks[len(ks)-1])
}
