package engine

import (
	"math"

	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/input"
)

// cutCamera drives the cut-scene camera of the mission script
// (change_camera_in_cut_scene / start_cut_scene*: 0x6CCF00, 0x6CB9E0). A move
// of 0 cuts to the pose at once; otherwise the pose blends over the
// cut_scene_move track length (5.2 s, i9 Q6). [H] the blend is an eased
// linear interpolation of pivot, distance and angles; the original plays the
// 15-key cut_scene_play track built from the template's offsets.
type cutCamera struct {
	from, to input.Pose
	t, dur   float64
}

// cutActive reports whether the script's cut scene owns the screen (the
// cut-scene object is running or the cut-scene flag is set, ctl+0x744).
func (ps *playSession) cutActive() bool {
	sc := ps.mp.script
	if sc == nil {
		return false
	}
	c := &sc.State().Cut
	return c.Busy || c.Active
}

// stepCutCamera applies the camera commands the script queued and advances
// the blend by dtMs; it hands the camera back to the follow mode when the cut
// scene ends.
func (ps *playSession) stepCutCamera(sc *missionScript, dtMs int) {
	ws := sc.State()
	stage := ps.mp.stage
	for _, cmd := range ws.DrainCamera() {
		if !cmd.HasPose || stage == nil {
			continue
		}
		wx, wy := float32(cmd.Pose[0]), float32(cmd.Pose[1])
		// [H] only one stage is loaded: a camera aimed at another stage keeps
		// the current view instead of showing an empty scene.
		if !stage.Contains(wx, wy) {
			continue
		}
		lx, ly := stage.ToLocal(wx, wy)
		to := input.Pose{X: lx, Y: ly, Z: float32(cmd.Pose[2]), Dist: float32(cmd.Pose[3]),
			HDir: float32(cmd.Pose[4]), VDir: float32(cmd.Pose[5])}
		if ps.cam.Mode != input.CameraScript {
			ps.cam.Mode = input.CameraScript
			ps.cutCam = nil
		}
		if cmd.Move && ps.cutCam == nil {
			ps.cutCam = &cutCamera{from: ps.cam.Pose, to: to, dur: float64(gscript.DefaultCutMoveMs)}
			if ws.CutMoveMs > 0 {
				ps.cutCam.dur = float64(ws.CutMoveMs)
			}
		} else if cmd.Move {
			ps.cutCam = &cutCamera{from: ps.cam.Pose, to: to, dur: ps.cutCam.dur}
		} else {
			ps.cutCam = nil
			ps.cam.Pose = to
		}
	}
	if ps.cam.Mode != input.CameraScript {
		return
	}
	if !ps.cutActive() {
		ps.cutCam = nil
		ps.cam.SetMode(input.CameraFollow)
		return
	}
	if cc := ps.cutCam; cc != nil {
		cc.t += float64(dtMs)
		ps.cam.Pose = lerpPose(cc.from, cc.to, float32(smooth(cc.t/cc.dur)))
		if cc.t >= cc.dur {
			ps.cutCam = nil
		}
	}
}

func lerpPose(a, b input.Pose, f float32) input.Pose {
	l := func(x, y float32) float32 { return x + (y-x)*f }
	ang := func(x, y float32) float32 { // shortest way round
		d := float32(math.Mod(float64(y-x)+540, 360) - 180)
		return x + d*f
	}
	return input.Pose{X: l(a.X, b.X), Y: l(a.Y, b.Y), Z: l(a.Z, b.Z), HDir: ang(a.HDir, b.HDir),
		VDir: ang(a.VDir, b.VDir), Roll: l(a.Roll, b.Roll), Dist: l(a.Dist, b.Dist)}
}

// smooth is the smoothstep ease of the blend, f clamped to 0..1.
func smooth(f float64) float64 {
	f = math.Min(math.Max(f, 0), 1)
	return f * f * (3 - 2*f)
}
