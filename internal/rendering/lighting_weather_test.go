package rendering

import (
	"math"
	"testing"

	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
)

// weatherLC: stage A from minute 100 (Duration 0, held), stage B from 300
// blending over 100 minutes, then A again from 1000 over 200 minutes. The
// Rain stage differs in ambient (must not move) and Rayleigh (must move).
func weatherLC(pct float32) *LightController {
	amb := func(name string, v float32) resources.LightEntry {
		return resources.LightEntry{IsOn: true, StageName: name, Type: resources.LightAmbient, Red: v, Green: v, Blue: v}
	}
	sun := func(name string, h float32) resources.LightEntry {
		return resources.LightEntry{IsOn: true, StageName: name, Type: resources.LightDirectional, Red: 0.5, Green: 0.5, Blue: 0.5, HDir: h, VDir: 45}
	}
	sca := func(name string, ray float32) resources.ScatterStage {
		return resources.ScatterStage{StageName: name, Rayleigh: ray, Mie: 1, Inscattering: 0.5, G: 0.2, DistanceModifier: 1, Red: 100, Green: 100, Blue: 100}
	}
	return &LightController{
		BlendWeather: true,
		Schedule: &resources.DaySchedule{
			RainPercentage: pct,
			Stages: []resources.DayStage{
				{Name: "A", StartTime: 100, Duration: 0},
				{Name: "B", StartTime: 300, Duration: 100},
				{Name: "A", StartTime: 1000, Duration: 200},
			},
		},
		CommonLights: &resources.LightSet{ByStage: map[string][]resources.LightEntry{
			"A": {amb("A", 0.6), sun("A", 0)},
			"B": {amb("B", 0.2), sun("B", 90)},
		}},
		SpecialLights: &resources.LightSet{ByStage: map[string][]resources.LightEntry{
			"Rain": {amb("Rain", 0.1), sun("Rain", 180)},
		}},
		CommonScatter: &resources.ScatterSet{ByStage: map[string]resources.ScatterStage{
			"A": sca("A", 2), "B": sca("B", 4),
		}},
		SpecialScatter: &resources.ScatterSet{ByStage: map[string]resources.ScatterStage{
			"Rain": sca("Rain", 12),
		}},
	}
}

func near(a, b float32) bool { return math.Abs(float64(a-b)) < 2e-3 }

// i63 Q2.6: the weather blend moves only the scatter parameters, at pct over
// 60 minutes; lights and the sun direction stay on the day path.
func TestRainBlendsOnlyScatter(t *testing.T) {
	lc := weatherLC(70)
	r := rules.Parity()
	lc.Evaluate(150, WeatherNone, r)
	if s := lc.Evaluate(150, WeatherRain, r); !near(s.scRaw[scRawRayleigh], 2) || !near(s.AmbientColor[0], 0.6) {
		t.Fatalf("trigger frame: rayleigh %v ambient %v", s.scRaw[scRawRayleigh], s.AmbientColor[0])
	}
	s := lc.Evaluate(180, WeatherRain, r)
	if !near(s.scRaw[scRawRayleigh], 2+0.7*0.5*10) || !near(s.AmbientColor[0], 0.6) {
		t.Fatalf("half way: rayleigh %v ambient %v", s.scRaw[scRawRayleigh], s.AmbientColor[0])
	}
	// Final weight is pct (0.7): 2 + 0.7*(12-2) = 9; the ambient never moves.
	s = lc.Evaluate(250, WeatherRain, r)
	if !near(s.scRaw[scRawRayleigh], 9) || !near(s.AmbientColor[0], 0.6) || !near(s.SunDirection[0], sunDirFromAngles(0, 45)[0]) {
		t.Fatalf("after 60 min: rayleigh %v ambient %v sun %v", s.scRaw[scRawRayleigh], s.AmbientColor[0], s.SunDirection)
	}
	if s.StageName != "Rain" {
		t.Fatalf("stage name %q", s.StageName)
	}
}

// i63 Q2.7 / 2.9: a day blend running at the trigger goes on at 1 - pct
// (angles and sun direction at 1), and blends started while it rains too.
func TestRainSlowsDayBlend(t *testing.T) {
	lc := weatherLC(70)
	r := rules.Parity()
	lc.Evaluate(340, WeatherNone, r) // B blend 40 % done: ambient 0.44
	lc.Evaluate(350, WeatherRain, r) // ambient 0.4 at the trigger
	s := lc.Evaluate(400, WeatherRain, r)
	// the remaining 50 % runs at 0.3: 0.4 + 0.3*(0.2-0.4)... in delta form:
	// delta -0.004/min * 50 min * 0.3 = -0.06 -> 0.34
	if !near(s.AmbientColor[0], 0.34) {
		t.Fatalf("slowed day blend: ambient %v want 0.34", s.AmbientColor[0])
	}
	if want := sunDirFromAngles(90, 45); !near(s.SunDirection[0], want[0]) || !near(s.SunDirection[1], want[1]) {
		t.Fatalf("sun direction must reach the target: %v want %v", s.SunDirection, want)
	}
	// Boundary at 1000 while raining: from S 0.34 toward A (0.6) at 0.3 over 200.
	s = lc.Evaluate(1300, WeatherRain, r)
	if !near(s.AmbientColor[0], 0.34+0.3*(0.6-0.34)) {
		t.Fatalf("blend while raining: ambient %v", s.AmbientColor[0])
	}
}

// i63 Q2.4-2.5: the end blends S to the stage containing the clock over its
// full Duration at weight 1, then the stateless day path takes over.
func TestRainEndBlendsBackOverStageDuration(t *testing.T) {
	lc := weatherLC(70)
	r := rules.Parity()
	lc.Evaluate(500, WeatherNone, r)
	lc.Evaluate(500, WeatherRain, r)
	s := lc.Evaluate(600, WeatherRain, r)
	ray := s.scRaw[scRawRayleigh] // 4 + 0.7*8 = 9.6
	if !near(ray, 9.6) {
		t.Fatalf("rain rayleigh %v", ray)
	}
	if s = lc.Evaluate(600, WeatherNone, r); !near(s.scRaw[scRawRayleigh], 9.6) {
		t.Fatalf("weather end keeps S: %v", s.scRaw[scRawRayleigh])
	}
	if s = lc.Evaluate(650, WeatherNone, r); !near(s.scRaw[scRawRayleigh], 9.6+0.5*(4-9.6)) {
		t.Fatalf("half blend-out (B, 100 min): %v", s.scRaw[scRawRayleigh])
	}
	if s = lc.Evaluate(700, WeatherNone, r); !near(s.scRaw[scRawRayleigh], 4) || lc.Weathering() {
		t.Fatalf("after blend-out: %v integrating %v", s.scRaw[scRawRayleigh], lc.Weathering())
	}
}

// i63 Q2.4: before start[0] (light minute >= 1440) no blend-out starts.
func TestRainEndBeforeFirstStageNoBlend(t *testing.T) {
	lc := weatherLC(70)
	r := rules.Parity()
	lc.Evaluate(1450, WeatherNone, r)
	lc.Evaluate(1450, WeatherRain, r)
	s := lc.Evaluate(1520, WeatherNone, r)
	if lc.wb.dStaged || !near(s.scRaw[scRawRayleigh], 2+0.7*10) {
		t.Fatalf("no blend-out before start[0]: staged %v rayleigh %v", lc.wb.dStaged, s.scRaw[scRawRayleigh])
	}
}

func TestLightningKeepsRainBlend(t *testing.T) {
	lc := weatherLC(70)
	r := rules.Parity()
	lc.Evaluate(0, WeatherRain, r)
	lc.Evaluate(30, WeatherLightning, r)
	if lc.wb.kind != WeatherRain {
		t.Fatal("a flash must not end the rain blend")
	}
}

// The blend is a function of game minutes: a 2 ms and a 33 ms frame cadence
// (fine and coarse minute steps) give the same value at the same minute,
// across a trigger, a schedule boundary and the weather end.
func TestWeatherBlendFrameLengthIndependent(t *testing.T) {
	run := func(stepMin float32) ActiveLightState {
		lc := weatherLC(70)
		r := rules.Parity()
		for m := float32(250); m < 420; m += stepMin {
			w := WeatherNone
			if m >= 280 && m < 380 {
				w = WeatherRain
			}
			lc.Evaluate(m, w, r)
		}
		return lc.Evaluate(420, WeatherNone, r)
	}
	a, b := run(0.5), run(2.5)
	if !near(a.AmbientColor[0], b.AmbientColor[0]) || !near(a.scRaw[scRawRayleigh], b.scRaw[scRawRayleigh]) {
		t.Fatalf("cadence changes the blend: %v/%v vs %v/%v", a.AmbientColor[0], a.scRaw[scRawRayleigh], b.AmbientColor[0], b.scRaw[scRawRayleigh])
	}
}

// TestWeatherRecordRoundTrip: the in-flight weather record (light +0x32C,
// 0x4C02B0 / 0x4A7F70) read from a raining controller and put back into a
// fresh one runs the same deltas for the remaining minutes at the same rate.
func TestWeatherRecordRoundTrip(t *testing.T) {
	r := rules.Parity()
	lc := weatherLC(70)
	if rec := lc.WeatherRecord(); rec != (WeatherRecord{}) {
		t.Fatalf("record before any weather %+v", rec)
	}
	lc.Evaluate(150, WeatherNone, r)
	lc.Evaluate(150, WeatherRain, r)
	at180 := lc.Evaluate(180, WeatherRain, r)
	rec := lc.WeatherRecord()
	if !near(rec.Left, 30) || !near(rec.Rate, 0.7) || !near(rec.Delta[scRawRayleigh], (12-2)/60.0) {
		t.Fatalf("record %+v", rec)
	}
	lc2 := weatherLC(70)
	lc2.RestoreWeatherRecord(rec, 180)
	if got := lc2.WeatherRecord(); got != rec {
		t.Fatalf("restored %+v, want %+v", got, rec)
	}
	from := lc2.Evaluate(180, WeatherNone, r)
	to := lc2.Evaluate(240, WeatherNone, r)
	want := lc.Evaluate(240, WeatherRain, r).scRaw[scRawRayleigh] - at180.scRaw[scRawRayleigh]
	if d := to.scRaw[scRawRayleigh] - from.scRaw[scRawRayleigh]; !near(d, want) {
		t.Fatalf("restored blend moved Rayleigh by %v, want %v", d, want)
	}
	if got := lc2.WeatherRecord(); got.Left != 0 || got.Delta != ([8]float32{}) || !near(got.Rate, 0.7) {
		t.Fatalf("after the 60 minutes %+v: the memset keeps only the rate", got)
	}
}
