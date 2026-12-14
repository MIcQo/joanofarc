package engine

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"joanofarc/internal/input"
	"joanofarc/internal/platform"
)

func keys(down ...platform.Key) platform.InputSnapshot {
	s := platform.InputSnapshot{KeysDown: map[platform.Key]bool{}, KeysPressed: map[platform.Key]bool{}, MouseDown: map[platform.MouseButton]bool{}, Focused: true}
	for _, k := range down {
		s.KeysDown[k] = true
	}
	return s
}

// TestPlayWalkTheStage is the VS1 check on Mission 1 (T1): Joan runs and
// turns under the K scheme without leaving the walkable polygons, F2 enters
// RTS mode, a click selects her and a right-click on the ground issues an
// RTS_MOVE_TO order that she path-finds to.
func TestPlayWalkTheStage(t *testing.T) {
	t.Parallel()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	eng, err := Boot(BootOptions{
		ConfigPath: filepath.Join(t.TempDir(), "joa.toml"),
		DataDir:    root, Headless: true, Width: 1024, Height: 768,
		Mission: 1, Play: true, NoMissionScript: true, Actor: "JOAN_OF_ARC", Scheme: "K",
		Pose: "8200,4950,0,0,25,0,500",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	ps := eng.preview.play
	if ps == nil {
		t.Fatal("no play session")
	}
	step := func(in platform.InputSnapshot, n int) {
		for i := 0; i < n; i++ {
			ps.feed(in)
			ps.tick(33)
		}
	}
	start := ps.pos
	step(keys(platform.KeyUp), 30)
	moved := math.Hypot(float64(ps.pos[0]-start[0]), float64(ps.pos[1]-start[1]))
	if moved < 100 || ps.current != ps.anims["RUN"] {
		t.Fatalf("running 30 ticks moved %.0f units (RunSpeed 5/tick)", moved)
	}
	nav := ps.mp.stage.Nav
	if nav.FindPolygon(ps.pos[0], ps.pos[1], ps.pos[2], 0) == nil {
		t.Fatalf("hero left the walkable polygons at %v", ps.pos)
	}
	step(keys(platform.KeyLeft), 15)
	// K scheme: Left is camera-relative (heading = trunc(cam + 90) each tick)
	// while the camera drifts CCW at dt*3.49e-5*90 rad per tick (5.94 deg at
	// 33 ms): 90 + 14*5.94 = 173 after 15 ticks [C: h1 §2.2-2.3].
	if math.Abs(float64(ps.heading-173)) > 1 {
		t.Fatalf("heading after 15 ticks of Left = %v, want 173", ps.heading)
	}
	step(keys(), 2)
	if ps.current != ps.anims["IDLE"] {
		t.Fatal("standing still must play IDLE")
	}
	// Camera follows behind the hero.
	if ps.cam.Mode != input.CameraFollow || math.Abs(float64(ps.pv.pose.PivotX-ps.pos[0])) > 60 {
		t.Fatalf("follow camera pivot %v vs hero %v", ps.pv.pose, ps.pos)
	}

	// F2 → RTS mode.
	f2 := keys()
	f2.KeysPressed[platform.KeyF2] = true
	step(f2, 1)
	// RESOURCE/rts.cm's rts_init track (1.6 s) plays first.
	if !ps.rts.Active || ps.cam.Mode != input.CameraTrack || ps.cam.RTSInit == nil {
		t.Fatal("F2 did not start the rts_init transition")
	}
	step(keys(), 60)
	if ps.cam.Mode != input.CameraRTS {
		t.Fatal("rts_init did not end in RTS mode")
	}
	// Click on Joan.
	units, _ := ps.screenPick(&input.Frame{})
	var hx, hy float32
	for _, u := range units {
		if u.Recno == ps.recno {
			hx, hy = u.X, u.Y
		}
	}
	click := keys()
	click.MouseX, click.MouseY = float64(hx), float64(hy)
	click.MouseDown[platform.MouseLeft] = true
	step(click, 1)
	release := keys()
	release.MouseX, release.MouseY = float64(hx), float64(hy)
	release.MouseDown[platform.MouseLeft] = false
	step(release, 1)
	if sel := ps.rts.Selection(); len(sel) != 1 || sel[0] != ps.recno {
		t.Fatalf("selection = %v, want hero %d", sel, ps.recno)
	}
	// Right-click on the ground 150 px right of her.
	rc := keys()
	rc.MouseX, rc.MouseY = float64(hx+150), float64(hy)
	rc.MouseDown[platform.MouseRight] = true
	_, pick := ps.screenPick(&input.Frame{CursorX: rc.MouseX, CursorY: rc.MouseY})
	if !pick.OnMap {
		t.Fatal("no ground under the cursor")
	}
	step(rc, 1)
	up := keys()
	up.MouseDown[platform.MouseRight] = false
	if ps.Orders[input.TaskRTSMoveTo] != 1 || ps.mp.walker == nil {
		t.Fatalf("orders = %v", ps.Orders)
	}
	for i := 0; i < 300 && ps.mp.walker.moving; i++ {
		step(up, 1)
	}
	d := math.Hypot(float64(ps.pos[0]-pick.Ground[0]), float64(ps.pos[1]-pick.Ground[1]))
	t.Logf("ran %.0f units in 30 ticks; RTS move to (%.0f, %.0f) ended %.1f units away (route reached=%v)",
		moved, pick.Ground[0], pick.Ground[1], d, ps.mp.walker.route.Reached)
	if ps.mp.walker.route.Reached && d > 2 {
		t.Fatalf("hero stopped %.1f units from the ordered point", d)
	}
}

// TestPlayCutSceneTrack plays S2L1's joan_cut_scene_1 (campaign step 3 =
// SCENARIO_02) through the play session: the camera pose equals the keys.
func TestPlayCutSceneTrack(t *testing.T) {
	t.Parallel()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	eng, err := Boot(BootOptions{
		ConfigPath: filepath.Join(t.TempDir(), "joa.toml"),
		DataDir:    root, Headless: true, Width: 640, Height: 480,
		Mission: 3, Stage: "S2L1", Play: true, Actor: "JOAN_OF_ARC", Track: "joan_cut_scene_1",
		Pose: "1900,1200,0,0,25,0,500",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	ps := eng.preview.play
	tp := ps.cam.Track()
	if tp == nil || ps.cam.Mode != input.CameraTrack {
		t.Fatal("track not playing")
	}
	k0 := tp.Track.Keyframes[0]
	if ps.pv.pose.PivotX != k0.X || ps.pv.pose.HDirDeg != k0.HDir || ps.pv.pose.Distance != k0.CamDist {
		t.Fatalf("start pose %+v, key 0 %+v", ps.pv.pose, k0)
	}
	// Run to the second key's time on the 33/33/34 cadence.
	k1 := tp.Track.Keyframes[1]
	for tick := uint64(0); tp.TimeMs < float64(k1.FrameTimeMS); tick++ {
		ps.feed(keys())
		ps.tick(int(TickDeltaMS(tick)))
	}
	if tp.TimeMs == float64(k1.FrameTimeMS) && (ps.pv.pose.PivotX != k1.X || ps.pv.pose.HDirDeg != k1.HDir) {
		t.Fatalf("pose at key 1 = %+v, key %+v", ps.pv.pose, k1)
	}
	t.Logf("track %s: key 1 at %.0f ms, clock %.0f ms, pose h_dir %.2f (key %.2f)", tp.Track.TrackName, k1.FrameTimeMS, tp.TimeMs, ps.pv.pose.HDirDeg, k1.HDir)
}

// TestPlayInputBetweenTicksAndCapture: a key pressed on a frame that runs no
// simulation tick still acts on the next tick (the poll clears presses), the
// default scheme is FPS with the cursor captured for mouse look, mouse motion
// turns the hero, and RTS mode frees the cursor (T1).
func TestPlayInputBetweenTicksAndCapture(t *testing.T) {
	t.Parallel()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	eng, err := Boot(BootOptions{
		ConfigPath: filepath.Join(t.TempDir(), "joa.toml"),
		DataDir:    root, Headless: true, Width: 1024, Height: 768,
		Mission: 1, Play: true, NoMissionScript: true, Pose: "8200,4950,0,0,25,0,500",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	ps := eng.preview.play
	hw := eng.Window.(*platform.HeadlessWindow)
	if ps.scheme != input.SchemeFPS {
		t.Fatalf("default scheme = %v, want FPS", ps.scheme)
	}
	run := func(in platform.InputSnapshot, dt time.Duration) {
		hw.EnqueueInput(in)
		eng.StepFrame(dt)
	}
	// Let the mode switch to the play mode and settle.
	for i := 0; i < 3; i++ {
		run(keys(), 34*time.Millisecond)
	}
	if !hw.CursorCaptured() {
		t.Fatal("FPS action mode must capture the cursor")
	}
	// Mouse look: 40 px right at 0.18°/px (default Sens 0.0 [C]) = 7.2 -> 7
	// whole degrees clockwise; hero and camera turn together (offset kept).
	h0, c0 := ps.heading, ps.cam.Pose.HDir
	look := keys()
	look.MouseDX = 40
	run(look, time.Millisecond) // no tick this frame
	run(keys(), 34*time.Millisecond)
	if d := wrapDeg(ps.heading - h0); math.Abs(float64(d+7)) > 1 {
		t.Fatalf("mouse look turned %v°, want −7", d)
	}
	if d := wrapDeg(ps.cam.Pose.HDir - c0); math.Abs(float64(d-wrapDeg(ps.heading-h0))) > 1e-3 {
		t.Fatalf("camera turned %v°, hero %v°", d, wrapDeg(ps.heading-h0))
	}
	// A/D strafe: neither the hero heading nor the camera turn.
	h1, c1 := ps.heading, ps.cam.Pose.HDir
	for i := 0; i < 10; i++ {
		run(keys(platform.KeyD), 34*time.Millisecond)
	}
	for i := 0; i < 10; i++ {
		run(keys(platform.KeyA), 34*time.Millisecond)
	}
	if ps.heading != h1 || ps.cam.Pose.HDir != c1 {
		t.Fatalf("strafing turned hero %v->%v or camera %v->%v", h1, ps.heading, c1, ps.cam.Pose.HDir)
	}
	// F2 tapped on a tick-less frame.
	f2 := keys()
	f2.KeysPressed[platform.KeyF2] = true
	run(f2, time.Millisecond)
	ticks := ps.Ticks
	run(keys(), 34*time.Millisecond)
	if ps.Ticks == ticks || !ps.rts.Active {
		t.Fatal("F2 pressed between ticks was lost")
	}
	if hw.CursorCaptured() {
		t.Fatal("RTS mode must free the cursor")
	}
}

func wrapDeg(d float32) float32 {
	return float32(math.Mod(float64(d)+540, 360) - 180)
}

// TestPlaySpawnsFromScript: without -pose the hero starts where the mission
// script's init block places her, on a walkable polygon, and can move (T1).
func TestPlaySpawnsFromScript(t *testing.T) {
	t.Parallel()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	for _, c := range []struct {
		mission int
		stage   string
		pos     [2]float32 // stage-local
		heading float32
	}{
		{1, "S1L1", [2]float32{15021, 12684}, 115},
		{2, "S3L1_1", [2]float32{8951, 8697}, 260}, // = autosave slot 135
	} {
		eng, err := Boot(BootOptions{
			ConfigPath: filepath.Join(t.TempDir(), "joa.toml"),
			DataDir:    root, Headless: true, Width: 640, Height: 480,
			Mission: c.mission, Play: true, Scheme: "K",
		})
		if err != nil {
			t.Fatal(err)
		}
		ps := eng.preview.play
		if ps.mp.stage.Node.Name != c.stage || ps.pos[0] != c.pos[0] || ps.pos[1] != c.pos[1] || ps.heading != c.heading {
			t.Fatalf("mission %d: spawn %s %v h%v, want %s %v h%v", c.mission, ps.mp.stage.Node.Name, ps.pos, ps.heading, c.stage, c.pos, c.heading)
		}
		if ps.mp.stage.Nav.FindPolygon(ps.pos[0], ps.pos[1], ps.pos[2], 0) == nil {
			t.Fatalf("mission %d: spawn %v is not on a walkable polygon", c.mission, ps.pos)
		}
		start := ps.pos
		for i := 0; i < 10; i++ {
			ps.feed(keys(platform.KeyUp))
			ps.tick(33)
		}
		if ps.pos == start {
			t.Fatalf("mission %d: hero cannot move from the spawn", c.mission)
		}
		t.Logf("mission %d: spawned on %s at (%.0f, %.0f, %.1f) heading %.0f; ran to (%.0f, %.0f)", c.mission, c.stage, start[0], start[1], start[2], c.heading, ps.pos[0], ps.pos[1])
		eng.Close()
	}
}

// TestPlayRTSGateAndExits covers the i2 RTS availability gate (scenario index
// >= 5 unless allowed), the hero-death exit and the hard reset.
func TestPlayRTSGateAndExits(t *testing.T) {
	t.Parallel()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	eng, err := Boot(BootOptions{
		ConfigPath: filepath.Join(t.TempDir(), "joa.toml"),
		DataDir:    root, Headless: true, Width: 1024, Height: 768,
		Mission: 1, Play: true, Actor: "JOAN_OF_ARC", Scheme: "K",
		Pose: "8200,4950,0,0,25,0,500",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	ps := eng.preview.play
	f2 := keys()
	f2.KeysPressed[platform.KeyF2] = true
	press := func() {
		ps.feed(f2)
		ps.tick(33)
	}
	ps.rtsAllow, ps.scenario = false, 1
	press()
	if ps.rts.Active {
		t.Fatal("F2 must be refused before scenario index 5")
	}
	ps.scenario = 5
	press()
	if !ps.rts.Active {
		t.Fatal("F2 allowed from scenario 5")
	}
	// Hero death leaves RTS.
	u, _ := ps.mp.ents.Units.Get(ps.recno)
	u.HP = 0
	ps.feed(keys())
	ps.tick(33)
	if ps.rts.Active {
		t.Fatal("hero death must leave RTS")
	}
	u.HP = 10
	ps.rts.Active = true
	ps.ResetRTS()
	if ps.rts.Active || ps.cam.Mode != input.CameraFollow {
		t.Fatal("hard reset")
	}
}

// TestEscMenuFreesCursor: the in-game menu (Esc) needs the visible, free
// cursor; closing it re-captures the cursor for FPS mouse look.
func TestEscMenuFreesCursor(t *testing.T) {
	t.Parallel()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	eng, err := Boot(BootOptions{
		ConfigPath: filepath.Join(t.TempDir(), "joa.toml"),
		DataDir:    root, Headless: true, Width: 1024, Height: 768,
		Mission: 1, Play: true, HUD: true, Pose: "8200,4950,0,0,25,0,500",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	hw := eng.Window.(*platform.HeadlessWindow)
	run := func(in platform.InputSnapshot) {
		hw.EnqueueInput(in)
		eng.StepFrame(34 * time.Millisecond)
	}
	for i := 0; i < 3; i++ {
		run(keys())
	}
	if !hw.CursorCaptured() {
		t.Fatal("precondition: cursor captured in action mode")
	}
	esc := keys()
	esc.KeysPressed[platform.KeyEscape] = true
	run(esc)
	run(keys())
	if hw.CursorCaptured() {
		t.Fatal("cursor must be free and visible in the Esc menu")
	}
	eng.preview.hud.pages.Close() // the Resume choice
	for i := 0; i < 3; i++ {
		run(keys())
	}
	if !hw.CursorCaptured() {
		t.Fatal("cursor must be re-captured after the menu closes")
	}
}
