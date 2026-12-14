package engine

import (
	"strconv"
	"strings"

	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/input"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/world"
)

// cutCamera drives the cut-scene camera of the mission script
// (change_camera_in_cut_scene / start_cut_scene*: 0x6CCF00, 0x6CB9E0). A move
// of 0 cuts to the pose at once. A move builds the 15-key cut_scene_play track
// from the Resource/cutscene.cm cut_scene_move template and the current and
// target poses, exactly as 0x6CCF00 fills it (i26): keys 0-4 hold the current
// position and take max(template, current) pitch and distance, keys 5-9 slide
// x, y to the target, keys 10-14 turn the heading to the target; key 0 keeps
// the current pitch and distance, the last key takes the target's. The track
// is played by input.TrackPlayer as 0x427D90 plays it: Hermite position with
// the Catmull-Rom tangents 0x429D00 recomputes after 0x6CCF00 fills it,
// linear angles and distance [C: i52, 0x6CCF00 -> 0x429D00, 0x4279B0].
//
// A stage track started by start_cut_scene_camera (0x6537A0 -> 0x428850)
// runs from delayMs on, at track time trunc(elapsed * speed) [C: i53 0x427D90].
type cutCamera struct {
	tp      *input.TrackPlayer
	stage   bool
	elapsed int
	delayMs int
	speed   float32
	hold    bool
	// node is the world node whose camera set runs the stage track (the
	// unit argument's +0x339, 0x6537A0); its 0x425FC0 step only plays it.
	node *streamNode
}

// advance moves the track clock by dtMs.
func (cc *cutCamera) advance(dtMs int) {
	if !cc.stage {
		cc.tp.Advance(dtMs)
		return
	}
	cc.elapsed += dtMs
	if run := cc.elapsed - cc.delayMs; run > 0 {
		cc.tp.TimeMs = float64(int64(float64(run) * float64(cc.speed))) // ftol(int64(now - start) * speed)
	}
}

// stageCameraTrackMs lists the animated tracks of every stage .cm of the
// world (0x4F2F80 loads map\<dir>\<stage>.cm at stage load) with their last
// key time, for start_cut_scene_camera.
func stageCameraTrackMs(fsys *vfs.FS, w *world.World) map[string]int {
	out := map[string]int{}
	if w == nil {
		return out
	}
	for _, st := range w.Stages {
		tracks, err := resources.LoadCM(fsys, "map/"+w.MapDir+"/"+st.Node.Name+".cm")
		if err != nil {
			continue
		}
		for _, t := range tracks {
			k := strings.ToLower(t.TrackName)
			if _, dup := out[k]; !dup && t.Animated && len(t.Keyframes) > 0 {
				out[k] = int(t.Keyframes[len(t.Keyframes)-1].FrameTimeMS)
			}
		}
	}
	return out
}

// stageCameraTrack finds an animated track of the current stage's .cm by
// name (0x429C70, case-insensitive); ps.stageCam is loaded with the session.
func (ps *playSession) stageCameraTrack(name string) (resources.CameraTrack, bool) {
	for _, t := range ps.stageCam {
		if t.Animated && strings.EqualFold(t.TrackName, name) {
			return t, true
		}
	}
	return resources.CameraTrack{}, false
}

// startStageCamera plays the cut_scene_camera command (args unit, name,
// delay, speed, loop, hold) on the cut-scene camera.
func (ps *playSession) startStageCamera(cmd gscript.CameraCmd) {
	if len(cmd.Args) < 4 {
		return
	}
	t, ok := ps.stageCameraTrack(cmd.Args[1])
	if !ok {
		return
	}
	delay, _ := strconv.Atoi(cmd.Args[2])
	speed, _ := strconv.ParseFloat(cmd.Args[3], 64)
	hold := len(cmd.Args) > 5 && cmd.Args[5] != "0"
	if ps.cam.Mode != input.CameraScript {
		// 0x6537A0 -> 0x428850 only sets the track (+0x18) and its clock
		// (+0x38, +0x3C, +0x40): no slot is saved to +0x30 (that is
		// 0x6CB9E0's), so the end hands the camera to the follow slot.
		ps.cutSaved, ps.cutSavedOK, ps.cutSlot = ps.cam.Pose, true, input.CameraFollow
		ps.cam.Mode = input.CameraScript
	}
	ps.cutCam = &cutCamera{tp: input.NewTrackPlayer(t), stage: true, delayMs: delay, speed: float32(speed), hold: hold}
	if rec, err := strconv.Atoi(cmd.Args[0]); err == nil && ps.mp.stream != nil {
		ps.cutCam.node = ps.mp.stream.links[int32(rec)]
	}
	if delay <= 0 {
		ps.cam.Pose = ps.cutCam.tp.Pose()
	}
}

// loadCutTemplate reads the cut_scene_move template track; nil when the file
// or track is missing (the move then cuts at once).
func loadCutTemplate(fsys *vfs.FS) *resources.CameraTrack {
	tracks, err := resources.LoadCM(fsys, "Resource/cutscene.cm")
	if err != nil {
		return nil
	}
	for i := range tracks {
		if strings.EqualFold(tracks[i].TrackName, "cut_scene_move") && len(tracks[i].Keyframes) >= 2 {
			return &tracks[i]
		}
	}
	return nil
}

// buildCutTrack fills the playing track from the template, the current pose
// and the target pose (0x6CCF00 loops; angles in degrees).
func buildCutTrack(tpl *resources.CameraTrack, cur, to input.Pose) resources.CameraTrack {
	n := len(tpl.Keyframes)
	out := resources.CameraTrack{MapName: tpl.MapName, TrackName: "cut_scene_play", Keyframes: make([]resources.CameraKeyframe, n)}
	lerp := func(a, b, f float32) float32 { return (b-a)*f + a } // 0x6CDF70
	maxf := func(tpl, c float32) float32 {
		if tpl <= c {
			return c
		}
		return tpl
	}
	for k, tk := range tpl.Keyframes {
		kf := resources.CameraKeyframe{FrameTimeMS: tk.FrameTimeMS, RotA: cur.Roll}
		switch {
		case k < 5:
			kf.X, kf.Y, kf.Z, kf.HDir = cur.X, cur.Y, cur.Z+tk.Z, cur.HDir
			kf.VDir, kf.CamDist = maxf(tk.VDir, cur.VDir), maxf(tk.CamDist, cur.Dist)
		case k < 10:
			f := float32(k-5) / 4
			kf.X, kf.Y, kf.Z, kf.HDir = lerp(cur.X, to.X, f), lerp(cur.Y, to.Y, f), cur.Z+tk.Z, cur.HDir
			kf.VDir, kf.CamDist = tk.VDir, tk.CamDist
		default:
			kf.X, kf.Y, kf.Z = to.X, to.Y, to.Z+tk.Z
			kf.HDir = lerp(cur.HDir, to.HDir, float32(k-10)/4)
			kf.VDir, kf.CamDist = tk.VDir, maxf(tk.CamDist, to.Dist)
		}
		out.Keyframes[k] = kf
	}
	out.Keyframes[0].VDir, out.Keyframes[0].CamDist = cur.VDir, cur.Dist
	last := &out.Keyframes[n-1]
	last.VDir, last.CamDist = to.VDir, to.Dist
	return out
}

// abortCutScene is the UI abort 0x6CDFA0, run by the page manager (0x6F2340)
// when a pause interface finishes opening: an active cut scene ends at once
// (state 0, not busy, ctl+0x744 cleared, no wipe or bars). The scenario brief
// opened right after end_cut_scene_2 + WAIT{black_screen} therefore appears on
// the scene, not under the state-7 black quad [C i26]. [PORT] applied when
// the brief opens; the original runs 0x6CDFA0 when the page manager 0x6F2340
// sees the open transition finish (i52 r26, i57 row 30); other
// modal interfaces (buy, letter) are not decoded.
func abortCutScene(ws *gscript.WorldState) {
	c := &ws.Cut
	if !c.Busy && !c.Active && c.State == 0 {
		return
	}
	c.Busy, c.Active, c.State = false, false, 0
	c.Wipe, c.CamMove, c.Alpha, c.WipeOffset = false, false, 0, 0
}

// cutActive reports whether the script's cut scene owns the screen (the
// cut-scene object is running or the cut-scene flag is set, ctl+0x744).
func (ps *playSession) cutActive() bool {
	if ps.mp == nil {
		return false
	}
	sc := ps.mp.script
	if sc == nil {
		return false
	}
	c := &sc.State().Cut
	return c.Busy || c.Active
}

// stepCutCamera applies the camera commands the script queued and advances
// the blend by dtMs; it hands the camera back to the slot saved at the start
// (cutRestoreSlot) when the cut scene ends.
func (ps *playSession) stepCutCamera(sc *missionScript, dtMs int) {
	ws := sc.State()
	stage := ps.mp.stage
	for _, cmd := range ws.DrainCamera() {
		if cmd.Return {
			ps.cutReturn(cmd.Wipe)
			continue
		}
		if cmd.Name == "cut_scene_camera" {
			ps.startStageCamera(cmd)
			continue
		}
		if !cmd.HasPose || stage == nil {
			continue
		}
		// The pose is a world point; the play frame is the stage in play's
		// (a pose over a neighbour node streams it in: the cut-scene branch of
		// 0x44C800 applies at once, node_stream.go).
		wx, wy := float32(cmd.Pose[0]), float32(cmd.Pose[1])
		lx, ly := stage.ToLocal(wx, wy)
		to := input.Pose{X: lx, Y: ly, Z: float32(cmd.Pose[2]), Dist: float32(cmd.Pose[3]),
			HDir: float32(cmd.Pose[4]), VDir: float32(cmd.Pose[5])}
		if ps.cam.Mode != input.CameraScript {
			// 0x6CB9E0: +0x30 = the active camera slot (0x563DC0). The follow
			// camera 0x563A20 only runs while slot 0 is active (0x44C800), so
			// that slot keeps the pose of the last gameplay frame until the
			// end glide reads it (0x6CC6A0).
			ps.bowLeaveFor() // 0x6CB9E0 -> 0x42B6E0: the range mode ends (bow_aim.go)
			// The slot is read after 0x42B6E0 (0x6CB9E0 l.69-70, 0x6CAD50 l.70-71).
			ps.cutSaved, ps.cutSavedOK, ps.cutSlot = ps.cam.Pose, true, ps.cam.Mode
			ps.cam.Mode = input.CameraScript
			ps.cutCam = nil
		}
		if cmd.Move && ps.cutTpl != nil {
			ps.cutCam = &cutCamera{tp: input.NewTrackPlayer(buildCutTrack(ps.cutTpl, ps.cam.Pose, to))}
		} else {
			ps.cutCam = nil
			ps.cam.Pose = to
		}
	}
	if ps.cam.Mode != input.CameraScript {
		return
	}
	// An ending wipe restores the gameplay slot when the black hold expires
	// (0x6CA660 state 7 -> 6, 0x429860(+0x30)); the controls stay locked
	// until the cut scene is over.
	if c := &ws.Cut; c.Ending && c.State == 6 && !c.Closing {
		ps.cutCam = nil
		ps.cutRestoreSlot()
		return
	}
	if !ps.cutActive() {
		if cc := ps.cutCam; cc != nil { // the return track's last step lands on the saved pose
			cc.advance(dtMs)
			ps.cam.Pose = cc.tp.Pose()
		}
		ps.cutCam = nil
		ps.cutRestoreSlot()
		return
	}
	if cc := ps.cutCam; cc != nil {
		cc.advance(dtMs)
		if !cc.stage || cc.elapsed > cc.delayMs {
			ps.cam.Pose = cc.tp.Pose()
		}
		if cc.tp.Done() {
			ps.cutCam = nil // the pose stays on the last key (slot 2; hold re-applies it)
		}
	}
}

// cutRestoreSlot is 0x429860(+0x30) when the cut scene ends (0x6CA660 l.122
// at the fade end, l.51 at the wipe hold expiry): the camera slot that was
// active when the cut scene took the camera comes back. The follow slot 0 is
// recomputed from the hero every frame (0x563A20); any other slot (RTS slot
// 4, a playing track) was not drawn by the cut scene, so it resumes with the
// pose it had (the port keeps one pose, saved as ps.cutSaved).
func (ps *playSession) cutRestoreSlot() {
	slot, ok := ps.cutSlot, ps.cutSavedOK
	ps.cutSavedOK, ps.cutSlot = false, input.CameraFollow
	if !ok || slot == input.CameraFollow || slot == input.CameraScript {
		ps.cam.SetMode(input.CameraFollow)
		return
	}
	ps.cam.Mode, ps.cam.Pose = slot, ps.cutSaved
}

// cutReturn is the camera branch of end_cut_scene (0x6CC6A0 with the camera
// flag): the cut_scene_play track is filled from the cut-scene pose (slot 5)
// to the saved gameplay pose (slot +0x30) exactly as for a move into the
// cut scene, and played from now; the cut scene ends after it (state 4 with
// +0x13). With the wipe the track plays behind the wipe and the gameplay
// slot comes back in the black, so the port does not glide. Without a saved
// pose (the camera never left the gameplay mode) there is nothing to return
// from.
func (ps *playSession) cutReturn(wipe bool) {
	if wipe || ps.cam.Mode != input.CameraScript || !ps.cutSavedOK {
		return
	}
	if ps.cutTpl == nil {
		ps.cutCam = nil
		ps.cam.Pose = ps.cutSaved
		return
	}
	ps.cutCam = &cutCamera{tp: input.NewTrackPlayer(buildCutTrack(ps.cutTpl, ps.cam.Pose, ps.cutSaved))}
}
