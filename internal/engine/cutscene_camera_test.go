package engine

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"testing"

	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/input"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

func testCutTemplate() *resources.CameraTrack {
	times := []float32{0, 500, 800, 1200, 1600, 1800, 2200, 2600, 3000, 3400, 3600, 4000, 4400, 4700, 5200}
	v := []float32{25, 25, 30, 40, 45, 45, 45, 45, 40, 45, 45, 40, 30, 25, 25}
	d := []float32{200, 400, 550, 700, 700, 800, 800, 800, 800, 800, 700, 700, 550, 400, 200}
	t := &resources.CameraTrack{TrackName: "cut_scene_move"}
	for i := range times {
		t.Keyframes = append(t.Keyframes, resources.CameraKeyframe{FrameTimeMS: times[i], VDir: v[i], CamDist: d[i]})
	}
	return t
}

// The 15-key track is filled as 0x6CCF00 does (i26).
func TestBuildCutTrack(t *testing.T) {
	cur := input.Pose{X: 0, Y: 100, Z: 10, HDir: 40, VDir: 50, Roll: 3, Dist: 300}
	to := input.Pose{X: 400, Y: 500, Z: 20, HDir: 120, VDir: 10, Dist: 250}
	tr := buildCutTrack(testCutTemplate(), cur, to)
	k := tr.Keyframes
	if len(k) != 15 || k[14].FrameTimeMS != 5200 {
		t.Fatalf("keys %d", len(k))
	}
	if k[0].VDir != 50 || k[0].CamDist != 300 { // key 0 keeps the current pitch and distance
		t.Fatalf("key0 %+v", k[0])
	}
	if k[1].VDir != 50 || k[1].CamDist != 400 || k[1].X != 0 || k[1].HDir != 40 { // max(template, current)
		t.Fatalf("key1 %+v", k[1])
	}
	if k[7].X != 200 || k[7].Y != 300 || k[7].VDir != 45 || k[7].CamDist != 800 { // halfway slide
		t.Fatalf("key7 %+v", k[7])
	}
	if k[10].X != 400 || k[10].HDir != 40 || k[12].HDir != 80 || k[10].Z != 20 {
		t.Fatalf("keys 10/12 %+v %+v", k[10], k[12])
	}
	if k[14].VDir != 10 || k[14].CamDist != 250 || k[14].HDir != 120 {
		t.Fatalf("last %+v", k[14])
	}
}

// The track depends on elapsed game time only (2 ms vs 33 ms ticks).
func TestCutCameraTrackFrameIndependent(t *testing.T) {
	cur := input.Pose{HDir: 170, VDir: 20, Dist: 100}
	to := input.Pose{X: 1000, Y: -500, HDir: 175, VDir: 30, Dist: 300}
	run := func(step int) input.Pose {
		tp := input.NewTrackPlayer(buildCutTrack(testCutTemplate(), cur, to))
		for ms := 0; ms < 3300; ms += step {
			tp.Advance(step)
		}
		return tp.Pose()
	}
	a, b := run(2), run(33)
	if a.X != b.X || a.Dist != b.Dist || a.HDir != b.HDir {
		t.Fatalf("2 ms %+v vs 33 ms %+v", a, b)
	}
	if a.X < 1 || a.X >= 1000 {
		t.Fatalf("not mid track: %+v", a)
	}
}

// M5 event 0 (LaHire's speech): the end_cut_scene_2 wipe holds black (state
// 7) while the scenario brief opens. The page manager aborts the cut scene
// when the brief opens (0x6CDFA0), so the scene is visible behind it, not a
// full-screen black quad (the "black screen after his speech" report).
func TestM5LaHireSpeechBriefNotBlack(t *testing.T) {
	t.Parallel()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	dir := t.TempDir()
	eng, err := Boot(BootOptions{DataDir: root, Override: dir, ConfigPath: filepath.Join(dir, "joa.toml"),
		Headless: true, Mission: 5, Play: true, HUD: true, NoAI: true, FixedTick: true,
		Time: NewSyntheticTime(), MaxTicks: 5, SimSeed: 1, CosmeticSeed: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	if err := eng.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	ps := eng.preview.play
	sc := ps.mp.script
	o := ps.mp.stage.Origin
	sc.SetUnitPos(int(ps.recno), float64(o[0]+6406), float64(o[1]+1700), 2) // inside Event0
	dev := eng.Window.(*platform.HeadlessWindow).NullDevice()
	ws := sc.State()
	sawBlack := false
	for i := 0; i < 2000 && !ws.Brief.Open; i++ {
		eng.MaxTicks++
		eng.QuitRequested = false
		if err := eng.Run(context.Background()); err != nil {
			t.Fatal(err)
		}
		if ws.Cut.State == 7 {
			sawBlack = true
		}
	}
	if !ws.Brief.Open || !sawBlack {
		t.Fatalf("brief open %v, black hold seen %v", ws.Brief.Open, sawBlack)
	}
	// One more frame so the UI sees the open brief.
	eng.MaxTicks++
	eng.QuitRequested = false
	if err := eng.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if ov := ws.Cut.Overlay(); ov.Visible || ws.Cut.Active || ws.Cut.Busy {
		t.Fatalf("cut scene still on over the brief: %+v %+v", ws.Cut, ov)
	}
	before := dev.DrawCalls
	eng.Modes.Handler().Render(eng.Window)
	if dev.DrawCalls-before < 100 {
		t.Fatalf("scene did not draw behind the brief: %d draw calls", dev.DrawCalls-before)
	}
}

// end_cut_scene(1) on the live mission-1 session: the camera glides from the
// cut-scene pose back to the gameplay pose saved when the cut scene took the
// camera, over the 5200 ms cut_scene_move track, with the controls locked
// until the glide ends; 2 ms and 33 ms frames give the same path.
func TestCutSceneEndGlidesBackToGameplayPose(t *testing.T) {
	t.Parallel()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	dir := t.TempDir()
	eng, err := Boot(BootOptions{DataDir: root, Override: dir, ConfigPath: filepath.Join(dir, "joa.toml"),
		Headless: true, Mission: 1, Play: true, NoAI: true, FixedTick: true,
		Time: NewSyntheticTime(), MaxTicks: 2, SimSeed: 1, CosmeticSeed: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	if err := eng.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	ps := eng.preview.play
	sc := ps.mp.script
	ws := sc.State()
	if ps.cutTpl == nil {
		t.Fatal("no cut_scene_move template")
	}
	o := ps.mp.stage.Origin
	run := func(step int) (mid, last input.Pose, lockedAt3s bool) {
		ps.cam.SetMode(input.CameraFollow)
		ps.cam.Pose = input.Pose{X: ps.pos[0], Y: ps.pos[1], Z: ps.pos[2] + 50, HDir: 30, VDir: 11, Dist: 187.5}
		saved := ps.cam.Pose
		now := int64(1_000_000)
		ws.Cut = gscript.CutScene{Busy: true, Active: true, State: 2, Clock: now}
		ws.Camera = append(ws.Camera, gscript.CameraCmd{HasPose: true,
			Pose: [6]float64{float64(o[0] + ps.pos[0] + 300), float64(o[1] + ps.pos[1]), float64(ps.pos[2] + 100), 500, 120, 30}})
		ps.stepCutCamera(sc, step)
		if ps.cam.Mode != input.CameraScript || ps.cutSaved != saved {
			t.Fatalf("cut camera not taken: mode %v saved %+v", ps.cam.Mode, ps.cutSaved)
		}
		// end_cut_scene(1): state 4, +0x13, track queued.
		ws.Cut.State, ws.Cut.Alpha, ws.Cut.Ending, ws.Cut.CamMove, ws.Cut.Until = 4, 255, true, true, now+gscript.DefaultCutMoveMs
		ws.Camera = append(ws.Camera, gscript.CameraCmd{Move: true, Return: true})
		for el := 0; el < 6000 && ps.cam.Mode == input.CameraScript; el += step {
			now += int64(step)
			ws.CutStateAt(now)
			ps.stepCutCamera(sc, step)
			last = ps.cam.Pose
			if el <= 3000 && el+step > 3000 {
				mid, lockedAt3s = ps.cam.Pose, ps.cutActive()
			}
		}
		if ps.cam.Mode != input.CameraFollow || ps.cutActive() {
			t.Fatalf("step %d: glide did not end: mode %v cut %+v", step, ps.cam.Mode, ws.Cut)
		}
		d := func(a, b float32) float64 { return math.Abs(float64(a - b)) }
		if d(last.X, saved.X) > 1 || d(last.Y, saved.Y) > 1 || d(last.Dist, saved.Dist) > 1 || d(last.VDir, saved.VDir) > 0.5 {
			t.Fatalf("step %d: glide ends at %+v, want %+v", step, last, saved)
		}
		return mid, last, lockedAt3s
	}
	m2, _, l2 := run(2)
	m33, _, l33 := run(33)
	if !l2 || !l33 {
		t.Fatalf("controls not locked mid glide (fade alone ends at 2 s)")
	}
	if math.Abs(float64(m2.X-m33.X)) > 2 || math.Abs(float64(m2.HDir-m33.HDir)) > 0.5 {
		t.Fatalf("2 ms %+v vs 33 ms %+v at 3 s", m2, m33)
	}
}
