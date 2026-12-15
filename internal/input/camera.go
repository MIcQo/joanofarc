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
	CameraScript                   // cut-scene camera placed by the mission script (the engine sets Pose)
	// CameraAim is camera slot 1 of the bow range mode (0x42CB20): the
	// engine places Pose (first person at the hero) every tick.
	CameraAim
)

// Follow-camera constants, all [C] from joan.exe (docs/ghidra/g4-camera-input.md
// Q2.6) unless noted.
const (
	// FollowPitchDeg / FollowMountedPitchDeg: v_dir DAT_00a0bbe8 = 0.191986 rad
	// (0x3e449809) and DAT_00a0bbec = 0.261799 rad (0x3e860a92, hero +0x1e2 != 0,
	// FUN_00430190) set per frame in FUN_00563a20.
	FollowPitchDeg        float32 = 11
	FollowMountedPitchDeg float32 = 15
	// FollowPivotHeight: pivot z = hero z + 50.0 (_DAT_009cfc18 = 0x42480000).
	FollowPivotHeight float32 = 50
	// FollowInitDist: DAT_00a0bbf0 initial 187.5 (0x433b8000).
	FollowInitDist float32 = 187.5
	// FollowMinDist / FollowMaxDist: _DAT_009cfc38 = 0x42a00000, _DAT_009cfc1c
	// = 0x43af0000, applied by snapping (FUN_00438720).
	FollowMinDist float32 = 80
	FollowMaxDist float32 = 350
	// FollowZoomPerMs: dist -/+= dt * 0.6 (_DAT_009cfc40) per frame.
	FollowZoomPerMs = 0.6
	// FollowStrafeYawPerMs is the yaw drift (rad per ms per degree of delta),
	// _DAT_009cfc24 = 0x381268a9 = (pi/180)/500 (FUN_004352f0).
	FollowStrafeYawPerMs = 3.4906585e-5
	// FollowCollisionPad is added to dist for the pivot-to-eye ray
	// (_DAT_009cf878 = 5.0, FUN_00424010).
	FollowCollisionPad float32 = 5
	// Pitch limits of the aim-mode mouse look (_DAT_009cfbac, 0.61086524 rad).
	AimPitchMinDeg float32 = -20
	AimPitchMaxDeg float32 = 35
	// CentreEaseDegPerFrame: K Shift-centre steps the camera yaw toward the
	// hero heading by at most 40.0 deg per controller call (0x4384E0, i1 sec 4.1).
	CentreEaseDegPerFrame float32 = 40
	// CentreEaseRefFrameMs is the original loop's frame time (500 fps, Q1.6):
	// the ease is per rendered frame, so at our tick it is scaled by dt like
	// the strafe drift (FollowStrafeYawPerMs): 20 deg/ms.
	CentreEaseRefFrameMs float32 = 2
	// FPSInitPitchDeg: nothing sets slot-0 v_dir in FPS at mission start, so the
	// default pose's 0.0 (horizon level) stands until the first mouse move
	// (i1 sec 4.2).
	FPSInitPitchDeg float32 = 0
)

// Shift-centre states of ctl+0x74.
const (
	centreFree      = 0
	centreReturning = 1
	centreHeld      = 2
)

// FollowTuning holds the follow-camera parameters [C: Q2.6, FUN_00563a20].
type FollowTuning struct {
	Dist, MinDist, MaxDist float32
	Pitch                  float32 // degrees down
	MountedPitch           float32 // pitch while the hero is mounted (+0x1e2 != 0)
	PivotHeight            float32 // pivot above the hero's feet
	// ZoomPerMs is the distance change per millisecond of frame time while a
	// zoom action is held (dt * 0.6). [C value; the unit of the original's dt
	// DAT_00a500b6 is unconfirmed, TODO(ghidra g4 Q2.6): assumed ms.]
	ZoomPerMs float32
	// ZoomStep is the distance per mouse-wheel notch [H: the original zooms only
	// through action codes 0x30/0x31, TODO(ghidra g4 Q2.6)].
	ZoomStep float32
	// RotateStep is the manual rotate speed in degrees per tick at hold class 3;
	// classes 1 and 2 are 1 and 2 degrees (FUN_0042bcd0).
	RotateStep float32
	// Lag is the fraction of the pivot/yaw error closed per tick. The original
	// installs the pose with the default instant blend (mode 1): 1 = rigid [C].
	Lag float32
}

// DefaultFollowTuning returns the original's follow-camera values.
func DefaultFollowTuning() FollowTuning {
	return FollowTuning{Dist: FollowInitDist, MinDist: FollowMinDist, MaxDist: FollowMaxDist,
		Pitch: FollowPitchDeg, MountedPitch: FollowMountedPitchDeg, PivotHeight: FollowPivotHeight,
		ZoomPerMs: FollowZoomPerMs, ZoomStep: 20, RotateStep: 3, Lag: 1}
}

// RTSTuning holds the RTS camera parameters [C: h4 sec 2.2].
type RTSTuning struct {
	// Dist is the remembered RTS distance (this+0xED). TODO(ghidra h4 sec 4):
	// its initial value before the first RTS entry is unknown; 700 (the end of
	// rts_init) is assumed.
	Dist           float32
	MaxDist        float32
	Pitch          float32 // degrees, forced each frame
	PanPerMs       float32
	ZoomPerMs      float32
	RotateDegPerMs float32
	EdgeMargin     float32
}

// DefaultRTSTuning returns the original's RTS camera values.
func DefaultRTSTuning() RTSTuning {
	return RTSTuning{Dist: 700, MaxDist: RTSZoomMax, Pitch: RTSPitchDeg, PanPerMs: RTSPanPerMs,
		ZoomPerMs: RTSZoomPerMs, RotateDegPerMs: RTSRotateDegPerMs, EdgeMargin: RTSEdgeMargin}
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
	// Mounted selects the 15 deg follow pitch (hero flag +0x1e2).
	Mounted bool
	// StrafeDrift enables the FUN_004352f0 yaw drift for MoveAngle this tick
	// (K/J arrows only; FPS never drifts: its calls have delta 0). The caller
	// sets both every tick and must leave it off while the hero cannot act or
	// the Shift-centre lock is active.
	StrafeDrift bool
	// MoveAngle is the screen angle a (FUN_00431570) for the drift, -1 none.
	MoveAngle float32
	// ForcePitch re-installs the base follow pitch every frame (K/J); false
	// keeps the mouse-controlled pitch (FPS, FUN_00563a20 checks scheme 3).
	ForcePitch bool
	// ShiftCentre enables the K/J Shift-centre ease (0x4384E0/0x436190): while
	// ActCenterCamera is held the yaw eases toward the live hero heading (40
	// deg per original frame); release lets it finish (state 1) then free.
	// Without it the centre action snaps on the press.
	ShiftCentre bool
	centre      int
	// Collide, when set, casts the pivot-to-eye ray (start, end, length =
	// dist+5) against the world and reports the hit fraction in (0,1]; the
	// follow distance is scaled by it (FUN_00424010) [C].
	Collide func(pivot, eye [3]float32, length float32) (frac float32, hit bool)
	// Boom, when set, replaces Collide: it receives the wanted follow pose
	// and returns it shortened, re-pitched and lifted by the boom collision
	// of FUN_00424010 (engine camera_collide.go). The result is not fed back.
	Boom func(want Pose) Pose
	// Ground, when set, is the terrain height under (x, y) for the pitch
	// floor of FUN_00431790: a mouse pitch change that lowers the eye below
	// the ground is reverted.
	Ground func(x, y float32) (float32, bool)
	// pitchAdj is the aim-mode mouse pitch added to the base follow pitch.
	pitchAdj float32
	track    *TrackPlayer
	inited   bool
	// ScreenW/ScreenH are the viewport size in pixels for RTS edge scrolling
	// (0 disables it).
	ScreenW, ScreenH float32
	// Valid, when set, is the original's validity probe FUN_00453930: a
	// candidate RTS pose is applied only if all four screen corners see
	// playable ground. Nil accepts every pose.
	Valid func(Pose) bool
	// RTSInit / RTSDeinit are the rts.cm entry/exit templates; without them
	// mode switches are instant. RTSAim is the optional rts_aim template of
	// the exit's first track (0x4404C0); nil skips that track.
	RTSInit, RTSDeinit *resources.CameraTrack
	RTSAim             *resources.CameraTrack
	rtsPhase           int // rtsPhase* below
	edgeSpeed          int
}

// ResetPose is the camera at mission start (i1 sec 4.2): yaw offset 0, pitch 0
// in FPS (the default pose, until the mouse moves) or the 11/15 deg follow
// pitch in K/J, distance 187.5.
func (c *Camera) ResetPose(fps bool) {
	c.YawOffset, c.centre, c.inited = 0, centreFree, false
	c.Follow.Dist = FollowInitDist
	c.pitchAdj = 0
	if fps {
		c.ForcePitch = false
		c.pitchAdj = FPSInitPitchDeg - c.basePitch()
	}
}

// CentreState is ctl+0x74: 0 free, 1 returning, 2 held.
func (c *Camera) CentreState() int { return c.centre }

// easeCentre is 0x436190(held) then 0x4384E0: the offset to the hero heading
// closes by at most step degrees (snapping within it).
func (c *Camera) easeCentre(held bool, dtMs int) {
	switch {
	case !held && c.centre == centreHeld:
		c.centre = centreReturning
	case held && c.centre != centreHeld:
		c.centre = centreHeld
	}
	if c.centre == centreFree {
		return
	}
	step := CentreEaseDegPerFrame * float32(dtMs) / CentreEaseRefFrameMs
	d := wrap180(-c.YawOffset)
	reached := float32(math.Abs(float64(d))) <= step
	if reached {
		c.YawOffset = 0
	} else if d > 0 {
		c.YawOffset += step
	} else {
		c.YawOffset -= step
	}
	if reached && c.centre == centreReturning {
		c.centre = centreFree
	}
}

// Retarget is the camera part of the hero switch 0x432300 [C i63 Q7.2]:
// step 7, 0x5639F0 sets the follow target camMgr+8 to the new hero; the
// follow camera 0x563A20 reads it every frame, so the pivot jumps to the new
// hero with no smoothing and the yaw stays where it was (the offset becomes
// the old yaw relative to the new heading). Step 8, FPS only (ease):
// 0x436190(1) starts the yaw ease toward the new hero's heading, stepped by
// 0x4384E0 at the Shift-centre rate. Outside the follow mode (RTS, tracks,
// aim) only the ease state is set: those modes place the pose themselves.
func (c *Camera) Retarget(hero [3]float32, heading float32, ease bool) {
	if c.Mode == CameraFollow && c.inited {
		c.YawOffset = wrap180(c.Pose.HDir - heading)
		c.Pose.X, c.Pose.Y, c.Pose.Z = hero[0], hero[1], hero[2]+c.Follow.PivotHeight
	}
	if ease {
		// 0x436190(1) sets state 2; the next frame's 0x436190(0) makes it 1
		// (returning), which 0x4384E0 clears once the yaw is reached.
		c.centre = centreReturning
	}
}

func (c *Camera) basePitch() float32 {
	if c.Mounted {
		return c.Follow.MountedPitch
	}
	return c.Follow.Pitch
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

// RTS transition phases (rtsPhase).
const (
	rtsPhaseNone    = 0
	rtsPhaseEnter   = 1 // rts_init track playing
	rtsPhaseDeinit  = 2 // exit: rts_deinit track playing (0x442EF0, ctl+0xF5 = 3)
	rtsPhasePending = 3 // exit requested; the next Update builds the tracks
	rtsPhaseAim     = 4 // exit: rts_aim track playing (0x4404C0, ctl+0xF5 = 2)
)

// RTSAimMinDist is the planar pivot-to-hero distance the exit aim track
// needs (_DAT_009CFCA0 = 200.0) [C i63 Q1].
const RTSAimMinDist = 200.0

// RTSDeinitLift is the z added to the hero's feet in the rts_deinit keys
// (_DAT_009CFC18 = 50.0) [C i63 Q1].
const RTSDeinitLift = 50.0

// SetMode switches controller; entering RTS keeps the current pivot. Leaving
// RTS with the templates loaded is the animated exit 0x42DF50(1) (F2, hero
// death, quit_rts_mode); LeaveRTSInstant is 0x42DF50(0).
func (c *Camera) SetMode(m CameraMode) {
	if m == CameraRTS && c.Mode == CameraFollow && c.RTSInit != nil {
		c.startRTSTransition()
		return
	}
	if m == CameraFollow && c.Mode == CameraRTS && c.RTSDeinit != nil {
		// The tracks are built on the next Update from the hero position and
		// heading it receives, then advanced by that tick's dt: the same pose
		// as building them here.
		c.rtsPhase, c.track, c.Mode = rtsPhasePending, nil, CameraTrack
		return
	}
	if m == CameraRTS && c.Mode != CameraRTS {
		c.Pose.Dist = c.rtsStartDist()
		c.Pose.VDir = c.RTS.Pitch
	}
	if m == CameraFollow && c.Mode != CameraFollow {
		c.Pose.Dist = c.Follow.Dist
		c.Pose.VDir = c.basePitch()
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

// TrackPlaying is the track player test 0x428AA0 for the camera's own
// player: a track is installed (the RTS entry and exit tracks, a .cm track
// from PlayTrack) and has not run out; the exit that waits for its first
// Update counts, its tracks are built there.
func (c *Camera) TrackPlaying() bool {
	if c.Mode != CameraTrack {
		return false
	}
	return c.rtsPhase == rtsPhasePending || c.track != nil && !c.track.Done()
}

// Update advances one tick. hero is the controlled unit's feet position and
// heading (degrees); dtMs is the tick length.
func (c *Camera) Update(f *Frame, hero [3]float32, heading float32, dtMs int) {
	switch c.Mode {
	case CameraTrack:
		if c.rtsPhase == rtsPhasePending {
			c.startRTSExit(hero, heading)
		}
		if c.track != nil {
			c.track.Advance(dtMs)
			c.Pose = c.track.Pose()
			if c.rtsPhase == rtsPhaseAim && c.track.Done() {
				// Phase 2 starts once the track player is idle: deinit from
				// the pose the aim track ended on; the overrun carries over
				// so the result does not depend on the frame length [H: the
				// original starts it on the next frame].
				over := c.track.TimeMs - c.track.Duration()
				c.startRTSDeinit(hero, heading)
				c.track.TimeMs = over
				c.Pose = c.track.Pose()
			}
			if c.rtsPhase != rtsPhaseNone && c.rtsPhase != rtsPhaseAim && c.track.Done() {
				c.finishRTSTransition()
			}
		}
	case CameraScript: // the engine places Pose from the script's cut-scene commands
	case CameraAim: // the engine places Pose (bow_aim.go)
	case CameraRTS:
		c.updateRTS(f, dtMs)
	default:
		c.updateFollow(f, hero, heading, dtMs)
	}
}

// strafeDrift returns the yaw delta term of FUN_004352f0 for the movement
// direction a (degrees; 90 = forward, 270 = back, 0 = right, 180 = left):
// a < 180 gives a-90, else 270-a. Forward/back give 0.
func strafeDrift(a float32) float32 {
	if a < 180 {
		return a - 90
	}
	return 270 - a
}

func wrap180(a float32) float32 {
	return float32(math.Mod(float64(a)+540, 360) - 180)
}

func (c *Camera) updateFollow(f *Frame, hero [3]float32, heading float32, dtMs int) {
	t := c.Follow
	d := t.Dist
	// Zoom (FUN_00438720): the wheel's direction (magnitude ignored) is
	// overridden by the zoom keys (out wins); dist -/+= dt*0.6, snapped to the
	// limits. The ,/. rotate keys are not read by the action-mode controllers
	// [C: h1 §4], so there is no manual rotation here.
	step := t.ZoomPerMs * float32(dtMs)
	zoom := 0
	if f.Zoom > 0 {
		zoom = 1
	} else if f.Zoom < 0 {
		zoom = 2
	}
	if f.IsDown(ActZoomIn) {
		zoom = 1
	}
	if f.IsDown(ActZoomOut) {
		zoom = 2
	}
	switch zoom {
	case 1:
		d -= step
	case 2:
		d += step
	}
	c.Follow.Dist = clamp(d, t.MinDist, t.MaxDist)

	// Shift-centre ease (K/J, 0x4384E0). In FPS only the hero-switch ease
	// runs (Retarget): the FPS chain's 0x436190(0) releases it every frame.
	if c.ShiftCentre {
		c.easeCentre(f.IsDown(ActCenterCamera), dtMs)
	} else if c.centre != centreFree {
		c.easeCentre(false, dtMs)
	}

	// Yaw drift (FUN_004352f0): K/J only, see StrafeDrift.
	if c.StrafeDrift && c.MoveAngle >= 0 && dtMs > 0 {
		c.YawOffset += strafeDrift(c.MoveAngle) * FollowStrafeYawPerMs * float32(dtMs) * 180 / math.Pi
	}
	c.YawOffset = wrap180(c.YawOffset)
	if !c.ShiftCentre && f.IsPressed(ActCenterCamera) {
		c.YawOffset = 0
	}

	// FPS mouse pitch (FUN_00431790), kept within [-20, +35] deg; it persists
	// only in the FPS scheme, K/J reinstall 11/15 deg every frame.
	// A change that lowers the eye (pitch up) is reverted when the eye would
	// end below the terrain (i45 sec 2). Initial FPS pitch: ResetPose.
	if c.ForcePitch {
		c.pitchAdj = 0
	}
	if f.LookPitchDeg != 0 {
		base := c.basePitch()
		old := base + c.pitchAdj
		np := clamp(old+f.LookPitchDeg, AimPitchMinDeg, AimPitchMaxDeg)
		if np >= old || !c.eyeBelowGround(hero[0], hero[1], hero[2]+t.PivotHeight, heading+c.YawOffset, np, c.Follow.Dist) {
			c.pitchAdj = np - base
		}
	}
	pitch := c.basePitch() + c.pitchAdj

	want := Pose{X: hero[0], Y: hero[1], Z: hero[2] + t.PivotHeight, HDir: heading + c.YawOffset, VDir: pitch, Dist: c.Follow.Dist}
	if c.Boom != nil {
		want = c.Boom(want)
	} else if c.Collide != nil {
		pr := float64(want.VDir) * math.Pi / 180
		hr := float64(want.HDir) * math.Pi / 180
		cv := float32(math.Cos(pr))
		eye := [3]float32{want.X - want.Dist*cv*float32(math.Cos(hr)), want.Y - want.Dist*cv*float32(math.Sin(hr)),
			want.Z + want.Dist*float32(math.Sin(pr))}
		length := want.Dist + FollowCollisionPad
		if frac, hit := c.Collide([3]float32{want.X, want.Y, want.Z}, eye, length); hit {
			want.Dist *= clamp(frac, 0, 1)
		}
	}
	k := clamp(t.Lag, 0, 1)
	if !c.inited || k >= 1 {
		c.Pose = want
		c.inited = true
		return
	}
	c.Pose.X += (want.X - c.Pose.X) * k
	c.Pose.Y += (want.Y - c.Pose.Y) * k
	c.Pose.Z += (want.Z - c.Pose.Z) * k
	c.Pose.HDir += wrapDiff(c.Pose.HDir, want.HDir) * k
	c.Pose.VDir, c.Pose.Dist, c.Pose.Roll = want.VDir, want.Dist, 0
}

// eyeBelowGround is the terrain test of FUN_00431790: the eye of a pose with
// pivot (x, y, z), heading h, pitch v (degrees) and distance d lies below the
// Ground height.
func (c *Camera) eyeBelowGround(x, y, z, h, v, d float32) bool {
	if c.Ground == nil {
		return false
	}
	e := PoseEye(Pose{X: x, Y: y, Z: z, HDir: h, VDir: v, Dist: d})
	g, ok := c.Ground(e[0], e[1])
	return ok && e[2] < g
}

// PoseEye is the eye of a pose (FUN_00423290): pivot - dist*forward with
// forward (cos v cos h, cos v sin h, -sin v); dist 0 puts the eye at the pivot.
func PoseEye(p Pose) [3]float32 {
	hr, vr := float64(p.HDir)*math.Pi/180, float64(p.VDir)*math.Pi/180
	cv := math.Cos(vr)
	d := float64(p.Dist)
	return [3]float32{p.X - float32(d*cv*math.Cos(hr)), p.Y - float32(d*cv*math.Sin(hr)), p.Z + float32(d*math.Sin(vr))}
}

// rtsStartDist is the entry distance: the remembered RTS distance walked down
// by 200 until the validity probe accepts it, floored at the follow distance.
func (c *Camera) rtsStartDist() float32 {
	d := c.RTS.Dist
	if c.Valid != nil {
		p := c.Pose
		p.VDir = c.RTS.Pitch
		for d > c.Follow.Dist {
			p.Dist = d
			if c.Valid(p) {
				break
			}
			d -= RTSEntryStepDist
		}
	}
	return max(d, c.Follow.Dist)
}

// startRTSTransition builds the rts_play track from the rts_init template
// around the current pivot (0x43fc90) and plays it through the track
// machinery. The exit is startRTSExit.
func (c *Camera) startRTSTransition() {
	tmpl, final := c.RTSInit, c.rtsStartDist()
	cur := c.Pose
	keys := make([]resources.CameraKeyframe, len(tmpl.Keyframes))
	for i, k := range tmpl.Keyframes {
		keys[i] = resources.CameraKeyframe{FrameTimeMS: k.FrameTimeMS, X: cur.X, Y: cur.Y, Z: cur.Z + k.Z,
			HDir: cur.HDir, VDir: k.VDir, RotA: cur.Roll, CamDist: min(final, k.CamDist)}
	}
	if n := len(keys); n > 0 {
		keys[0].VDir, keys[0].CamDist = cur.VDir, cur.Dist
		keys[n-1].CamDist = final
	}
	c.track = NewTrackPlayer(resources.CameraTrack{MapName: tmpl.MapName, TrackName: "rts_play", Keyframes: keys})
	c.rtsPhase = rtsPhaseEnter
	c.Mode = CameraTrack
}

// lerp32 is 0x447930: (b - a) * t + a.
func lerp32(a, b, t float32) float32 { return (b-a)*t + a }

// keyT is i/(n-1) of the exit track key loops (0 for a single key).
func keyT(i, n int) float32 {
	if n < 2 {
		return 0
	}
	return float32(i) / float32(n-1)
}

// startRTSExit is the track part of 0x4404C0(animate) [C i63 Q1]: the "aim"
// track built from rts_aim plays only when the hero stands more than 200
// (planar) from the camera pivot. It pans the pivot to the hero (x, y =
// lerp(pivot, hero, i/(n-1)), z = pivot z + template z) at the current yaw and
// roll with the template pitch, while pulling out to the current distance +
// the template distance (800 in rts.cm) on keys 1..n-1; key 0 keeps the
// current distance. Otherwise (or without the template) the deinit track
// starts at once. No hero clip is played.
func (c *Camera) startRTSExit(hero [3]float32, heading float32) {
	p := c.Pose
	dx, dy := float64(hero[0]-p.X), float64(hero[1]-p.Y)
	if c.RTSAim == nil || len(c.RTSAim.Keyframes) == 0 || math.Hypot(dx, dy) <= RTSAimMinDist {
		c.startRTSDeinit(hero, heading)
		return
	}
	tmpl := c.RTSAim
	n := len(tmpl.Keyframes)
	keys := make([]resources.CameraKeyframe, n)
	for i, k := range tmpl.Keyframes {
		t := keyT(i, n)
		keys[i] = resources.CameraKeyframe{FrameTimeMS: k.FrameTimeMS,
			X: lerp32(p.X, hero[0], t), Y: lerp32(p.Y, hero[1], t), Z: p.Z + k.Z,
			HDir: p.HDir, VDir: k.VDir, RotA: p.Roll, CamDist: p.Dist + k.CamDist}
	}
	keys[0].CamDist = p.Dist
	c.track = NewTrackPlayer(resources.CameraTrack{MapName: tmpl.MapName, TrackName: "rts_play", Keyframes: keys})
	c.rtsPhase, c.Mode = rtsPhaseAim, CameraTrack
}

// startRTSDeinit is 0x442EF0 [C i63 Q1, dis 0x442FA2..0x4432D6]: from the
// current pose p, per key x, y = hero, z = hero z + template z + 50, yaw =
// plain lerp(p yaw, hero heading, i/(n-1)) (no angle wrap), template pitch,
// p roll, distance min(template, p dist); key 0 is the current pose and the
// last key ends at the follow distance and the follow pitch.
func (c *Camera) startRTSDeinit(hero [3]float32, heading float32) {
	p, tmpl := c.Pose, c.RTSDeinit
	n := len(tmpl.Keyframes)
	keys := make([]resources.CameraKeyframe, n)
	for i, k := range tmpl.Keyframes {
		keys[i] = resources.CameraKeyframe{FrameTimeMS: k.FrameTimeMS,
			X: hero[0], Y: hero[1], Z: hero[2] + k.Z + RTSDeinitLift,
			HDir: lerp32(p.HDir, heading, keyT(i, n)), VDir: k.VDir, RotA: p.Roll, CamDist: min(k.CamDist, p.Dist)}
	}
	if n > 0 {
		keys[0] = resources.CameraKeyframe{FrameTimeMS: keys[0].FrameTimeMS, X: p.X, Y: p.Y, Z: p.Z,
			HDir: p.HDir, VDir: p.VDir, RotA: p.Roll, CamDist: p.Dist}
		keys[n-1].CamDist, keys[n-1].VDir = c.Follow.Dist, c.basePitch()
	}
	c.track = NewTrackPlayer(resources.CameraTrack{MapName: tmpl.MapName, TrackName: "rts_play", Keyframes: keys})
	c.rtsPhase, c.Mode = rtsPhaseDeinit, CameraTrack
}

func (c *Camera) finishRTSTransition() {
	entering := c.rtsPhase == rtsPhaseEnter
	c.rtsPhase, c.track = rtsPhaseNone, nil
	c.edgeSpeed = 0
	if entering {
		c.Mode = CameraRTS
		return
	}
	// 0x447860: 0x436190(1) / 0x436190(0) then 0x4384E0 until done, so the
	// follow yaw snaps to the hero heading [C i63 Q1.5]. The fog clamp
	// 0x6169D0(1) has no port counterpart.
	c.YawOffset, c.centre = 0, centreFree
	c.Mode = CameraTrack // not RTS: skip the exit-transition branch of SetMode
	c.SetMode(CameraFollow)
}

// LeaveRTSInstant is 0x42DF50(0) (load / teardown): the mode leaves at once,
// with no exit tracks [C i63 Q1.1].
func (c *Camera) LeaveRTSInstant() {
	if c.Mode == CameraRTS || c.rtsPhase != rtsPhaseNone {
		c.rtsPhase, c.track, c.edgeSpeed = rtsPhaseNone, nil, 0
		c.Mode = CameraTrack // skip the animated exit branch of SetMode
	}
	c.SetMode(CameraFollow)
}

// updateRTS is the RTS camera (h4 sec 2.2): pitch locked, constant-rate
// rotate/zoom/pan in ms, edge scroll, validity-probed apply.
func (c *Camera) updateRTS(f *Frame, dtMs int) {
	t := c.RTS
	dt := float32(dtMs)
	p := c.Pose
	p.VDir = t.Pitch

	// Rotate: action keys, or right-drag mouse dx.
	dirRot := 0
	if f.IsDown(ActRotateCCW) || (f.RightDown && f.MouseDX < 0) {
		dirRot++
	}
	if f.IsDown(ActRotateCW) || (f.RightDown && f.MouseDX > 0) {
		dirRot--
	}
	p.HDir += float32(dirRot) * dt * t.RotateDegPerMs

	// Zoom: dist -/+= 2*dt, clamped to [follow distance, 2500].
	switch {
	case f.IsDown(ActZoomIn) || f.Zoom > 0:
		p.Dist -= t.ZoomPerMs * dt
	case f.IsDown(ActZoomOut) || f.Zoom < 0:
		p.Dist += t.ZoomPerMs * dt
	}
	p.Dist = clamp(p.Dist, c.Follow.Dist, t.MaxDist)

	// Key pan, else edge scroll (pos += dt*v/10, v = 5*dir for keys).
	rad := float64(p.HDir) * math.Pi / 180
	fx, fy := float32(math.Cos(rad)), float32(math.Sin(rad))
	rx, ry := fy, -fx
	var vx, vy float32
	pan := false
	add := func(dx, dy float32) { vx += dx; vy += dy; pan = true }
	if f.IsDown(ActMoveForward) {
		add(fx, fy)
	}
	if f.IsDown(ActMoveBack) {
		add(-fx, -fy)
	}
	if f.IsDown(ActTurnRight) || f.IsDown(ActStrafeRight) {
		add(rx, ry)
	}
	if f.IsDown(ActTurnLeft) || f.IsDown(ActStrafeLeft) {
		add(-rx, -ry)
	}
	if pan {
		k := t.PanPerMs * dt
		p.X += vx * k
		p.Y += vy * k
	} else if dx, dy, ok := c.edgeDir(f, fx, fy, rx, ry); ok {
		if c.edgeSpeed == 0 && (f.MouseDX != 0 || f.MouseDY != 0) {
			c.edgeSpeed = int(p.Dist/t.MaxDist*RTSEdgeSpeedScale + RTSEdgeSpeedBase)
		}
		k := float32(c.edgeSpeed) * dt / RTSStepDivisor
		p.X += dx * k
		p.Y += dy * k
	} else {
		c.edgeSpeed = 0
	}

	// An unchanged pose needs no 0x453930 probe (it was accepted before).
	if p != c.Pose && (c.Valid == nil || c.Valid(p)) {
		c.Pose = p
	}
	c.Pose.VDir = t.Pitch
	c.RTS.Dist = c.Pose.Dist
}

// Edge-scroll per-edge angle constants K (rad) [C: i2 sec 2.3]: top/bottom
// _DAT_009CFF34 = 1.5707964, left _DAT_009CFF28 = 0x400BA058, right
// _DAT_009CFF24 = 0x3F75BE0B.
const (
	edgeKTopBottom = float32(1.5707964)
	edgeKLeft      = float32(2.18166)
	edgeKRight     = float32(0.96032)
)

// edgeDir is 0x445990: the world-space scroll direction for a cursor on a
// screen edge (10 px margin), ok = false in the dead zone. Top, bottom, left
// and right are tested in that order (the corners belong to top/bottom). The
// base vector is the camera forward (top/bottom), -right (left) or right
// (right); it is rotated about Z by theta = -(atan2(v.y, v.x) + K) with v the
// cursor offset from the centre (per-edge signs as in i2). (fx,fy)/(rx,ry)
// are the camera forward and right in world xy.
func (c *Camera) edgeDir(f *Frame, fx, fy, rx, ry float32) (dx, dy float32, ok bool) {
	w, h, m := c.ScreenW, c.ScreenH, c.RTS.EdgeMargin
	if w <= 0 || h <= 0 {
		return 0, 0, false
	}
	cx, cy := float32(f.CursorX), float32(f.CursorY)
	in := func(x0, y0, x1, y1 float32) bool { return cx >= x0 && cx <= x1 && cy >= y0 && cy <= y1 }
	var vx, vy, k, bx, by float32
	switch {
	case in(0, 0, w, m):
		vx, vy, k, bx, by = cx-w/2, -h/2-cy, edgeKTopBottom, fx, fy
	case in(0, h-m, w, h):
		vx, vy, k, bx, by = w/2-cx, cy-h/2, edgeKTopBottom, fx, fy
	case in(0, m, m, h-m):
		vx, vy, k, bx, by = cx-w/2, -h/2-cy, edgeKLeft, -rx, -ry
	case in(w-m, m, w, h-m):
		vx, vy, k, bx, by = cx-w/2, -h/2-cy, edgeKRight, rx, ry
	default:
		return 0, 0, false
	}
	n := float32(math.Hypot(float64(bx), float64(by)))
	if n == 0 {
		return 0, 0, false
	}
	bx, by = bx/n, by/n
	theta := -(math.Atan2(float64(vy), float64(vx)) + float64(k))
	sn, cs := float32(math.Sin(theta)), float32(math.Cos(theta))
	return bx*cs - by*sn, bx*sn + by*cs, true
}

// TrackPlayer plays one .cm camera track the way 0x427D90 does [C: i52,
// i53]: the position (x, y, z) is the cubic Hermite 0x4279B0 between the two
// keys around the current time, with the Catmull-Rom tangents 0x429D00 /
// 0x429A60 computes when the track is built (m[i] = 0.5(P[i]-P[i-1]) +
// 0.5(P[i+1]-P[i]), a missing neighbour being the key itself); h_dir, v_dir,
// rot_a and cam_dist are linear on their raw values (0x427BB0), so the
// unwrapped h_dir (up to 532° in S2L1) turns the long way as authored. At a
// key time the pose equals that key. [PORT] the original truncates the track
// time to whole ms (ftol); the port keeps the fraction.
type TrackPlayer struct {
	Track  resources.CameraTrack
	TimeMs float64
	tan    [][3]float32
}

// NewTrackPlayer starts track t at time 0.
func NewTrackPlayer(t resources.CameraTrack) *TrackPlayer {
	return &TrackPlayer{Track: t, tan: TrackTangents(t)}
}

// TrackTangents is the 0x429D00 loop over 0x429A60(P[i-1], P[i], P[i+1], 0):
// m = ((P[i]-P[i-1]) * 0.5) + ((P[i+1]-P[i]) * 0.5) in float32, the first
// and last keys using themselves as the missing neighbour.
func TrackTangents(t resources.CameraTrack) [][3]float32 {
	ks := t.Keyframes
	out := make([][3]float32, len(ks))
	p := func(i int) [3]float32 { return [3]float32{ks[i].X, ks[i].Y, ks[i].Z} }
	for i := range ks {
		pr, nx := i-1, i+1
		if pr < 0 {
			pr = i
		}
		if nx >= len(ks) {
			nx = i
		}
		a, c, n := p(pr), p(i), p(nx)
		for j := 0; j < 3; j++ {
			out[i][j] = (c[j]-a[j])*0.5 + (n[j]-c[j])*0.5
		}
	}
	return out
}

// hermite is 0x4279B0: ((P0*h00 + m0*h10) + m1*h11) + P1*h01 in float32,
// h00 = 2f³-3f²+1, h10 = f³-2f²+f, h11 = f³-f², h01 = 3f²-2f³.
func hermite(p0, m0, p1, m1 [3]float32, f float32) [3]float32 {
	f2 := f * f
	f3 := f2 * f
	h01 := 3*f2 + -2*f3
	h11 := f3 - f2
	h10 := (f3 - 2*f2) + f
	h00 := (2*f3 - 3*f2) + 1
	var out [3]float32
	for j := 0; j < 3; j++ {
		out[j] = ((p0[j]*h00 + m0[j]*h10) + m1[j]*h11) + p1[j]*h01
	}
	return out
}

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
	if len(tp.tan) != len(ks) {
		tp.tan = TrackTangents(tp.Track)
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
		lerp := func(x, y float32) float32 { return (y-x)*u + x } // 0x427BB0
		pos := hermite([3]float32{a.X, a.Y, a.Z}, tp.tan[i-1], [3]float32{b.X, b.Y, b.Z}, tp.tan[i], u)
		return Pose{X: pos[0], Y: pos[1], Z: pos[2],
			HDir: lerp(a.HDir, b.HDir), VDir: lerp(a.VDir, b.VDir), Roll: lerp(a.Roll, b.Roll), Dist: lerp(a.Dist, b.Dist)}
	}
	return key(ks[len(ks)-1])
}
