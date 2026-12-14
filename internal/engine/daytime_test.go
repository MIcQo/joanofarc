package engine

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"testing"

	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
)

func testDaySchedule() *resources.DaySchedule {
	return &resources.DaySchedule{Stages: []resources.DayStage{
		{Name: "Normal_06", StartTime: 120, Duration: 360},
		{Name: "Normal_09", StartTime: 480, Duration: 240},
		{Name: "Normal_12", StartTime: 720, Duration: 180},
		{Name: "Normal_15", StartTime: 900, Duration: 180},
		{Name: "Normal_18", StartTime: 1080, Duration: 320},
		{Name: "Normal_Night", StartTime: 1400, Duration: 160},
	}}
}

// 0x4A5630 snaps to the entry of the start minute; no blend until the next
// entry starts (0x4A7F70), then the stateless blend from the previous entry.
func TestDayClockSnapHoldsUntilNextEntry(t *testing.T) {
	d := newDayClock(testDaySchedule(), 720)
	d.update()
	if got := d.forcedStage(); got != "Normal_12" {
		t.Fatalf("start 720: forced %q, want Normal_12", got)
	}
	// 180 game minutes = 450 s of game time at 0.4 min/s.
	d.advance(449_000, 0)
	d.update()
	if got := d.forcedStage(); got != "Normal_12" {
		t.Fatalf("899.6: forced %q", got)
	}
	d.advance(1_000, 0)
	d.update()
	if got := d.forcedStage(); got != "" || d.cur != 3 {
		t.Fatalf("900: forced %q cur %d", got, d.cur)
	}
	// 420 (missions 2, 4-7): Normal_06 unblended until 480.
	d = newDayClock(testDaySchedule(), 420)
	d.update()
	if got := d.forcedStage(); got != "Normal_06" {
		t.Fatalf("start 420: forced %q", got)
	}
	// Before the first entry the snap takes entry 0 and holds it past 120.
	d = newDayClock(testDaySchedule(), 60)
	d.advance(200_000, 0) // 140
	d.update()
	if got := d.forcedStage(); got != "Normal_06" {
		t.Fatalf("start 60 at 140: forced %q", got)
	}
}

// 0x476BB0: 24/60/1000 game minutes per scaled ms; at 1440 the clock restarts
// at calStart and the day tick runs.
func TestDayClockRateAndWrap(t *testing.T) {
	d := newDayClock(testDaySchedule(), 720)
	d.advance(1000, 0)
	if m := d.minute(); math.Abs(float64(m-720.4)) > 1e-4 {
		t.Fatalf("1 s: %v, want 720.4", m)
	}
	d = newDayClock(testDaySchedule(), 1439.9)
	if !d.advance(1000, 0) || d.minute() != 0 {
		t.Fatalf("wrap: %v", d.minute())
	}
	d.update()
	if d.cur != 5 || d.lightMinute() != 1440 { // still blending into Normal_Night
		t.Fatalf("after wrap cur %d light minute %v", d.cur, d.lightMinute())
	}
	sd := [6]int{1429, 4, 30, 720, 0, 1440}
	nextGameDay(&sd)
	if sd[1] != 5 || sd[2] != 1 {
		t.Fatalf("day tick %v", sd)
	}
}

// Frame-length independence: 2 ms and 33 ms frames give the same clock and
// light state.
func TestDayClockFrameIndependent(t *testing.T) {
	run := func(step int) *dayClock {
		d := newDayClock(testDaySchedule(), 720)
		for ms := 0; ms < 600_000; ms += step {
			d.advance(int64(step), 0)
			d.update()
		}
		return d
	}
	a, b := run(2), run(33)
	if math.Abs(float64(a.minute()-b.minute())) > 0.02 || a.cur != b.cur || a.holding != b.holding {
		t.Fatalf("2 ms %v/%d vs 33 ms %v/%d", a.minute(), a.cur, b.minute(), b.cur)
	}
}

// Live: mission 1 starts at 720 (set_game_start_date(1429,4,29,720,0,1440))
// and shows Normal_12 from S1L1w.day, not the Normal_09 the blend at t=0
// would give; at 990 the scene blends Normal_12 -> Normal_15 halfway.
func TestMission1StartsAtNormal12(t *testing.T) {
	t.Parallel()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	dir := t.TempDir()
	eng, err := Boot(BootOptions{DataDir: root, Override: dir, ConfigPath: filepath.Join(dir, "joa.toml"),
		Headless: true, Mission: 1, Play: true, NoAI: true, FixedTick: true,
		Time: NewSyntheticTime(), MaxTicks: 3, SimSeed: 1, CosmeticSeed: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	pv := eng.preview
	if pv.day == nil {
		t.Fatal("no day clock")
	}
	sc := pv.stage.Scene
	if sc.ForcedLightStage != "Normal_12" || pv.minute != 720 {
		t.Fatalf("at load: stage %q minute %v", sc.ForcedLightStage, pv.minute)
	}
	if err := eng.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	ws := pv.play.mp.script.State()
	if !ws.DayClock || ws.DayMinute <= 720 || ws.DayMinute > 721 || sc.ForcedLightStage != "Normal_12" {
		t.Fatalf("after 3 ticks: clock %v %v stage %q", ws.DayClock, ws.DayMinute, sc.ForcedLightStage)
	}
	// Jump the running clock to 990 (no snap): the blend has started at 900.
	pv.day.base, pv.day.ms = 990, 0
	pv.syncDayLight(ws)
	if sc.ForcedLightStage != "" || pv.renderMinute() != 990 {
		t.Fatalf("at 990: stage %q", sc.ForcedLightStage)
	}
	lc := sc.Lights
	// The blend is the schedule's; mission 1 rains, so the frame weather (the
	// Rain stage, stage_preview.go syncWeather) is left out, and so is the
	// rain integrator's slowed day rate (i63 Q2: rate 1 - pct).
	lc.ResetWeather()
	got := lc.Evaluate(pv.renderMinute(), rendering.WeatherNone, eng.Rules)
	a, _ := lc.EvaluateNamedStage("Normal_12")
	b, _ := lc.EvaluateNamedStage("Normal_15")
	for i := range 3 {
		want := (a.AmbientColor[i] + b.AmbientColor[i]) / 2
		if math.Abs(float64(got.AmbientColor[i]-want)) > 1e-3 {
			t.Fatalf("ambient[%d] %v, want %v (12 %v, 15 %v)", i, got.AmbientColor[i], want, a.AmbientColor, b.AmbientColor)
		}
	}
}

// Live: mission 2's script sets 900 (set_game_start_date(1429, 4, 29, 900,
// 0, 1440)) and holds Normal_15; the start minute comes from the script's
// init, not the 720 default.
func TestMission2StartsAtNormal15(t *testing.T) {
	t.Parallel()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	dir := t.TempDir()
	eng, err := Boot(BootOptions{DataDir: root, Override: dir, ConfigPath: filepath.Join(dir, "joa.toml"),
		Headless: true, Mission: 2, Play: true, NoAI: true, FixedTick: true,
		Time: NewSyntheticTime(), MaxTicks: 2, SimSeed: 1, CosmeticSeed: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	// The init block (set_game_start_date) runs on the first world tick.
	if err := eng.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	pv := eng.preview
	if pv.play == nil || pv.play.mp.script == nil {
		t.Fatal("mission 2 has no script session")
	}
	ws := pv.play.mp.script.State()
	if pv.day == nil || !ws.DayClock || pv.minute < 900 || pv.minute > 901 || pv.stage.Scene.ForcedLightStage != "Normal_15" {
		t.Fatalf("mission 2: minute %v stage %q clock %v %v", pv.minute, pv.stage.Scene.ForcedLightStage, ws.DayClock, ws.StartDate)
	}
}
