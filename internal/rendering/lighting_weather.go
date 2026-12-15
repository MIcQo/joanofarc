package rendering

import (
	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/resources"
)

// Rain / Snow light blend (FUN_004A7F70 per frame, FUN_004C02B0 at the
// trigger; i13 section 1.3, i63 Q2).
//
// The original keeps one current light/scatter record S and integrates two
// delta records into it each frame by the elapsed game minutes:
//   - day blend (0x4B21A0 at a stage boundary): delta (target-S)/duration
//     for duration minutes, weighted by the day rate +0x328 = 1 - weatherRate
//     (written when the blend starts, and by 0x4C02B0 at a weather trigger);
//     the light angles and the sun direction ignore the rate, so they always
//     reach the target [C];
//   - weather blend (0x4C02B0(stage, 60.0, pct)): 0x4C02B0 memsets the weather
//     record including its light count (+0x36C, never written again), so only
//     the 8 scatter floats move: the scatter colour (stage +0x168..+0x170) and
//     Rayleigh, Mie, Inscattering, G, DistanceModifier (+0x178..+0x188), by
//     (weatherStage - S)/60 per minute for 60 minutes at weight pct. Lights,
//     light directions and the sun direction are untouched [C i63 Q2.6].
//
// At the trigger 0x4C02B0 also sets the day rate to 1 - pct: a day blend that
// is running goes on at that weight, and so does every day blend started while
// the weather rate +0x4BC is set (the 60-minute expiry keeps it). The weather
// end (0x4A7F70) memsets the weather record (+0x4BC = 0) and re-issues
// 0x4B21A0 for the stage containing the clock with its full Duration at
// weight 1, none before start[0]; a later boundary replaces that blend from
// the current S [C i63 Q2.4-2.5, 2.9].
//
// The port evaluates the plain day cycle statelessly (dayEvaluate). From a
// weather trigger on it switches to an exact piecewise-linear integrator of S
// (weatherBlend) that splits every step at the schedule boundaries and the
// blend ends, so the result does not depend on the frame length; it returns
// to the stateless path once the weather is off and a weight-1 day blend has
// finished (S then equals the stage again). While integrating, the scatter
// uniforms, fog and sky colours are derived from the blended .sca parameters
// (scRaw) rather than blended as shader constants; the fog colour is the
// 0x614760 formula over those parameters, so it follows the weather too.

const weatherBlendMinutes = 60.0 // 0x42700000 passed to 0x4C02B0

// weatherBlend is the integrator state (S and the two delta records).
type weatherBlend struct {
	on   bool            // integrating (else the stateless day path)
	kind WeatherOverride // Rain / Snow while the weather flag is set
	last float32         // light minute of S
	s    ActiveLightState
	// day blend 0x4B21A0
	dDelta  []float32 // per minute, lightFloats order
	dLeft   float64   // timer +0x324
	dRate   float32   // +0x328
	dStaged bool      // dDelta came from a blend started by the integrator
	// weather blend 0x4C02B0
	wDelta [scRawN]float32
	wLeft  float64
	wRate  float32 // +0x4BC (kept after the 60 minutes until the weather end)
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
	for i := range st.scRaw {
		out = append(out, &st.scRaw[i])
	}
	v3(&st.LightDir) // +0x168, moved at weight 1 like the light direction
	return out
}

// lightDirField marks the lightFloats entries of the sun directions (light
// and scatter), which the day blend moves at weight 1 [C i63 Q2.7].
func lightDirField(i int) bool {
	const scatterDir = 3*5 + 5 + 3*7 // after the 5 vectors, 5 scalars and 7 scatter vectors
	const lightDir = scatterDir + 3*2 + scRawN
	return i < 3 || (i >= scatterDir && i < scatterDir+3) || (i >= lightDir && i < lightDir+3)
}

func lightVec(st ActiveLightState) []float32 {
	p := lightFloats(&st)
	out := make([]float32, len(p))
	for i, v := range p {
		out[i] = *v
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

// ResetWeather drops the weather blend (a load re-initialises the light
// state, 0x41EA60).
func (lc *LightController) ResetWeather() {
	if lc != nil {
		lc.wb = weatherBlend{}
	}
}

// WeatherRecord is the in-flight weather blend record of the light object
// (+0x32C, section 16 record 10) as 0x4C02B0 writes it and 0x4A7F70 runs it
// [C dq 0x4C02B0, 0x4A7F70]: Delta are the per-minute scatter deltas
// (record +0x168..+0x170 colour, +0x178..+0x188 Rayleigh, Mie,
// Inscattering, G, DistanceModifier; scRaw order), Left the remaining
// minutes (+0x18C) and Rate the weather rate (+0x190, kept after Left runs
// out, 0 after the weather end).
type WeatherRecord struct {
	Delta [8]float32
	Left  float32
	Rate  float32
}

// WeatherRecord returns the live weather blend record; it is the zero record
// while the integrator is off (no weather yet, or after the end, 0x4A7F70
// memset with +0x4BC = 0). The deltas are zero once Left has run out (the
// 0x4A7F70 memset keeps only the rate).
func (lc *LightController) WeatherRecord() WeatherRecord {
	var r WeatherRecord
	if lc == nil || !lc.wb.on {
		return r
	}
	r.Rate = lc.wb.wRate
	if lc.wb.wLeft > 0 {
		r.Left = float32(lc.wb.wLeft)
		r.Delta = lc.wb.wDelta
	}
	return r
}

// RestoreWeatherRecord puts a loaded weather record back (0x41EA60 copies
// the saved record into the light object) at light minute `minute`: the
// integrator starts from the day path and runs the record's deltas for its
// remaining minutes at its rate. A zero record leaves the light alone.
func (lc *LightController) RestoreWeatherRecord(r WeatherRecord, minute float32) {
	if lc == nil || (r.Left <= 0 && r.Rate == 0) {
		return
	}
	wb := &lc.wb
	if !wb.on {
		lc.startIntegrator(minute, "")
	}
	wb.wRate = r.Rate
	wb.wDelta, wb.wLeft = [scRawN]float32{}, 0
	if r.Left > 0 {
		wb.wDelta, wb.wLeft = r.Delta, float64(r.Left)
	}
}

// Weathering reports whether the integrator runs (the stateless day value is
// not the light).
func (lc *LightController) Weathering() bool { return lc != nil && lc.wb.on }

// base is the light the day path shows at minute: the forced (held) stage or
// the stateless day blend.
func (lc *LightController) base(minute float32, forced string) ActiveLightState {
	if forced != "" {
		if st, ok := lc.EvaluateNamedStage(forced); ok {
			return st
		}
	}
	return lc.dayEvaluate(minute)
}

// startIntegrator seeds S at minute from the day path, with the running day
// blend's remaining part as the day delta record (weight 1 so far).
func (lc *LightController) startIntegrator(minute float32, forced string) {
	wb := &lc.wb
	wb.on, wb.last = true, minute
	wb.s = lc.base(minute, forced)
	wb.dDelta, wb.dLeft, wb.dRate, wb.dStaged = nil, 0, 1, false
	wb.wLeft, wb.wRate = 0, 0
	if forced != "" || lc.Schedule == nil || len(lc.Schedule.Stages) < 2 {
		return
	}
	idx := lc.scheduleIndex(minute)
	st := lc.Schedule.Stages[idx]
	if st.Duration <= 0 {
		return
	}
	if rem := float64(st.StartTime+st.Duration) - float64(minute); rem > 0 {
		cur := lightVec(lc.stageByIndex(idx))
		prev := lightVec(lc.stageByIndex((idx + len(lc.Schedule.Stages) - 1) % len(lc.Schedule.Stages)))
		wb.dDelta = make([]float32, len(cur))
		el := float32(minute) - st.StartTime
		p := lightFloats(&wb.s)
		for i := range cur {
			wb.dDelta[i] = (cur[i] - prev[i]) / st.Duration
			*p[i] = prev[i] + wb.dDelta[i]*el // S as integrated (directions not renormalised)
		}
		wb.dLeft = rem
	}
}

// startDayBlend is 0x4B21A0(stage idx, duration) on S at the current rate.
func (lc *LightController) startDayBlend(idx int) {
	wb := &lc.wb
	stg := lc.Schedule.Stages[idx]
	to := lightVec(lc.stageByIndex(idx))
	from := lightVec(wb.s)
	wb.dRate, wb.dStaged = 1-wb.wRate, true
	if stg.Duration <= 0 { // [H] a zero duration applies the whole step at once
		p := lightFloats(&wb.s)
		for i := range p {
			w := wb.dRate
			if lightDirField(i) {
				w = 1
			}
			*p[i] += w * (to[i] - from[i])
		}
		wb.dDelta, wb.dLeft = nil, 0
		return
	}
	wb.dDelta = make([]float32, len(to))
	for i := range to {
		wb.dDelta[i] = (to[i] - from[i]) / stg.Duration
	}
	wb.dLeft = float64(stg.Duration)
}

// integrate advances S by dt minutes without crossing an event.
func (wb *weatherBlend) integrate(dt float64) {
	if dt <= 0 {
		return
	}
	if wb.dLeft > 0 && wb.dDelta != nil {
		k := float32(min(dt, wb.dLeft))
		p := lightFloats(&wb.s)
		for i := range p {
			w := wb.dRate
			if lightDirField(i) {
				w = 1
			}
			*p[i] += wb.dDelta[i] * k * w
		}
	}
	if wb.wLeft > 0 {
		k := float32(min(dt, wb.wLeft)) * wb.wRate
		for i := range wb.s.scRaw {
			wb.s.scRaw[i] += wb.wDelta[i] * k
		}
	}
	wb.dLeft = max(wb.dLeft-dt, 0)
	wb.wLeft = max(wb.wLeft-dt, 0)
}

// advance integrates S up to light minute `minute`, starting a day blend at
// every schedule boundary crossed on the way (an exact boundary: the later
// entry wins, as in the upward loop of 0x4A7F70).
func (lc *LightController) advance(minute float32) {
	wb := &lc.wb
	el := float64(minute) - float64(wb.last)
	if el < 0 {
		el += 1440 // the clock wrapped [S: elapsed wrapped by the day]
	}
	t, end := float64(wb.last), float64(wb.last)+el
	wb.last = minute
	for t < end {
		next, bIdx := end, -1
		if lc.Schedule != nil {
			for i, s := range lc.Schedule.Stages {
				for _, b := range [2]float64{float64(s.StartTime), float64(s.StartTime) + 1440} {
					if b <= t || b > end {
						continue
					}
					if bIdx < 0 || b < next || (b == next && i > bIdx) {
						next, bIdx = b, i
					}
				}
			}
		}
		wb.integrate(next - t)
		t = next
		if bIdx >= 0 {
			lc.startDayBlend(bIdx)
		}
	}
}

// stepWeather records the weather start / end seen at light minute `minute`.
// WeatherLightning leaves the blend alone (the flash swaps only the scatter
// record on top of S).
func (lc *LightController) stepWeather(minute float32, weather WeatherOverride, forced string) {
	wb := &lc.wb
	if wb.on {
		lc.advance(minute)
	}
	if weather == WeatherLightning || weather == wb.kind {
		lc.maybeLeave()
		return
	}
	switch weather {
	case WeatherRain, WeatherSnow:
		tgt, ok := lc.resolveStage(weather.StageName(), true)
		if !ok {
			return
		}
		if !wb.on {
			lc.startIntegrator(minute, forced)
		}
		// 0x4C02B0: weather delta toward the stage over 60 minutes at pct; the
		// running day blend continues at 1 - pct.
		wb.kind = weather
		wb.wRate = lc.weatherRate(weather)
		for i := range wb.wDelta {
			wb.wDelta[i] = (tgt.scRaw[i] - wb.s.scRaw[i]) / weatherBlendMinutes
		}
		if !tgt.scHave || !wb.s.scHave {
			wb.wDelta = [scRawN]float32{}
		}
		wb.wLeft = weatherBlendMinutes
		wb.dRate = 1 - wb.wRate
	default: // weather ended: 0x4A7F70 drops the record and re-blends
		if !wb.on {
			wb.kind = WeatherNone
			return
		}
		wb.kind, wb.wRate, wb.wLeft = WeatherNone, 0, 0
		wb.wDelta = [scRawN]float32{}
		if lc.Schedule != nil && len(lc.Schedule.Stages) > 0 && minute < 1440 {
			lc.startDayBlend(lc.scheduleIndex(minute))
		}
		// before start[0] (light minute >= 1440) no blend-out starts: the
		// running day blend keeps its rate.
	}
}

// maybeLeave returns to the stateless path once the weather is off and a
// weight-1 day blend has run to its end.
func (lc *LightController) maybeLeave() {
	wb := &lc.wb
	if wb.on && wb.kind == WeatherNone && wb.wLeft <= 0 && wb.dLeft <= 0 && wb.dStaged && wb.dRate == 1 {
		*wb = weatherBlend{}
	}
}

// blendValue is the light at the current integrator state: S with the
// scatter constants, fog and sky derived from its scatter parameters.
func (lc *LightController) blendValue() ActiveLightState {
	s := lc.wb.s
	for _, d := range []*[3]float32{&s.SunDirection, &s.Scatter.SunDirection} {
		if v := mgl32.Vec3(*d); v.Len() > 1e-5 {
			n := v.Normalize()
			*d = [3]float32{n[0], n[1], n[2]}
		}
	}
	if s.scHave {
		r := s.scRaw
		dir := s.Scatter.SunDirection
		s.Scatter = buildScatterUniforms(scatterStageOf(r), s.SunDirection)
		s.Scatter.SunDirection = dir
		s.FogColor = scatterFogColor(r, s.LightDir, [3]float32{})
		s.SkyTint = s.FogColor
	}
	if lc.wb.kind != WeatherNone {
		if tgt, ok := lc.resolveStage(lc.wb.kind.StageName(), true); ok {
			s.StageName = tgt.StageName
		}
	}
	return s
}

func scatterStageOf(r [scRawN]float32) resources.ScatterStage {
	return resources.ScatterStage{Red: r[scRawR], Green: r[scRawG], Blue: r[scRawB], Rayleigh: r[scRawRayleigh], Mie: r[scRawMie],
		Inscattering: r[scRawInscatter], G: r[scRawPhaseG], DistanceModifier: r[scRawDistMod]}
}
