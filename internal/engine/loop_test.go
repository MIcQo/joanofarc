package engine

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"joanofarc/internal/animation"
	"joanofarc/internal/platform"
)

func syntheticEngine(t *testing.T, fixed bool, ts TimeSource) *Engine {
	t.Helper()
	win := platform.NewHeadlessWindow(platform.DefaultWindowConfig())
	win.EnqueueInput(platform.InputSnapshot{Focused: true})
	eng, err := New(Options{Config: DefaultConfig(), Window: win, Logger: NewLogger(nil, "error"),
		SimSeed: 1, CosmeticSeed: 2, FixedTick: fixed, Time: ts})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.Close)
	return eng
}

func TestOriginalLoopIsDefault(t *testing.T) {
	if DefaultConfig().FixedTick {
		t.Fatal("fixed step must be opt-in")
	}
	if !syntheticEngine(t, false, nil).OriginalLoop || syntheticEngine(t, true, nil).OriginalLoop {
		t.Fatal("OriginalLoop must be the default, FixedTick selects the fixed step")
	}
	cfg := DefaultConfig()
	cfg.FixedTick = true
	win := platform.NewHeadlessWindow(platform.DefaultWindowConfig())
	eng, err := New(Options{Config: cfg, Window: win, Logger: NewLogger(nil, "error")})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	if eng.OriginalLoop {
		t.Fatal("config fixed_tick must select the fixed step")
	}
}

func TestFixedTickConfigRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "joa.toml")
	cfg := DefaultConfig()
	cfg.FixedTick = true
	if err := SaveConfig(p, cfg); err != nil {
		t.Fatal(err)
	}
	got, err := LoadConfig(p)
	if err != nil || !got.FixedTick {
		t.Fatalf("fixed_tick lost: %v %v", got.FixedTick, err)
	}
	// The superseded key is accepted and ignored.
	if err := os.WriteFile(p, []byte("[engine]\nhigh_fps_limit = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err = LoadConfig(p); err != nil || got.FixedTick {
		t.Fatalf("old key: %v %v", got.FixedTick, err)
	}
}

// TestRunSyntheticClockOriginalLoop runs N frames of the original loop on a
// virtual clock: deterministic (2 ms per frame) and instant.
func TestRunSyntheticClockOriginalLoop(t *testing.T) {
	eng := syntheticEngine(t, false, NewSyntheticTime())
	eng.MaxTicks = 501
	var dts []int64
	eng.Modes.Register(ModeMainMenu, ModeFuncs{OnUpdate: func(dt int64, _ platform.InputSnapshot) { dts = append(dts, dt) }})
	start := time.Now()
	if err := eng.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("synthetic clock must not wait in real time")
	}
	if eng.Clock.Tick != 501 || eng.Clock.RealTimeMS != 1000 {
		t.Fatalf("frames=%d real=%d ms, want 501 frames, 1000 ms (first frame dt=0)", eng.Clock.Tick, eng.Clock.RealTimeMS)
	}
	for i, dt := range dts {
		if dt != 2 {
			t.Fatalf("update %d dt=%d, want 2", i, dt)
		}
	}
	if eng.RenderFrames == 0 {
		t.Fatal("rendered no frames")
	}
}

func TestRunSyntheticClockFixedTick(t *testing.T) {
	eng := syntheticEngine(t, true, NewSyntheticTime())
	eng.MaxTicks = 60
	if err := eng.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if eng.Clock.Tick != 60 || eng.Clock.RealTimeMS != 2000 { // 33/33/34 cadence: 60 ticks = 2000 ms
		t.Fatalf("ticks=%d real=%d", eng.Clock.Tick, eng.Clock.RealTimeMS)
	}
}

// TestVariableDTEqualsSubdividedDT: a jittery dt sequence and the same time
// cut into 1 ms frames reach the same clocks and the same accumulated
// per-second state in the mode handler.
func TestVariableDTEqualsSubdividedDT(t *testing.T) {
	seq := []int64{2, 3, 2, 17, 2, 2, 33, 5, 2, 2, 1, 40, 2, 9}
	run := func(subdivide bool) (*Engine, float64) {
		eng := syntheticEngine(t, false, nil)
		var state float64 // e.g. distance at 7 units/s
		eng.Modes.Register(ModeMainMenu, ModeFuncs{OnUpdate: func(dt int64, _ platform.InputSnapshot) { state += 7 * float64(dt) / 1000 }})
		eng.StepFrame(0)
		eng.StepFrame(0)
		for _, d := range seq {
			if subdivide {
				for i := int64(0); i < d; i++ {
					eng.StepFrame(time.Millisecond)
				}
			} else {
				eng.StepFrame(time.Duration(d) * time.Millisecond)
			}
		}
		return eng, state
	}
	a, sa := run(false)
	b, sb := run(true)
	if a.Clock.RealTimeMS != b.Clock.RealTimeMS || a.Clock.GameTimeMS != b.Clock.GameTimeMS {
		t.Fatalf("clocks differ: %d/%d vs %d/%d", a.Clock.RealTimeMS, a.Clock.GameTimeMS, b.Clock.RealTimeMS, b.Clock.GameTimeMS)
	}
	if math.Abs(sa-sb) > 1e-9 {
		t.Fatalf("state %v vs %v", sa, sb)
	}
}

func TestRenderDTFollowsLoop(t *testing.T) {
	o := syntheticEngine(t, false, nil)
	o.StepFrame(0)
	o.StepFrame(2 * time.Millisecond)
	if dt := o.RenderDT(); math.Abs(float64(dt)-0.002) > 1e-9 {
		t.Fatalf("original loop render dt = %v", dt)
	}
	if dt := syntheticEngine(t, true, nil).RenderDT(); math.Abs(float64(dt)-1.0/30) > 1e-6 {
		t.Fatalf("fixed render dt = %v", dt)
	}
}

func TestAnimatorClipTimeFrameRateIndependent(t *testing.T) {
	clip := animation.Clip{Name: "x", StartMs: 0, EndMs: 5000}
	run := func(dt int) int {
		a := animation.NewAnimator(animation.NewRig(nil, 1))
		a.Play(nil, clip, animation.PlayOptions{})
		for e := 0; e < 1980; e += dt {
			a.Advance(dt)
		}
		return a.ElapsedMs()
	}
	if a, b := run(33), run(2); a != b {
		t.Fatalf("clip time 30 Hz %d vs 500 Hz %d", a, b)
	}
}

// TestKnockBackFrameRateIndependent: the knock-back slot (100 ms) moves the
// victim the same distance whatever the frame length (no overshoot of a frame).
func TestKnockBackFrameRateIndependent(t *testing.T) {
	run := func(dt int) float32 {
		cb, a, v := synthetic(t)
		cb.knockBack(v, cb.pos(a), 3000, 500, 1)
		if !v.knock.Active() {
			t.Fatal("no knock-back")
		}
		x0 := cb.pos(v)[0]
		for e := 0; e < 330; e += dt {
			cb.tick(dt)
		}
		return cb.pos(v)[0] - x0
	}
	a, b := run(33), run(2)
	if want := float32(5.0 * 0.1 * 46.1); math.Abs(float64(a-want)) > 0.1 || math.Abs(float64(b-want)) > 0.1 {
		t.Fatalf("knock distance 30 Hz %v, 500 Hz %v, want %v", a, b, want)
	}
}

// TestCombatTimersFrameRateIndependent: invincibility and the combat clock run
// on real ms, whatever the frame length.
func TestCombatTimersFrameRateIndependent(t *testing.T) {
	run := func(dt int) (uint32, int32) {
		cb, _, v := synthetic(t)
		v.invinc = 1500
		for e := 0; e < 990; e += dt {
			cb.tick(dt)
		}
		return cb.clock, v.invinc
	}
	c1, i1 := run(33)
	c2, i2 := run(2)
	if c1 != c2 || i1 != i2 {
		t.Fatalf("clock/invinc %d/%d vs %d/%d", c1, i1, c2, i2)
	}
}

// ---- needs the game data ----------------------------------------------------

func bootPlayTest(t *testing.T, opts BootOptions) *playSession {
	t.Helper()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	opts.ConfigPath = filepath.Join(t.TempDir(), "joa.toml")
	opts.DataDir, opts.Headless, opts.Width, opts.Height = root, true, 640, 480
	opts.Mission, opts.Play, opts.Actor, opts.Scheme = 1, true, "JOAN_OF_ARC", "K"
	opts.NoAI, opts.SimSeed, opts.CosmeticSeed = true, 7, 7
	opts.Pose = "8200,4950,0,0,25,0,500"
	eng, err := Boot(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.Close)
	return eng.preview.play
}

// TestPlayHeroDistanceFrameRateIndependent: the hero runs the same distance in
// the same simulated time at the fixed 33 ms tick and at the original loop's
// 2 ms frames; the camera ends at the same pose and the run clip at the same
// time.
func TestPlayHeroDistanceFrameRateIndependent(t *testing.T) {
	t.Parallel()
	run := func(dt int) (*playSession, float64) {
		ps := bootPlayTest(t, BootOptions{FixedTick: true, NoMissionScript: true}) // the intro cut scene would lock the hero
		start := ps.pos
		for e := 0; e < 1980; e += dt {
			ps.feed(keys(platform.KeyUp))
			ps.tick(dt)
		}
		return ps, math.Hypot(float64(ps.pos[0]-start[0]), float64(ps.pos[1]-start[1]))
	}
	a, da := run(33)
	b, db := run(2)
	if da < 100 || math.Abs(da-db) > 0.02*da {
		t.Fatalf("run distance 30 Hz %.1f vs 500 Hz %.1f", da, db)
	}
	// The clip restarts on the first step (Advance runs before the clip is
	// chosen), so the clip may lag by up to one frame.
	if ea, eb := a.hero.anim.ElapsedMs(), b.hero.anim.ElapsedMs(); absInt(ea-eb) > 33 || ea < 1900 || eb < 1900 {
		t.Fatalf("run clip time %d vs %d", ea, eb)
	}
	if d := math.Abs(float64(a.cam.Pose.HDir - b.cam.Pose.HDir)); d > 0.5 {
		t.Fatalf("camera yaw 30 Hz %v vs 500 Hz %v", a.cam.Pose.HDir, b.cam.Pose.HDir)
	}
}

// TestPlayVariableDTEqualsSubdividedDT: a jittery frame sequence and the same
// time in 1 ms frames end at (almost) the same hero state.
func TestPlayVariableDTEqualsSubdividedDT(t *testing.T) {
	t.Parallel()
	seq := []int{2, 3, 2, 17, 2, 2, 33, 5, 2, 2, 1, 40, 2, 9, 2, 2, 31, 8, 2, 2, 2, 25}
	run := func(subdivide bool) *playSession {
		ps := bootPlayTest(t, BootOptions{FixedTick: true})
		for r := 0; r < 20; r++ {
			for _, d := range seq {
				n, step := 1, d
				if subdivide {
					n, step = d, 1
				}
				for i := 0; i < n; i++ {
					ps.feed(keys(platform.KeyUp))
					ps.tick(step)
				}
			}
		}
		return ps
	}
	a, b := run(false), run(true)
	d := math.Hypot(float64(a.pos[0]-b.pos[0]), float64(a.pos[1]-b.pos[1]))
	if d > 1.5 {
		t.Fatalf("positions differ by %.2f: %v vs %v", d, a.pos, b.pos)
	}
	if absInt(a.hero.anim.ElapsedMs()-b.hero.anim.ElapsedMs()) > 33 {
		t.Fatalf("clip time %d vs %d", a.hero.anim.ElapsedMs(), b.hero.anim.ElapsedMs())
	}
}

// TestBootDefaultLoopSyntheticClock boots a play session on the default loop
// with an injected clock and runs N frames, twice: identical results.
func TestBootDefaultLoopSyntheticClock(t *testing.T) {
	t.Parallel()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	run := func() ([3]float32, int64) {
		eng, err := Boot(BootOptions{ConfigPath: filepath.Join(t.TempDir(), "joa.toml"), DataDir: root, Headless: true,
			Width: 640, Height: 480, Mission: 1, Play: true, Actor: "JOAN_OF_ARC", Scheme: "K", SimSeed: 7, CosmeticSeed: 7,
			Pose: "8200,4950,0,0,25,0,500", MaxTicks: 400, Time: NewSyntheticTime()})
		if err != nil {
			t.Fatal(err)
		}
		defer eng.Close()
		if !eng.OriginalLoop {
			t.Fatal("default must be the original loop")
		}
		if err := eng.Run(context.Background()); err != nil {
			t.Fatal(err)
		}
		return eng.preview.play.pos, eng.Clock.RealTimeMS
	}
	p1, t1 := run()
	p2, t2 := run()
	if p1 != p2 || t1 != t2 || t1 != 798 {
		t.Fatalf("not deterministic or wrong time: %v %d vs %v %d", p1, t1, p2, t2)
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
