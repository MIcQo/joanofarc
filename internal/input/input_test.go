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
	if in.Forward != 1 || in.TurnDeg != KeyTurnDeg || in.Strafe != 0 {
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
	s.MouseDX = 10
	s.MouseDown[platform.MouseLeft] = true
	fps.Feed(s)
	s2 := snap([]platform.Key{platform.KeyW, platform.KeyD, platform.KeyLeftShift}, nil)
	s2.MouseDX = 2.5
	s2.MouseDown[platform.MouseLeft] = true
	fps.Feed(s2)
	f = fps.Tick()
	in = MoveIntent(&f, SchemeFPS)
	if in.Forward != 1 || in.Strafe != 1 || !in.Walk || in.TurnDeg != -3.125 {
		t.Fatalf("FPS intent = %+v", in)
	}
	if !f.IsPressed(ActLightAttack) || !f.Click {
		t.Fatal("mouse 1 = light attack and a click")
	}
	fps.RoundLook = true
	s3 := snap(nil, nil)
	s3.MouseDX = 7 // 1.75°
	fps.Feed(s3)
	if f = fps.Tick(); f.LookDeg != -1 {
		t.Fatalf("rounded look = %v", f.LookDeg)
	}
	fps.Feed(snap(nil, nil))
	if f = fps.Tick(); f.LookDeg != 0 {
		t.Fatalf("carried look = %v (0.75° left over)", f.LookDeg)
	}
	fps.Feed(s3)
	if f = fps.Tick(); f.LookDeg != -2 {
		t.Fatalf("rounded look with carry = %v", f.LookDeg)
	}
}

func TestCameraModes(t *testing.T) {
	c := NewCamera()
	f := &Frame{}
	c.Update(f, [3]float32{100, 200, 10}, 90, 33)
	if c.Pose.X != 100 || c.Pose.Z != 70 || c.Pose.HDir != 90 || c.Pose.Dist != 260 {
		t.Fatalf("follow snap = %+v", c.Pose)
	}
	// The hero moves; the camera closes 25% of the gap per tick.
	c.Update(f, [3]float32{200, 200, 10}, 90, 33)
	if c.Pose.X != 125 {
		t.Fatalf("lagged x = %v", c.Pose.X)
	}
	// Rotate and zoom keys.
	f.Down[ActRotateCCW] = true
	f.Down[ActZoomIn] = true
	c.Update(f, [3]float32{200, 200, 10}, 90, 33)
	if c.YawOffset != 3 || c.Follow.Dist != 248 {
		t.Fatalf("offset %v dist %v", c.YawOffset, c.Follow.Dist)
	}
	// Centre snaps back behind the hero.
	f = &Frame{}
	f.Pressed[ActCenterCamera] = true
	c.Update(f, [3]float32{200, 200, 10}, 350, 33)
	if c.YawOffset != 0 || c.Pose.HDir != 350 || c.Pose.X != 200 {
		t.Fatalf("centre = %+v", c.Pose)
	}
	// Yaw lag takes the short way across 0°.
	f = &Frame{}
	c.Update(f, [3]float32{200, 200, 10}, 10, 33)
	if math.Abs(float64(c.Pose.HDir-355)) > 1e-4 {
		t.Fatalf("yaw across 0 = %v, want 355", c.Pose.HDir)
	}

	c.SetMode(CameraRTS)
	f = &Frame{}
	f.Down[ActMoveForward] = true
	hd := c.Pose.HDir
	x0 := c.Pose.X
	c.Update(f, [3]float32{}, 0, 33)
	rad := float64(hd) * math.Pi / 180
	if c.Pose.Dist != 1400 || c.Pose.VDir != 55 || math.Abs(float64(c.Pose.X-x0)-40*math.Cos(rad)) > 1e-3 {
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
