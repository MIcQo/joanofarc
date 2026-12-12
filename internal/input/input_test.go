package input

import (
	"math"
	"os"
	"testing"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
)

// sampleDefaultK mirrors a few shipped DEFAULTK rows.
var sampleDefaultK = []resources.DefaultKeyRow{
	{KeyAction: "Movement Keys"},
	{KeyAction: "Center camera on main character", JKey: "0", JJoypad: "A"},
	{KeyAction: "Center camera on main character", KKey: "2A"},
	{KeyAction: "Move forward", KKey: "C8", FPSKey: "11", FPSMouse: "0"},
	{KeyAction: "Move back", KKey: "D0", FPSKey: "1F", FPSMouse: "0"},
	{KeyAction: "Strafe Left", FPSKey: "1E", FPSMouse: "0"},
	{KeyAction: "Strafe Right", FPSKey: "20", FPSMouse: "0"},
	{KeyAction: "Turn left", KKey: "CB"},
	{KeyAction: "Turn right", KKey: "CD"},
	{KeyAction: "Walk", FPSKey: "2A", FPSMouse: "0"},
	{KeyAction: "Light attack", KKey: "10", JKey: "0", JJoypad: "4", FPSKey: "0", FPSMouse: "1"},
	{KeyAction: "Heavy attack", KKey: "11", JKey: "0", JJoypad: "3", FPSKey: "0", FPSMouse: "2"},
	{KeyAction: "Action/RTS mode toggle", KKey: "3C", JKey: "3C", JJoypad: "0", FPSKey: "3C", FPSMouse: "0"},
	{KeyAction: "Command the Bastard of Orléans", KKey: "6", JKey: "6", JJoypad: "0", FPSKey: "6", FPSMouse: "0"},
	{KeyAction: "Zoom camera in", KKey: "4E"},
	{KeyAction: "Rotate Camera Clockwise", KKey: "33"},
	{KeyAction: "Mystery", KKey: "44"},
}

func TestDefaultKBindings(t *testing.T) {
	b, unknown := FromDefaultK(sampleDefaultK)
	if len(unknown) != 1 || unknown[0] != "Mystery" {
		t.Fatalf("unknown rows = %v", unknown)
	}
	if got := b.Get(SchemeK, ActMoveForward); len(got) != 1 || got[0] != (Binding{DeviceKeyboard, 0xC8}) {
		t.Fatalf("K forward = %v", got)
	}
	if got := b.Get(SchemeFPS, ActLightAttack); len(got) != 1 || got[0] != (Binding{DeviceMouse, 1}) {
		t.Fatalf("FPS light attack = %v (FPS_KEY 0 is no key)", got)
	}
	if got := b.Get(SchemeJ, ActLightAttack); len(got) != 1 || got[0] != (Binding{DeviceJoypad, 4}) {
		t.Fatalf("J light attack = %v", got)
	}
	if got := b.Get(SchemeJ, ActCenterCamera); len(got) != 1 || got[0] != (Binding{DeviceJoypad, 10}) {
		t.Fatalf("J centre = %v (button A hex)", got)
	}
	if got := b.Get(SchemeK, ActHero5); len(got) != 1 || got[0].Code != 6 {
		t.Fatalf("Orléans hotkey = %v", got)
	}
	if a, ok := b.ActionFor(SchemeK, Binding{DeviceKeyboard, 0x2A}); !ok || a != ActCenterCamera {
		t.Fatalf("Shift in K = %v", a)
	}

	// Remap: Q (light attack) → Z; then give Z to heavy attack: light loses it.
	z := Binding{DeviceKeyboard, 0x2C}
	if d := b.Set(SchemeK, ActLightAttack, z); d != ActNone {
		t.Fatalf("displaced %v", d)
	}
	if d := b.Set(SchemeK, ActHeavyAttack, z); d != ActLightAttack {
		t.Fatalf("displaced %v, want LIGHT_ATTACK", d)
	}
	if len(b.Get(SchemeK, ActLightAttack)) != 0 || len(b.Get(SchemeK, ActHeavyAttack)) != 1 {
		t.Fatalf("after remap: light %v heavy %v", b.Get(SchemeK, ActLightAttack), b.Get(SchemeK, ActHeavyAttack))
	}
	// Setting a keyboard key keeps the joypad button of the same action.
	b.Set(SchemeJ, ActLightAttack, Binding{DeviceKeyboard, 0x10})
	if len(b.Get(SchemeJ, ActLightAttack)) != 2 {
		t.Fatalf("J light = %v", b.Get(SchemeJ, ActLightAttack))
	}
	ov := b.Overrides()
	want := []string{"J.LIGHT_ATTACK=pad:4,key:10", "K.HEAVY_ATTACK=key:2C", "K.LIGHT_ATTACK="}
	if len(ov) != len(want) {
		t.Fatalf("overrides = %v", ov)
	}
	for i := range want {
		if ov[i] != want[i] {
			t.Fatalf("overrides = %v, want %v", ov, want)
		}
	}
	fresh, _ := FromDefaultK(sampleDefaultK)
	if err := fresh.ApplyOverrides(ov); err != nil {
		t.Fatal(err)
	}
	if got := fresh.Overrides(); len(got) != 3 || got[1] != want[1] {
		t.Fatalf("round trip = %v", got)
	}
	if err := fresh.ApplyOverrides([]string{"X.JUMP=key:39"}); err == nil {
		t.Fatal("bad scheme accepted")
	}
	b.Reset()
	if len(b.Overrides()) != 0 {
		t.Fatal("reset left overrides")
	}
	if a, ok := ActionByName("rotate_ccw"); !ok || a != ActRotateCCW || a.String() != "ROTATE_CCW" {
		t.Fatal("action names")
	}
}

func snap(down []platform.Key, pressed []platform.Key) platform.InputSnapshot {
	s := platform.InputSnapshot{KeysDown: map[platform.Key]bool{}, KeysPressed: map[platform.Key]bool{}, MouseDown: map[platform.MouseButton]bool{}}
	for _, k := range down {
		s.KeysDown[k] = true
	}
	for _, k := range pressed {
		s.KeysPressed[k] = true
		s.KeysDown[k] = true
	}
	return s
}

func TestSamplerFramesAndIntent(t *testing.T) {
	b, _ := FromDefaultK(sampleDefaultK)
	sp := NewSampler(b, SchemeK)
	sp.Feed(snap(nil, []platform.Key{platform.KeyUp, platform.KeyLeft}))
	f := sp.Tick()
	if !f.IsDown(ActMoveForward) || !f.IsPressed(ActMoveForward) || !f.IsDown(ActTurnLeft) {
		t.Fatalf("frame 1: %+v", f.Down)
	}
	in := MoveIntent(&f, SchemeK)
	// K: Up+Left is a camera-relative run at a = 135 with camera drift, no turn.
	if in.Forward != 1 || in.TurnDeg != 0 || in.Strafe != 0 || in.MoveAngle != 135 || !in.FaceCamera || !in.Drift {
		t.Fatalf("intent = %+v", in)
	}
	// A tap released before the tick still counts as pressed, not held.
	release := snap(nil, nil)
	release.KeysDown[platform.KeyUp] = false
	release.KeysDown[platform.KeyLeft] = false
	sp.Feed(snap(nil, []platform.Key{platform.KeyF2}))
	r2 := snap(nil, nil)
	r2.KeysDown[platform.KeyF2] = false
	sp.Feed(r2)
	sp.Feed(release)
	f = sp.Tick()
	if !f.IsPressed(ActRTSToggle) || f.IsDown(ActMoveForward) {
		t.Fatalf("frame 2: pressed RTS %v, forward %v", f.IsPressed(ActRTSToggle), f.IsDown(ActMoveForward))
	}
	f = sp.Tick()
	if f.IsPressed(ActRTSToggle) {
		t.Fatal("pressed must last one tick")
	}

	// FPS: WASD, mouse look, mouse attacks.
	fps := NewSampler(b, SchemeFPS)
	s := snap([]platform.Key{platform.KeyW, platform.KeyD, platform.KeyLeftShift}, nil)
	s.MouseDX = 10 // 1.8 deg at the default Sens 0 (k 0.18)
	s.MouseDown[platform.MouseLeft] = true
	fps.Feed(s)
	s2 := snap([]platform.Key{platform.KeyW, platform.KeyD, platform.KeyLeftShift}, nil)
	s2.MouseDX = 10
	s2.MouseDown[platform.MouseLeft] = true
	fps.Feed(s2)
	f = fps.Tick()
	in = MoveIntent(&f, SchemeFPS)
	// W+D is a strafe task (forward-right): no heading change, no walk, no drift;
	// the mouse still turns: each poll truncates (10*0.18 = 1.8 -> -1), two polls -> -2.
	if in.Forward != 1 || in.Strafe != 1 || in.Walk || in.TurnDeg != -2 || in.FaceCamera || in.Drift {
		t.Fatalf("FPS intent = %+v", in)
	}
	if !f.IsPressed(ActLightAttack) || !f.Click {
		t.Fatal("mouse 1 = light attack and a click")
	}
	// Whole degrees per poll, remainder discarded (0x431790): 1.8 -> -1, then 0.
	s3 := snap(nil, nil)
	s3.MouseDX = 10
	fps.Feed(s3)
	if f = fps.Tick(); f.LookDeg != -1 {
		t.Fatalf("truncated look = %v", f.LookDeg)
	}
	fps.Feed(snap(nil, nil))
	if f = fps.Tick(); f.LookDeg != 0 {
		t.Fatalf("no poll, no look, got %v", f.LookDeg)
	}
}

func TestCameraModes(t *testing.T) {
	c := NewCamera()
	f := &Frame{}
	c.Update(f, [3]float32{100, 200, 10}, 90, 33)
	if c.Pose.X != 100 || c.Pose.Z != 60 || c.Pose.HDir != 90 || c.Pose.Dist != 187.5 || c.Pose.VDir != 11 {
		t.Fatalf("follow snap = %+v", c.Pose)
	}
	// No lag: the pivot snaps to the hero every frame.
	c.Update(f, [3]float32{200, 200, 10}, 90, 33)
	if c.Pose.X != 200 {
		t.Fatalf("x = %v", c.Pose.X)
	}
	// Zoom = dt*0.6; the rotate keys are not read in action mode.
	f.Down[ActRotateCCW] = true
	f.Down[ActZoomIn] = true
	c.Update(f, [3]float32{200, 200, 10}, 90, 33)
	if c.YawOffset != 0 || math.Abs(float64(c.Follow.Dist-(187.5-33*0.6))) > 1e-4 {
		t.Fatalf("offset %v dist %v", c.YawOffset, c.Follow.Dist)
	}
	// Centre snaps back behind the hero.
	f = &Frame{}
	f.Pressed[ActCenterCamera] = true
	c.Update(f, [3]float32{200, 200, 10}, 350, 33)
	if c.YawOffset != 0 || c.Pose.HDir != 350 || c.Pose.X != 200 {
		t.Fatalf("centre = %+v", c.Pose)
	}

	c.SetMode(CameraRTS)
	f = &Frame{}
	f.Down[ActMoveForward] = true
	hd := c.Pose.HDir
	x0 := c.Pose.X
	c.Update(f, [3]float32{}, 0, 33)
	rad := float64(hd) * math.Pi / 180
	if c.Pose.Dist != 700 || c.Pose.VDir != 45 || math.Abs(float64(c.Pose.X-x0)-0.5*33*math.Cos(rad)) > 1e-3 {
		t.Fatalf("RTS pan = %+v", c.Pose)
	}
	c.SetMode(CameraFollow)
	if c.Pose.Dist != c.Follow.Dist {
		t.Fatal("back to follow distance")
	}
}

func s2l1Track() resources.CameraTrack {
	return resources.CameraTrack{TrackName: "t", Keyframes: []resources.CameraKeyframe{
		{FrameTimeMS: 0, X: 0, HDir: 300, CamDist: 200},
		{FrameTimeMS: 1000, X: 100, HDir: 420, VDir: 10, CamDist: 200},
		{FrameTimeMS: 3000, X: 100, HDir: 532, CamDist: 300},
	}}
}

func TestTrackPlayback(t *testing.T) {
	tp := NewTrackPlayer(s2l1Track())
	if p := tp.PoseAt(0); p.HDir != 300 || p.X != 0 {
		t.Fatalf("t=0 %+v", p)
	}
	// Linear on the raw unwrapped heading: 300 → 420 passes 360, not back through 240.
	if p := tp.PoseAt(500); p.HDir != 360 || p.X != 50 || p.VDir != 5 {
		t.Fatalf("t=500 %+v", p)
	}
	// Position is the 0x4279B0 Hermite with Catmull-Rom tangents (m0 = 50,
	// m1 = 50 here): x(250) = 50*h10 + 50*h11 + 100*h01 = 20.3125, not the
	// linear 25; the angles stay linear (HDir 330).
	if p := tp.PoseAt(250); p.X != 20.3125 || p.HDir != 330 {
		t.Fatalf("t=250 %+v (Hermite x 20.3125)", p)
	}
	if m := TrackTangents(s2l1Track()); m[0][0] != 50 || m[1][0] != 50 || m[2][0] != 0 {
		t.Fatalf("tangents %v", m)
	}
	if p := tp.PoseAt(2000); p.HDir != 476 || p.Dist != 250 {
		t.Fatalf("t=2000 %+v", p)
	}
	if p := tp.PoseAt(5000); p.HDir != 532 {
		t.Fatalf("clamped end %+v", p)
	}
	c := NewCamera()
	c.PlayTrack(tp)
	f := &Frame{}
	for i := 0; i < 30; i++ {
		c.Update(f, [3]float32{}, 0, 33)
	}
	if c.Mode != CameraTrack || tp.TimeMs != 990 || tp.Done() {
		t.Fatalf("track clock %v", tp.TimeMs)
	}
}

// TestShippedTrackReproducesKeys: S2L1.cm's joan_cut_scene_1 played through
// the TrackPlayer gives each keyframe exactly at its frame time (doc 08 M3
// acceptance), and the bindings build from the shipped DEFAULTK (T1).
func TestShippedTrackAndBindings(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	tracks, err := resources.LoadCM(fsys, "map/scenario2/S2L1.cm")
	if err != nil || len(tracks) == 0 {
		t.Fatalf("S2L1.cm: %v (%d tracks)", err, len(tracks))
	}
	tr := tracks[0]
	tp := NewTrackPlayer(tr)
	for i, k := range tr.Keyframes {
		p := tp.PoseAt(float64(k.FrameTimeMS))
		want := Pose{X: k.X, Y: k.Y, Z: k.Z, HDir: k.HDir, VDir: k.VDir, Roll: k.RotA, Dist: k.CamDist}
		if p != want {
			t.Fatalf("key %d at %.0f ms: %+v, want %+v", i, k.FrameTimeMS, p, want)
		}
	}
	t.Logf("%s: %d keys over %.0f ms reproduced exactly", tr.TrackName, len(tr.Keyframes), tp.Duration())

	std, err := resources.LoadSTDSet(fsys)
	if err != nil {
		t.Fatal(err)
	}
	b, unknown := FromDefaultK(std.DefaultK)
	if len(unknown) != 0 {
		t.Fatalf("DEFAULTK rows without an action: %v", unknown)
	}
	bound := 0
	for s := SchemeK; s < schemeCount; s++ {
		for a := Action(1); a < actionCount; a++ {
			bound += len(b.Get(s, a))
		}
	}
	for _, chk := range []struct {
		s Scheme
		a Action
		b Binding
	}{
		{SchemeK, ActLightAttack, Binding{DeviceKeyboard, int(DIKQ)}},
		{SchemeK, ActTurnLeft, Binding{DeviceKeyboard, int(DIKLeft)}},
		{SchemeFPS, ActStrafeLeft, Binding{DeviceKeyboard, int(DIKA)}},
		{SchemeFPS, ActHeavyAttack, Binding{DeviceMouse, 2}},
		{SchemeK, ActRTSToggle, Binding{DeviceKeyboard, int(DIKF2)}},
		{SchemeK, ActZoomIn, Binding{DeviceKeyboard, int(DIKNumPlus)}},
		{SchemeK, ActHero5, Binding{DeviceKeyboard, 0x06}},
	} {
		if a, ok := b.ActionFor(chk.s, chk.b); !ok || a != chk.a {
			t.Errorf("%s %v → %v, want %v", chk.s, chk.b, a, chk.a)
		}
	}
	names := NewKeyNames(std.KeyDesc)
	if names.Len() != 115 || names.Name(DeviceKeyboard, 0x33) != "," || names.Name(DeviceMouse, 1) != "Left mouse button" {
		t.Fatalf("KEYDESC names: %d, %q", names.Len(), names.Name(DeviceKeyboard, 0x33))
	}
	// Every scancode KEYDESC names has a platform key, except the extra
	// Enter/Control/Alt variants and "Not Available".
	missing := 0
	for _, r := range std.KeyDesc {
		if r.Device != "0" {
			continue
		}
		var code int
		for _, c := range r.Event {
			code = code*16 + hexVal(c)
		}
		if _, ok := KeyOf(Scancode(code)); !ok {
			missing++
		}
	}
	t.Logf("DEFAULTK: %d bindings over 3 schemes; KEYDESC: %d names, %d keyboard events without a platform key", bound, names.Len(), missing)
	if missing > 3 {
		t.Errorf("%d KEYDESC keyboard events lack a platform key", missing)
	}
}

func hexVal(c rune) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	}
	return 0
}

func TestFollowConstantsPinned(t *testing.T) {
	d := DefaultFollowTuning()
	if d.Dist != 187.5 || d.MinDist != 80 || d.MaxDist != 350 || d.Pitch != 11 || d.MountedPitch != 15 ||
		d.PivotHeight != 50 || d.ZoomPerMs != 0.6 || d.Lag != 1 {
		t.Fatalf("tuning = %+v", d)
	}
	if math.Abs(float64(FollowStrafeYawPerMs)-math.Pi/180/500) > 1e-9 {
		t.Fatal("strafe drift constant")
	}
}

func TestFollowMountedZoomSnapAndRamp(t *testing.T) {
	c := NewCamera()
	c.Mounted = true
	f := &Frame{}
	f.Down[ActZoomOut] = true
	c.Update(f, [3]float32{}, 0, 1000)
	if c.Follow.Dist != 350 || c.Pose.VDir != 15 {
		t.Fatalf("snap/mounted = %v %v", c.Follow.Dist, c.Pose.VDir)
	}
	f = &Frame{}
	f.Down[ActZoomIn] = true
	c.Update(f, [3]float32{}, 0, 1000)
	if c.Follow.Dist != 80 {
		t.Fatalf("zoom-in snap = %v", c.Follow.Dist)
	}
	// Wheel direction zooms (magnitude ignored); the out key wins over wheel-in.
	c = NewCamera()
	c.Update(&Frame{Zoom: 5}, [3]float32{}, 0, 10)
	if math.Abs(float64(c.Follow.Dist-(187.5-6))) > 1e-4 {
		t.Fatalf("wheel zoom = %v", c.Follow.Dist)
	}
	f = &Frame{Zoom: 1}
	f.Down[ActZoomOut] = true
	c.Update(f, [3]float32{}, 0, 10)
	if math.Abs(float64(c.Follow.Dist-187.5)) > 1e-4 {
		t.Fatalf("zoom-out override = %v", c.Follow.Dist)
	}
}

func TestFollowStrafeDriftAndCollision(t *testing.T) {
	c := NewCamera()
	c.StrafeDrift = true // K/J only; the engine leaves it off in FPS
	f := &Frame{}
	c.MoveAngle = 90 // forward: delta 0
	c.Update(f, [3]float32{}, 0, 33)
	if c.YawOffset != 0 {
		t.Fatalf("forward drift = %v", c.YawOffset)
	}
	c.MoveAngle = 180 // left: delta 90
	c.Update(f, [3]float32{}, 0, 100)
	want := 90 * 3.4906585e-5 * 100 * 180 / math.Pi
	if math.Abs(float64(c.YawOffset)-want) > 1e-3 {
		t.Fatalf("strafe drift = %v want %v", c.YawOffset, want)
	}
	var gotLen float32
	c.Collide = func(_, _ [3]float32, l float32) (float32, bool) { gotLen = l; return 0.5, true }
	c.Update(&Frame{}, [3]float32{}, 0, 33)
	if gotLen != 192.5 || c.Pose.Dist != 93.75 {
		t.Fatalf("collision len %v dist %v", gotLen, c.Pose.Dist)
	}
}

func TestMouseLookFormula(t *testing.T) {
	b, _ := FromDefaultK(sampleDefaultK)
	sp := NewSampler(b, SchemeFPS)
	sp.Sens = 0
	if math.Abs(sp.LookScale()-0.18) > 1e-9 {
		t.Fatalf("k = %v", sp.LookScale())
	}
	sp.Sens = 1
	if math.Abs(sp.LookScale()-0.32) > 1e-9 {
		t.Fatalf("k(sens 1) = %v", sp.LookScale())
	}
	sp.Sens, sp.Scoped, sp.StateClamp = 0, true, true
	in := snap(nil, nil)
	in.MouseDX, in.MouseDY = 1000, -200
	sp.Feed(in)
	f := sp.Tick()
	if f.LookDeg != -45 || f.LookPitchDeg != -72 { // 0.36*-200 = -72
		t.Fatalf("look %v pitch %v", f.LookDeg, f.LookPitchDeg)
	}
	c := NewCamera()
	c.Update(&Frame{LookPitchDeg: -72}, [3]float32{}, 0, 33)
	if c.Pose.VDir != -20 {
		t.Fatalf("pitch clamp = %v", c.Pose.VDir)
	}
	c.Update(&Frame{LookPitchDeg: 500}, [3]float32{}, 0, 33)
	if c.Pose.VDir != 35 {
		t.Fatalf("pitch clamp hi = %v", c.Pose.VDir)
	}
}

// Regression: A/D (strafe) must not turn the camera, and slow mouse motion
// must still turn the hero when the fractional look is on (RoundLook=false);
// the original-faithful default drops sub-degree polls.
func TestStrafeDoesNotSpinCameraAndSlowMouseTurns(t *testing.T) {
	c := NewCamera()
	f := &Frame{}
	f.Down[ActStrafeRight] = true
	for i := 0; i < 30; i++ {
		c.Update(f, [3]float32{}, 0, 34)
	}
	if c.YawOffset != 0 {
		t.Fatalf("strafing spun the camera by %v", c.YawOffset)
	}
	b, _ := FromDefaultK(sampleDefaultK)
	sp := NewSampler(b, SchemeFPS)
	sp.RoundLook = false
	var total float32
	for i := 0; i < 30; i++ {
		in := snap(nil, nil)
		in.MouseDX = 3
		sp.Feed(in)
		fr := sp.Tick()
		total += fr.LookDeg
	}
	if total > -15 || total < -17 { // 90 px * 0.18 = 16.2 deg clockwise, carried
		t.Fatalf("slow mouse turned %v deg, want about -16", total)
	}
}

func TestScreenAngleAndCamHeading(t *testing.T) {
	cases := []struct {
		f, b, l, r bool
		a          float32
	}{
		{true, false, true, false, 135}, {true, false, false, true, 45}, {true, false, false, false, 90},
		{false, true, true, false, 225}, {false, true, false, true, 315}, {false, false, true, false, 180},
		{false, false, false, true, 360}, {false, true, false, false, 270}, {false, false, false, false, -1},
		{false, false, true, true, -1}, {true, false, true, true, 90},
	}
	for _, c := range cases {
		if got := ScreenAngle(c.f, c.b, c.l, c.r); got != c.a {
			t.Errorf("ScreenAngle%v = %v want %v", c, got, c.a)
		}
	}
	// 0x42FE30: trunc(cam + a - 90) mod 360, integer degrees.
	for _, c := range []struct{ cam, a, want float32 }{
		{33.7, 90, 33}, {33.7, 180, 123}, {33.7, 360, 303}, {33.7, 270, 213},
		{-10.5, 90, 349}, {725.2, 90, 5}, {0, 45, 315},
	} {
		if got := CamHeadingFor(c.cam, c.a); got != c.want {
			t.Errorf("CamHeadingFor(%v,%v) = %v want %v", c.cam, c.a, got, c.want)
		}
	}
	if h := MouseTurnHeading(10, -15); h != 355 {
		t.Errorf("wrap = %v", h)
	}
	if h := MouseTurnHeading(10.9, -3); h != 7 {
		t.Errorf("trunc = %v", h)
	}
}

// Regression (h1 §2.1): in FPS A/D/S and diagonals never turn the hero or the
// camera (strafe tasks only); W alone faces the camera; the mouse turns the
// hero (the camera follows it by the same amount, so the yaw offset is kept).
func TestFPSStrafeNeverTurnsAndMouseTurns(t *testing.T) {
	check := func(name string, down ...Action) Intent {
		f := Frame{}
		for _, a := range down {
			f.Down[a] = true
		}
		in := MoveIntent(&f, SchemeFPS)
		if in.FaceCamera || in.Drift || in.TurnDeg != 0 {
			t.Errorf("%s: heading/camera touched: %+v", name, in)
		}
		return in
	}
	if in := check("A", ActStrafeLeft); in.Strafe != -1 || in.Forward != 0 {
		t.Errorf("A = %+v", in)
	}
	if in := check("D", ActStrafeRight); in.Strafe != 1 || in.Forward != 0 {
		t.Errorf("D = %+v", in)
	}
	if in := check("S", ActMoveBack); in.Forward != -1 || in.Strafe != 0 {
		t.Errorf("S = %+v", in)
	}
	if in := check("S+W", ActMoveBack, ActMoveForward); in.Forward != -1 {
		t.Errorf("S+W = %+v", in)
	}
	if in := check("W+A", ActMoveForward, ActStrafeLeft); in.Forward != 1 || in.Strafe != -1 || in.Walk {
		t.Errorf("W+A = %+v", in)
	}
	if in := check("S+D", ActMoveBack, ActStrafeRight); in.Forward != -1 || in.Strafe != 1 {
		t.Errorf("S+D = %+v", in)
	}
	if in := check("A+D", ActStrafeLeft, ActStrafeRight); in.Forward != 0 || in.Strafe != 0 {
		t.Errorf("A+D = %+v", in)
	}
	f := Frame{LookDeg: -4}
	f.Down[ActMoveForward], f.Down[ActWalk] = true, true
	in := MoveIntent(&f, SchemeFPS)
	if !in.FaceCamera || in.MoveAngle != 90 || !in.Walk || in.Drift || in.TurnDeg != -4 {
		t.Errorf("W+Shift+mouse = %+v", in)
	}
	// A+D swallows the mouse look (the controller returns before FUN_00431790).
	f = Frame{LookDeg: -4}
	f.Down[ActStrafeLeft], f.Down[ActStrafeRight] = true, true
	if in := MoveIntent(&f, SchemeFPS); in.TurnDeg != 0 {
		t.Errorf("A+D look = %+v", in)
	}
	// The camera does not move while strafing (no drift unless asked for).
	c := NewCamera()
	for i := 0; i < 30; i++ {
		c.Update(&Frame{}, [3]float32{}, 0, 34)
	}
	if c.YawOffset != 0 {
		t.Fatalf("camera spun by %v", c.YawOffset)
	}
	// K: Shift+arrow is a strafe task without heading change or drift.
	f = Frame{}
	f.Down[ActCenterCamera], f.Down[ActTurnLeft] = true, true
	if in := MoveIntent(&f, SchemeK); in.Strafe != -1 || in.FaceCamera || in.Drift {
		t.Errorf("K shift+left = %+v", in)
	}
}
