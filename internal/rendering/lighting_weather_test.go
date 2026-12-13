package rendering

import (
	"math"
	"testing"

	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
)

func weatherLC(pct float32) *LightController {
	return &LightController{
		BlendWeather: true,
		Schedule: &resources.DaySchedule{
			RainPercentage: pct,
			Stages: []resources.DayStage{
				{Name: "Noon", StartTime: 0, Duration: 0},
			},
		},
		CommonLights: &resources.LightSet{ByStage: map[string][]resources.LightEntry{
			"Noon": {{IsOn: true, StageName: "Noon", Type: resources.LightAmbient, Red: 0.6, Green: 0.6, Blue: 0.6}},
		}},
		SpecialLights: &resources.LightSet{ByStage: map[string][]resources.LightEntry{
			"Rain": {{IsOn: true, StageName: "Rain", Type: resources.LightAmbient, Red: 0.1, Green: 0.1, Blue: 0.1}},
		}},
	}
}

func near(a, b float32) bool { return math.Abs(float64(a-b)) < 2e-3 }

func TestRainBlendsOverSixtyMinutesAtRate(t *testing.T) {
	lc := weatherLC(70)
	r := rules.Parity()
	if s := lc.Evaluate(100, WeatherRain, r); !near(s.AmbientColor[0], 0.6) {
		t.Fatalf("trigger frame must still show the day stage, got %v", s.AmbientColor[0])
	}
	if s := lc.Evaluate(130, WeatherRain, r); !near(s.AmbientColor[0], 0.6-0.5*0.7*0.5) {
		t.Fatalf("half way: %v", s.AmbientColor[0])
	}
	// Final weight is rate (0.7), not 1: 0.6 + 0.7*(0.1-0.6) = 0.25.
	for _, m := range []float32{160, 400} {
		if s := lc.Evaluate(m, WeatherRain, r); !near(s.AmbientColor[0], 0.25) {
			t.Fatalf("minute %v: %v want 0.25", m, s.AmbientColor[0])
		}
	}
}

func TestRainEndBlendsBackOverStageDuration(t *testing.T) {
	lc := weatherLC(70)
	lc.Schedule.Stages[0].Duration = 100
	r := rules.Parity()
	lc.Evaluate(0, WeatherRain, r)
	lc.Evaluate(500, WeatherRain, r)
	if s := lc.Evaluate(500, WeatherNone, r); !near(s.AmbientColor[0], 0.25) {
		t.Fatalf("weather end keeps S: %v", s.AmbientColor[0])
	}
	if s := lc.Evaluate(550, WeatherNone, r); !near(s.AmbientColor[0], 0.425) {
		t.Fatalf("half blend-out: %v", s.AmbientColor[0])
	}
	if s := lc.Evaluate(700, WeatherNone, r); !near(s.AmbientColor[0], 0.6) {
		t.Fatalf("after blend-out: %v", s.AmbientColor[0])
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
// (fine and coarse minute steps) give the same value at the same minute.
func TestWeatherBlendFrameLengthIndependent(t *testing.T) {
	run := func(stepMin float32) float32 {
		lc := weatherLC(70)
		r := rules.Parity()
		for m := float32(0); m < 45; m += stepMin {
			lc.Evaluate(m, WeatherRain, r)
		}
		return lc.Evaluate(45, WeatherRain, r).AmbientColor[0]
	}
	if a, b := run(0.01), run(0.5); !near(a, b) {
		t.Fatalf("cadence changes the blend: %v vs %v", a, b)
	}
}
