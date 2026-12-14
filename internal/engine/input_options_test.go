package engine

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"joanofarc/internal/input"
	"joanofarc/internal/platform"
	"joanofarc/internal/savecompat"
	"joanofarc/internal/ui"
)

// CONFIG +0x6B maps 0 -> K, 1 -> J, 3 -> FPS (0x73CA80); the save keeps the
// same numbers.
func TestSchemeFromConfigMapping(t *testing.T) {
	for raw, want := range map[int32]input.Scheme{0: input.SchemeK, 1: input.SchemeJ, 3: input.SchemeFPS} {
		s, ok := schemeFromConfig(raw)
		if !ok || s != want || configSchemeNumber(s) != raw {
			t.Fatalf("%d -> %v %v", raw, s, ok)
		}
	}
	if s, ok := schemeFromConfig(2); ok || s != input.SchemeFPS {
		t.Fatal("2 is not written by the options page")
	}
}

func inputTestSession(t *testing.T, s input.Scheme) (*playSession, *configStore) {
	t.Helper()
	cb, _, _ := synthetic(t)
	ps := cb.ps
	ps.cb = cb
	ps.bindings = &input.Bindings{}
	ps.sampler = input.NewSampler(ps.bindings, s)
	ps.sampler.RoundLook = false
	ps.cam = input.NewCamera()
	ps.scheme = s
	cfg := savecompat.DefaultConfig(0)
	ps.inputCfg = cfg
	return ps, &configStore{c: cfg}
}

// The options apply copies sens (+0x6F) and invert (+0x73) and switches the
// scheme (+0x6B) unless the command line forced one; J without a joystick
// falls back to K on the first poll and writes 0 back.
func TestApplyInputOptions(t *testing.T) {
	ps, st := inputTestSession(t, input.SchemeFPS)
	ps.schemeFromCfg = true
	st.Set("MouseSensitivity", 0.5)
	st.Set("InvertMouse", 1)
	st.Set("InputMethod", 0)
	ps.applyInputOptions(ps.inputCfg)
	if ps.sampler.Sens != 0.5 || !ps.sampler.InvertPitch {
		t.Fatalf("sens %v invert %v", ps.sampler.Sens, ps.sampler.InvertPitch)
	}
	if ps.scheme != input.SchemeK || ps.sampler.Scheme != input.SchemeK || !ps.cam.ForcePitch || !ps.cam.ShiftCentre {
		t.Fatalf("scheme %v", ps.scheme)
	}
	st.Set("InputMethod", 1)
	ps.applyInputOptions(ps.inputCfg)
	if ps.scheme != input.SchemeJ || !ps.padCheck {
		t.Fatal("J pending the joystick test")
	}
	ps.feed(platform.InputSnapshot{})
	if ps.scheme != input.SchemeK || ps.sampler.Scheme != input.SchemeK || ps.inputCfg.InputMethod() != 0 || ps.padCheck {
		t.Fatalf("no joystick: K, CONFIG 0 (got %v, %d)", ps.scheme, ps.inputCfg.InputMethod())
	}
	st.Set("InputMethod", 1)
	ps.applyInputOptions(ps.inputCfg)
	ps.feed(platform.InputSnapshot{Pad: platform.PadState{Present: true}})
	if ps.scheme != input.SchemeJ {
		t.Fatal("joystick present: J stays")
	}
	// A forced scheme (-scheme / joa.toml) ignores +0x6B; the look options apply.
	ps.schemeFromCfg = false
	st.Set("InputMethod", 3)
	st.Set("MouseSensitivity", -1)
	ps.applyInputOptions(ps.inputCfg)
	if ps.scheme != input.SchemeJ || ps.sampler.Sens != -1 {
		t.Fatal("forced scheme kept, sens applied")
	}
}

// Sampler.Scoped is the controller's ctl+0xC4, not the mount link: a link
// alone (set_unit_ride_horse, 0x655930) leaves the on-foot look running, and
// with ctl+0xC4 set the FPS tick drops the on-foot look 0x431790 (its only
// call 0x43118D is on the ctl+0xC4 == 0 side) and the mouse turns only the
// camera (0x43F000), never the hero.
func TestMountedLookScaleAndCamera(t *testing.T) {
	ps, _ := inputTestSession(t, input.SchemeFPS)
	look := func() float32 {
		ps.feed(platform.InputSnapshot{MouseDX: 10})
		f := ps.sampler.Tick()
		return f.LookDeg
	}
	foot := look()
	hr, _ := ps.mp.ents.Units.Get(ps.recno)
	binary.LittleEndian.PutUint16(hr.Raw[unitOffMount:], 9)
	if linked := look(); ps.sampler.Scoped || linked != foot || foot == 0 {
		t.Fatalf("link only: scoped %v look %v, want the on-foot %v", ps.sampler.Scoped, linked, foot)
	}
	ps.setCtlMounted(true)
	ps.feed(platform.InputSnapshot{MouseDX: 40})
	if !ps.sampler.Scoped {
		t.Fatal("ctl+0xC4 set: Scoped")
	}
	f := ps.sampler.Tick()
	h0, off0 := ps.heading, ps.cam.YawOffset
	in := ps.mountedFPS(&f, 33)
	if f.LookDeg != 0 || f.LookPitchDeg != 0 || in.TurnDeg != 0 || in.FaceCamera {
		t.Fatalf("mounted FPS keeps the on-foot look: %+v %+v", f.LookDeg, in)
	}
	// 0x43F000 at sens 0: k = 0.9*0.005*33 = 0.1485, yaw = ftol(40*k) = 5.
	if ps.heading != h0 || wrap180(ps.cam.YawOffset-off0) != -5 {
		t.Fatalf("heading %v -> %v, camera offset %v -> %v", h0, ps.heading, off0, ps.cam.YawOffset)
	}
	ps.setCtlMounted(false)
	binary.LittleEndian.PutUint16(hr.Raw[unitOffMount:], 0)
	if look() != foot || ps.sampler.Scoped {
		t.Fatal("dismounted: on-foot look")
	}
}

// The live tick sets Camera.Mounted from the hero's mount link (0x430190 in
// 0x563A20) and Sampler.Scoped from ctl+0xC4 only.
func TestCameraMountedFromRideState(t *testing.T) {
	t.Parallel()
	ps := bootPlayTest(t, BootOptions{FixedTick: true, NoMissionScript: true})
	hr, _ := ps.mp.ents.Units.Get(ps.recno)
	old := binary.LittleEndian.Uint16(hr.Raw[unitOffMount:])
	binary.LittleEndian.PutUint16(hr.Raw[unitOffMount:], 0)
	ps.tick(33)
	if ps.cam.Mounted || ps.ctlMounted {
		t.Fatal("on foot")
	}
	binary.LittleEndian.PutUint16(hr.Raw[unitOffMount:], uint16(ps.recno)+1)
	ps.feed(platform.InputSnapshot{})
	ps.tick(33)
	if ps.sampler.Scoped || !ps.cam.Mounted || ps.cam.Follow.MountedPitch == ps.cam.Follow.Pitch {
		t.Fatal("link without ctl+0xC4: the 15 deg follow pitch, not Scoped")
	}
	ps.setCtlMounted(true)
	ps.feed(platform.InputSnapshot{})
	ps.tick(33)
	if !ps.sampler.Scoped || !ps.cam.Mounted {
		t.Fatal("ctl+0xC4 and the link: Scoped and the mounted pitch")
	}
	ps.setCtlMounted(false)
	binary.LittleEndian.PutUint16(hr.Raw[unitOffMount:], old)
}

// newPlay takes the scheme, sens and invert from CONFIG.DAT when neither
// -scheme nor joa.toml names a scheme; the in-mission options page applies a
// change live when it closes (persistConfig).
func TestInputOptionsFromConfigDat(t *testing.T) {
	t.Parallel()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	dir := t.TempDir()
	save := filepath.Join(dir, "save")
	if err := os.MkdirAll(save, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := savecompat.DefaultConfig(0)
	st := &configStore{c: cfg}
	st.Set("InputMethod", 0)
	st.Set("MouseSensitivity", 0.3)
	st.Set("InvertMouse", 1)
	if err := os.WriteFile(filepath.Join(save, "CONFIG.DAT"), cfg.Marshal(), 0o644); err != nil {
		t.Fatal(err)
	}
	toml := filepath.Join(dir, "joa.toml")
	if err := os.WriteFile(toml, []byte("[paths]\nsave_dir = \""+save+"\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	eng, err := Boot(BootOptions{
		ConfigPath: toml, DataDir: root, Headless: true, Width: 1024, Height: 768,
		Mission: 1, Play: true, HUD: true, NoAI: true, Pose: "8200,4950,0,0,25,0,500",
		SimSeed: 1, CosmeticSeed: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.Close)
	win := eng.Window.(*platform.HeadlessWindow)
	frames(eng, win, 2, 33*time.Millisecond)
	ps, h := eng.preview.play, eng.preview.hud
	if ps == nil || h == nil {
		t.Fatal("no session")
	}
	if ps.scheme != input.SchemeK || ps.sampler.Scheme != input.SchemeK || !ps.cam.ForcePitch {
		t.Fatalf("scheme %v from CONFIG +0x6B = 0", ps.scheme)
	}
	if math.Abs(float64(ps.sampler.Sens)-0.3) > 1e-6 || !ps.sampler.InvertPitch {
		t.Fatalf("sens %v invert %v", ps.sampler.Sens, ps.sampler.InvertPitch)
	}
	h.config()
	h.sc.store.Set("InputMethod", 3)
	h.sc.store.Set("MouseSensitivity", -0.4)
	h.sc.store.Set("InvertMouse", 0)
	h.persistConfig()
	if ps.scheme != input.SchemeFPS || ps.cam.ForcePitch || math.Abs(float64(ps.sampler.Sens)+0.4) > 1e-6 || ps.sampler.InvertPitch {
		t.Fatalf("live apply: scheme %v sens %v", ps.scheme, ps.sampler.Sens)
	}
}

// The page hotkeys follow the session's bindings: a remapped SAVE GAME MENU
// opens the save page from its new key and F7 no longer does; in the J
// scheme JOYPAD7 opens the character card (DEFAULTK has no J key for it).
func TestPageHotkeysThroughActions(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	h, ps := eng.preview.hud, eng.preview.play
	k, _ := input.ScancodeOf(platform.KeyK)
	ps.bindings.Set(ps.scheme, input.ActSaveMenu, input.Binding{Device: input.DeviceKeyboard, Code: int(k)})
	pressKey(eng, win, platform.KeyF7)
	frames(eng, win, 2, 33*time.Millisecond)
	if h.pages.Current != ui.PageNone {
		t.Fatalf("F7 unbound: page %v", h.pages.Current)
	}
	pressKey(eng, win, platform.KeyK)
	frames(eng, win, 2, 33*time.Millisecond)
	if h.pages.Current != ui.PageSave {
		t.Fatalf("remapped key: page %v", h.pages.Current)
	}
	pressKey(eng, win, platform.KeyK) // the key toggles its page shut
	frames(eng, win, 2, 33*time.Millisecond)
	if h.pages.Current != ui.PageNone {
		t.Fatalf("toggle: page %v", h.pages.Current)
	}
	ps.setScheme(input.SchemeJ)
	ps.schemeFromCfg, ps.padCheck = false, false
	pad := platform.PadState{Present: true, Hat: -1, Buttons: make([]bool, 10)}
	pad.Buttons[6] = true
	win.EnqueueInput(platform.InputSnapshot{Focused: true, Pad: pad})
	eng.StepFrame(33 * time.Millisecond)
	if h.pages.Current != ui.PageCard {
		t.Fatalf("JOYPAD7 in J: page %v", h.pages.Current)
	}
}
