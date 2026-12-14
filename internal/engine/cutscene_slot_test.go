package engine

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/input"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

// runScriptSource replaces the live mission VM with one over src (the same
// host and scenario state), so the next frames run it on the engine tick.
func runScriptSource(t *testing.T, ps *playSession, src string) {
	t.Helper()
	sc := ps.mp.script
	parsed, err := gscript.Load("slot.sce", func(string) ([]byte, error) { return []byte(src), nil })
	if err != nil {
		t.Fatal(err)
	}
	sc.driver.VM = gscript.New(parsed, gscript.Config{Host: sc, State: sc.driver.VM.State(), Seed: 1})
}

// 0x6CB9E0 saves the active camera slot (+0x30, 0x563DC0) after 0x42B6E0 and
// 0x6CA660 restores that slot when the cut scene ends (0x429860(+0x30)): a cut
// scene started from the RTS camera (slot 4) ends back in the RTS camera with
// its pose, not in the follow camera. start_cut_scene and end_cut_scene run in
// the script VM on the live engine frame; 2 ms and 33 ms frames agree.
func TestCutSceneEndRestoresRTSSlot(t *testing.T) {
	t.Parallel()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	run := func(step time.Duration) (input.CameraMode, input.Pose, input.Pose) {
		eng, err := Boot(BootOptions{ConfigPath: filepath.Join(t.TempDir(), "joa.toml"), DataDir: root,
			Headless: true, Width: 640, Height: 480, Mission: 1, Play: true, NoAI: true, Scheme: "K",
			SimSeed: 1, CosmeticSeed: 2})
		if err != nil {
			t.Fatal(err)
		}
		defer eng.Close()
		win := eng.Window.(*platform.HeadlessWindow)
		frame := func() {
			win.EnqueueInput(platform.InputSnapshot{Focused: true})
			eng.StepFrame(step)
		}
		frame()
		ps := eng.preview.play
		if ps == nil || ps.mp.script == nil || ps.cutTpl == nil {
			t.Fatal("play session, mission script or cut_scene_move template missing")
		}
		// The RTS camera (slot 4) is active before the cut scene.
		ps.rts.Active = true
		ps.cam.Mode = input.CameraRTS
		ps.cam.Pose = input.Pose{X: ps.pos[0] - 400, Y: ps.pos[1] + 250, Z: ps.pos[2], HDir: 45, VDir: ps.cam.RTS.Pitch, Dist: 1500}
		frame()
		if ps.cam.Mode != input.CameraRTS {
			t.Fatalf("RTS camera not kept: %v", ps.cam.Mode)
		}
		before := ps.cam.Pose
		o := ps.mp.stage.Origin
		runScriptSource(t, ps, fmt.Sprintf(`{ init { FUNC("start_cut_scene", 1, 0, %d, %d, %d, 500, 120, 30) } }`,
			int(o[0]+ps.pos[0]+300), int(o[1]+ps.pos[1]), int(ps.pos[2]+100)))
		for i := 0; i < 50 && ps.cam.Mode != input.CameraScript; i++ {
			frame()
		}
		if ps.cam.Mode != input.CameraScript || ps.cutSlot != input.CameraRTS {
			t.Fatalf("cut camera not taken: mode %v saved slot %v", ps.cam.Mode, ps.cutSlot)
		}
		for i := 0; i < int(time.Second/step); i++ {
			frame()
		}
		runScriptSource(t, ps, `{ init { FUNC("end_cut_scene", 1, 0) } }`)
		for i := 0; i < int(10*time.Second/step) && ps.cam.Mode == input.CameraScript; i++ {
			frame()
		}
		return ps.cam.Mode, ps.cam.Pose, before
	}
	m2, p2, b2 := run(2 * time.Millisecond)
	m33, p33, b33 := run(33 * time.Millisecond)
	d := func(a, b float32) float64 { return math.Abs(float64(a - b)) }
	for _, c := range []struct {
		m    input.CameraMode
		p, b input.Pose
	}{{m2, p2, b2}, {m33, p33, b33}} {
		if c.m != input.CameraRTS {
			t.Fatalf("cut scene ended in camera mode %v, want the RTS slot", c.m)
		}
		if d(c.p.X, c.b.X) > 1 || d(c.p.Y, c.b.Y) > 1 || d(c.p.Dist, c.b.Dist) > 1 || d(c.p.HDir, c.b.HDir) > 0.5 {
			t.Fatalf("RTS pose %+v, want %+v", c.p, c.b)
		}
	}
	if d(p2.X, p33.X) > 1 || d(p2.Y, p33.Y) > 1 {
		t.Fatalf("2 ms %+v vs 33 ms %+v", p2, p33)
	}
}

// start_cut_scene_camera (0x6537A0 -> 0x428850) saves no camera slot: a stage
// track started while the hero aims the bow (camera slot CameraAim) ends in
// the follow camera, not back in the aim camera with the pose of the frame
// the track started.
func TestStageCameraDoesNotRestoreAimSlot(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, true)
	runTicks(ps, 1)
	// A stage .cm animated track (mission 1's stage has none of its own).
	p := ps.pos
	name := "slot_test"
	ps.stageCam = append(ps.stageCam, resources.CameraTrack{TrackName: name, Animated: true, Keyframes: []resources.CameraKeyframe{
		{FrameTimeMS: 0, X: p[0], Y: p[1], Z: p[2], CamDist: 400},
		{FrameTimeMS: 1000, X: p[0] + 100, Y: p[1], Z: p[2], CamDist: 400},
	}})
	ps.cam.Mode = input.CameraAim
	stale := input.Pose{X: ps.pos[0] + 777, Y: ps.pos[1], Z: ps.pos[2], Dist: 33}
	ps.cam.Pose = stale
	ps.startStageCamera(gscript.CameraCmd{Name: "cut_scene_camera", Args: []string{fmt.Sprint(ps.recno), name, "0", "1"}})
	if ps.cam.Mode != input.CameraScript {
		t.Fatalf("stage track not started: mode %v", ps.cam.Mode)
	}
	runTicks(ps, 1) // no cut scene runs: the frame hands the camera back
	if ps.cam.Mode == input.CameraAim || ps.cam.Pose == stale {
		t.Fatalf("stage camera ended in mode %v pose %+v (stale aim %+v)", ps.cam.Mode, ps.cam.Pose, stale)
	}
	if ps.cam.Mode != input.CameraFollow {
		t.Fatalf("stage camera ended in mode %v, want follow", ps.cam.Mode)
	}
}
