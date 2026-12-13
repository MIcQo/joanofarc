package rendering

import "github.com/go-gl/mathgl/mgl32"

// Rain / Snow stage blend (FUN_004A7F70 per frame, FUN_004C02B0 at the
// trigger; i13 section 1.3).
//
// The original keeps one current light/scatter record S and integrates two
// delta records into it each frame by the elapsed game minutes:
//   - day blend (0x4B21A0 at a stage boundary): delta (target-S)/duration,
//     weight rate = 1 - weatherRate, where weatherRate (+0x4BC) is 0 until a
//     weather blend ran and kept after its 60 minutes;
//   - weather blend (0x4C02B0(stage, 60.0, RainPercentage/100)): delta
//     (weatherStage - S)/60 per game minute for 60 game minutes, weight
//     rate = percentage / 100.
//
// So the weather stage is never reached in full: after the 60 minutes S has
// moved by rate*(weatherStage - S0). The port is stateless in the game
// minute (frame-length independent): it records S0 and the trigger minute and
// derives S from the stateless day evaluation D. [H] a day blend already
// running at the trigger keeps weight 1 and later ones weight 1-rate (as in
// the original), but D is the stateless schedule, so a residual left by the
// weight is not carried across the next stage boundary.
//
// When the weather ends 0x4A7F70 zeroes the weather record (rate included)
// and re-runs 0x4B21A0 for the schedule stage that contains the clock: S then
// blends linearly to that stage over its Duration at weight 1.

const weatherBlendMinutes = 60.0 // 0x42700000 passed to 0x4C02B0

// weatherBlend is the state of the weather record plus the blend-out.
type weatherBlend struct {
	kind   WeatherOverride // active Rain or Snow, WeatherNone otherwise
	t0     float32         // trigger minute
	s0     ActiveLightState
	target ActiveLightState // special.lgt stage
	rate   float32
	// blend-out after the weather ended
	out    bool
	tEnd   float32
	sEnd   ActiveLightState
	toStg  ActiveLightState
	outDur float32
}

func wrapMinute(m float32) float32 {
	for m >= 1440 {
		m -= 1440
	}
	for m < 0 {
		m += 1440
	}
	return m
}

func elapsedSince(now, t0 float32) float32 {
	e := now - t0
	for e < 0 {
		e += 1440
	}
	return e
}

// lightFloats lists every blendable float of st.
func lightFloats(st *ActiveLightState) []*float32 {
	var out []*float32
	v3 := func(v *[3]float32) {
		out = append(out, &v[0], &v[1], &v[2])
	}
	v3(&st.SunDirection)
	v3(&st.SunColor)
	v3(&st.AmbientColor)
	v3(&st.SkyTint)
	v3(&st.FogColor)
	out = append(out, &st.FogStart, &st.FogEnd, &st.HeightFogBase, &st.HeightFogDens, &st.ShadowAlpha)
	sc := &st.Scatter
	v3(&sc.Beta1PlusBeta2)
	v3(&sc.BetaDash1)
	v3(&sc.BetaDash2)
	v3(&sc.OneOverBeta)
	v3(&sc.HG)
	v3(&sc.TermMultipliers)
	v3(&sc.SunColor)
	v3(&sc.SunDirection)
	v3(&sc.TerrainReflectance)
	return out
}

// lightAxpy is base + f*(a-b) field by field (the per-frame delta integration).
func lightAxpy(base, a, b ActiveLightState, f float32) ActiveLightState {
	out := base
	o, x, y := lightFloats(&out), lightFloats(&a), lightFloats(&b)
	for i := range o {
		*o[i] += f * (*x[i] - *y[i])
	}
	out.Scatter.Enabled = base.Scatter.Enabled || a.Scatter.Enabled
	for _, d := range []*[3]float32{&out.SunDirection, &out.Scatter.SunDirection} {
		if v := mgl32.Vec3(*d); v.Len() > 1e-5 {
			n := v.Normalize()
			*d = [3]float32{n[0], n[1], n[2]}
		}
	}
	return out
}

// weatherRate is the blend weight of the kind: Percentage / 100.
func (lc *LightController) weatherRate(kind WeatherOverride) float32 {
	if lc.Schedule == nil {
		return 1
	}
	switch kind {
	case WeatherRain:
		return lc.Schedule.RainPercentage / 100
	case WeatherSnow:
		return lc.Schedule.SnowPercentage / 100
	}
	return 1
}

// stepWeather records the weather start / end seen at game minute `minute`.
// It is idempotent for an unchanged kind; WeatherLightning leaves the blend
// alone (the flash swaps only the scatter record on top of S).
func (lc *LightController) stepWeather(minute float32, weather WeatherOverride) {
	if weather == WeatherLightning || weather == lc.wb.kind {
		return
	}
	cur := lc.blendValue(minute)
	switch weather {
	case WeatherRain, WeatherSnow:
		tgt, ok := lc.resolveStage(weather.StageName(), true)
		if !ok {
			return
		}
		lc.wb = weatherBlend{kind: weather, t0: wrapMinute(minute), s0: cur, target: tgt, rate: lc.weatherRate(weather)}
	default: // weather ended: 0x4A7F70 re-blends to the schedule stage
		wb := weatherBlend{out: true, tEnd: wrapMinute(minute), sEnd: cur}
		if lc.Schedule != nil && len(lc.Schedule.Stages) > 0 {
			idx := lc.scheduleIndex(minute)
			wb.toStg = lc.stageByIndex(idx)
			wb.outDur = lc.Schedule.Stages[idx].Duration
		} else {
			wb.out = false
		}
		lc.wb = wb
	}
}

// blendValue is the current record S at game minute `minute`.
func (lc *LightController) blendValue(minute float32) ActiveLightState {
	wb := &lc.wb
	switch {
	case wb.kind != WeatherNone:
		el := elapsedSince(minute, wb.t0)
		p := el / weatherBlendMinutes
		if p > 1 {
			p = 1
		}
		d0 := lc.dayEvaluate(wb.t0)
		// A day blend running at the trigger keeps weight 1 until it ends.
		e1 := float32(0)
		if lc.Schedule != nil && len(lc.Schedule.Stages) > 0 {
			st := lc.Schedule.Stages[lc.scheduleIndex(wb.t0)]
			if rem := st.StartTime + st.Duration - wb.t0; st.Duration > 0 && rem > 0 {
				e1 = rem
			}
		}
		if e1 > el {
			e1 = el
		}
		d1 := lc.dayEvaluate(wrapMinute(wb.t0 + e1))
		d2 := lc.dayEvaluate(wrapMinute(wb.t0 + el))
		s := lightAxpy(wb.s0, d1, d0, 1)
		s = lightAxpy(s, d2, d1, 1-wb.rate)
		s = lightAxpy(s, wb.target, wb.s0, wb.rate*p)
		s.StageName = wb.target.StageName
		return s
	case wb.out:
		el := elapsedSince(minute, wb.tEnd)
		if wb.outDur <= 0 || el >= wb.outDur {
			return lc.dayEvaluate(minute)
		}
		s := lerpLightState(wb.sEnd, wb.toStg, el/wb.outDur)
		s.StageName = wb.toStg.StageName
		return s
	}
	return lc.dayEvaluate(minute)
}
