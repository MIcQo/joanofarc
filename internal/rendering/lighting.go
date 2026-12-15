package rendering

import (
	"math"
	"strings"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
)

// WeatherOverride identifies a special weather lighting stage from special.lgt/.sca
// (doc 06 §5, Q5.1).
type WeatherOverride int

const (
	WeatherNone WeatherOverride = iota
	WeatherRain
	WeatherSnow
	WeatherLightning
)

func (w WeatherOverride) StageName() string {
	switch w {
	case WeatherRain:
		return "Rain"
	case WeatherSnow:
		return "Snow"
	case WeatherLightning:
		return "Lightning"
	default:
		return ""
	}
}

// ScatterUniforms holds precomputed Hoffman-Preetham atmospheric scattering
// constants mirroring SHADER/scatter.nvo (doc 06 §4–5).
type ScatterUniforms struct {
	Enabled            bool
	Beta1PlusBeta2     [3]float32
	BetaDash1          [3]float32
	BetaDash2          [3]float32
	OneOverBeta        [3]float32
	HG                 [3]float32 // (1-g^2, 1+g^2, 2g)
	TermMultipliers    [3]float32 // (inscattering, distanceMod, extinctionScale)
	SunColor           [3]float32
	SunDirection       [3]float32
	TerrainReflectance [3]float32
}

// ActiveLightState is the resolved lighting, fog, shadow tint, and scattering
// state for a single rendered frame.
type ActiveLightState struct {
	StageName     string
	SunDirection  [3]float32
	SunColor      [3]float32
	AmbientColor  [3]float32
	SkyTint       [3]float32
	FogColor      [3]float32
	FogStart      float32
	FogEnd        float32
	HeightFogBase float32
	HeightFogDens float32
	ShadowAlpha   float32 // 0.5 default (0x80) modulated by light magnitude (doc 06 §7)
	Scatter       ScatterUniforms
	// LightDir is the light system's direction +0x168..+0x170: the .sca
	// stage DirectionX/Y/Z (stage +0x15C, normalised by the loader
	// 0x4A5BF0), moved linearly toward the next stage by 0x4A7F70 without
	// renormalising. It points the way the light travels (z < 0 by day); the
	// moon billboard sits along it, the sun opposite (0x4A7980 / 0x4A7BA0).
	// Zero when no scatter stage is loaded.
	LightDir [3]float32
	// ShadowLight is set when the stage has a directional light: the stage
	// weather builder 0x4A5020 gives every directional (type 1) entry the
	// cast-shadow flag +0x54, and only such lights cast the stencil shadow
	// volumes (i70 Q1). Their direction is SunDirection reversed. Every
	// shipped .lgt directional entry is IsOn 1.
	ShadowLight bool
	// scRaw are the .sca stage parameters the weather blend moves (i63 Q2):
	// colour R, G, B, Rayleigh, Mie, Inscattering, G, DistanceModifier;
	// scHave marks a stage that has a scatter record.
	scRaw  [scRawN]float32
	scHave bool
	// fogAlt makes the fog colour use another stage record (fogRaw /
	// fogDir): the "Lightning" record while it is applied (0x614760 with
	// 0x68C570() != 0).
	fogAlt bool
	fogRaw [scRawN]float32
	fogDir [3]float32
}

// scRaw indices.
const (
	scRawR = iota
	scRawG
	scRawB
	scRawRayleigh
	scRawMie
	scRawInscatter
	scRawPhaseG
	scRawDistMod
	scRawN
)

// LightController evaluates time-of-day light & scattering stages from .day,
// common.lgt/.sca, and special.lgt/.sca (doc 06 §5).
type LightController struct {
	Schedule       *resources.DaySchedule
	CommonLights   *resources.LightSet
	SpecialLights  *resources.LightSet
	CommonScatter  *resources.ScatterSet
	SpecialScatter *resources.ScatterSet
	// BlendWeather makes Rain / Snow blend in over 60 game minutes at weight
	// Percentage/100 (lighting_weather.go); off, the weather stage snaps.
	BlendWeather bool
	wb           weatherBlend
}

// DefaultLightState returns a clean daylight fallback when no .day/.lgt files
// are loaded.
func DefaultLightState() ActiveLightState {
	dir := sunDirFromAngles(45, 75)
	return ActiveLightState{
		StageName:     "Default_Day",
		SunDirection:  dir,
		SunColor:      [3]float32{0.95, 0.92, 0.85},
		AmbientColor:  [3]float32{0.35, 0.38, 0.44},
		SkyTint:       [3]float32{0.55, 0.72, 0.92},
		FogColor:      [3]float32{0.68, 0.76, 0.86},
		FogStart:      1200,
		FogEnd:        4096,
		HeightFogBase: -200,
		HeightFogDens: 0.0,
		ShadowAlpha:   0.5,
		Scatter: ScatterUniforms{
			Enabled:            false,
			TerrainReflectance: [3]float32{0.8, 0.8, 0.8},
			SunDirection:       dir,
			SunColor:           [3]float32{0.95, 0.92, 0.85},
		},
	}
}

// Evaluate computes the active light state for the given in-game minute
// (0..1440+) and weather override.
//
// VERDICT (ghidra h7 section 1.4, re-decompiled FUN_004A7F70 / 0x4B21A0 /
// 0x4A5630): both earlier answers are right for different paths.
//   - 0x4A5630 (single caller 0x659550: mission load / time set) picks the last
//     schedule entry with start <= now and copies that stage wholesale
//     (0x42E160, 99 dwords): a hard snap. See EvaluateSnap.
//   - 0x4A7F70 (per frame, called from 0x5634E0) is the runtime path. When the
//     clock crosses an entry (entry id +0, start time +2, duration +6) it calls
//     0x4B21A0(stage, duration), which stores per-field deltas
//     (target - current) / duration and a timer (+0x324) = duration; every
//     frame values advance by min(timer, elapsedGameMinutes) * delta (linear,
//     colour/direction/fog fields of the .lgt lights and .sca scatter data) and
//     the timer drops by the elapsed game minutes. So at runtime the stage
//     changes linearly from the PREVIOUS stage's values to the new one over
//     `Duration` minutes starting at the stage's start time, then holds.
//
// Evaluate reproduces that stateless runtime behaviour:
// t = clamp((minute - start) / duration), blend(prev stage, current stage, t);
// duration <= 0 snaps. r.SmoothLightStages is retained for config
// compatibility; the transition is always applied (it is the original's
// behaviour, not an enhancement).
func (lc *LightController) Evaluate(minute float32, weather WeatherOverride, r rules.Rules) ActiveLightState {
	_ = r
	return lc.EvaluateWith(minute, weather, "")
}

// EvaluateWith is Evaluate while the day path shows the held stage `forced`
// ("" for the day blend): a weather blend starts from that stage.
func (lc *LightController) EvaluateWith(minute float32, weather WeatherOverride, forced string) ActiveLightState {
	if lc != nil && lc.BlendWeather && lc.Schedule != nil {
		lc.stepWeather(minute, weather, forced)
		var st ActiveLightState
		if lc.wb.on {
			st = lc.blendValue()
		} else {
			st = lc.base(minute, forced)
		}
		if weather == WeatherLightning {
			// i58 Q9: the Lightning stage swaps only the scatter record (fog /
			// clear colour 0x614760, sky 0x5EBAC0); sun and ambient stay.
			return lc.withLightningScatter(st)
		}
		return st
	}
	if weather == WeatherLightning {
		return lc.withLightningScatter(lc.dayEvaluate(minute))
	}
	if weather != WeatherNone {
		if st, ok := lc.resolveStage(weather.StageName(), true); ok {
			return st
		}
	}
	return lc.dayEvaluate(minute)
}

// dayEvaluate is the stateless day-cycle blend of Evaluate (no weather).
func (lc *LightController) dayEvaluate(minute float32) ActiveLightState {
	if lc == nil || lc.Schedule == nil || len(lc.Schedule.Stages) == 0 {
		return DefaultLightState()
	}
	stages := lc.Schedule.Stages
	idx := lc.scheduleIndex(minute)
	cur := lc.stageByIndex(idx)
	if len(stages) < 2 {
		return cur
	}
	dur := stages[idx].Duration
	if dur <= 0 {
		return cur
	}
	t := (minute - stages[idx].StartTime) / dur
	if t >= 1 {
		return cur
	}
	if t < 0 {
		t = 0
	}
	prev := lc.stageByIndex((idx + len(stages) - 1) % len(stages))
	return lerpLightState(prev, cur, t)
}

// withLightningScatter replaces the fog colour and scatter constants of st
// by those of the special.lgt "Lightning" stage (unchanged when absent).
func (lc *LightController) withLightningScatter(st ActiveLightState) ActiveLightState {
	if lc == nil {
		return st
	}
	if ls, ok := lc.resolveStage(WeatherLightning.StageName(), true); ok {
		st.FogColor, st.Scatter = ls.FogColor, ls.Scatter
		if ls.scHave {
			st.fogAlt, st.fogRaw, st.fogDir = true, ls.scRaw, ls.LightDir
		}
	}
	return st
}

// EvaluateSnap is the 0x4A5630 path (mission load / time jump): the stage of
// the last schedule entry whose start time <= minute, no interpolation.
func (lc *LightController) EvaluateSnap(minute float32, weather WeatherOverride) ActiveLightState {
	if weather == WeatherLightning {
		return lc.withLightningScatter(lc.EvaluateSnap(minute, WeatherNone))
	}
	if weather != WeatherNone {
		if st, ok := lc.resolveStage(weather.StageName(), true); ok {
			return st
		}
	}
	if lc == nil || lc.Schedule == nil || len(lc.Schedule.Stages) == 0 {
		return DefaultLightState()
	}
	return lc.stageByIndex(lc.scheduleIndex(minute))
}

// scheduleIndex is the 0x4A5630 loop: last entry with StartTime <= minute
// (entry 0 if none).
func (lc *LightController) scheduleIndex(minute float32) int {
	idx := 0
	for i, s := range lc.Schedule.Stages {
		if s.StartTime <= minute {
			idx = i
		}
	}
	return idx
}

func (lc *LightController) stageByIndex(idx int) ActiveLightState {
	name := lc.Schedule.Stages[idx].Name
	st, ok := lc.resolveStage(name, false)
	if !ok {
		st = DefaultLightState()
		st.StageName = name
	}
	return st
}

// EvaluateNamedStage directly resolves a named light stage (e.g. "Normal_12",
// "Special_Night_1", "Rain") without consulting the time schedule.
func (lc *LightController) EvaluateNamedStage(name string) (ActiveLightState, bool) {
	if lc == nil || strings.TrimSpace(name) == "" {
		return DefaultLightState(), false
	}
	if st, ok := lc.resolveStage(name, false); ok {
		return st, true
	}
	return lc.resolveStage(name, true)
}

func (lc *LightController) resolveStage(name string, preferSpecial bool) (ActiveLightState, bool) {
	var lights []resources.LightEntry
	var foundLight bool
	lookupLight := func(set *resources.LightSet) {
		if foundLight || set == nil {
			return
		}
		if e, ok := set.ByStage[name]; ok && len(e) > 0 {
			lights, foundLight = e, true
			return
		}
		for k, e := range set.ByStage {
			if strings.EqualFold(k, name) && len(e) > 0 {
				lights, foundLight = e, true
				return
			}
		}
	}

	var scatter resources.ScatterStage
	var foundScatter bool
	lookupScatter := func(set *resources.ScatterSet) {
		if foundScatter || set == nil {
			return
		}
		if s, ok := set.ByStage[name]; ok {
			scatter, foundScatter = s, true
			return
		}
		for k, s := range set.ByStage {
			if strings.EqualFold(k, name) {
				scatter, foundScatter = s, true
				return
			}
		}
	}

	if preferSpecial {
		lookupLight(lc.SpecialLights)
		lookupLight(lc.CommonLights)
		lookupScatter(lc.SpecialScatter)
		lookupScatter(lc.CommonScatter)
	} else {
		lookupLight(lc.CommonLights)
		lookupLight(lc.SpecialLights)
		lookupScatter(lc.CommonScatter)
		lookupScatter(lc.SpecialScatter)
	}

	if !foundLight && !foundScatter {
		return DefaultLightState(), false
	}

	st := DefaultLightState()
	st.StageName = name

	haveAmbient := false
	for _, l := range lights {
		if !l.IsOn {
			continue
		}
		c := normalizeColorRGB(l.Red, l.Green, l.Blue)
		switch l.Type {
		case resources.LightAmbient:
			// h7 section 3: ambient lights are summed (byte add, clamp 255) into RS AMBIENT.
			if haveAmbient {
				for i := range c {
					c[i] = min(1, st.AmbientColor[i]+c[i])
				}
			}
			haveAmbient = true
			st.AmbientColor = c
		case resources.LightDirectional:
			st.SunColor = c
			st.SunDirection = sunDirFromAngles(l.HDir, l.VDir)
			st.ShadowLight = true
		}
	}

	// Derive shadow alpha from directional light magnitude (doc 06 §7: 0x80 base
	// scaled by light intensity so night shadows are softer than noon shadows).
	mag := float32(math.Sqrt(float64(
		st.SunColor[0]*st.SunColor[0]+
			st.SunColor[1]*st.SunColor[1]+
			st.SunColor[2]*st.SunColor[2],
	))) / float32(math.Sqrt(3))
	st.ShadowAlpha = clampF32(0.25+0.35*mag, 0.15, 0.55)

	if foundScatter {
		if v := mgl32.Vec3(scatter.Direction); v.Len() > 0 {
			v = v.Normalize()
			st.LightDir = [3]float32{v[0], v[1], v[2]}
		}
		st.scHave = true
		st.scRaw = [scRawN]float32{scatter.Red, scatter.Green, scatter.Blue, scatter.Rayleigh, scatter.Mie,
			scatter.Inscattering, scatter.G, scatter.DistanceModifier}
		st.Scatter = buildScatterUniforms(scatter, st.SunDirection)
		// Fog / clear colour 0x614760 from the stage S block; the renderer
		// re-evaluates it per view with the camera forward (ViewFogColor).
		st.FogColor = scatterFogColor(st.scRaw, st.LightDir, [3]float32{})
		st.SkyTint = st.FogColor
	} else {
		st.FogColor = [3]float32{
			clampF32(st.AmbientColor[0]*0.7+st.SunColor[0]*0.3, 0.04, 1.0),
			clampF32(st.AmbientColor[1]*0.7+st.SunColor[1]*0.3, 0.04, 1.0),
			clampF32(st.AmbientColor[2]*0.7+st.SunColor[2]*0.3, 0.06, 1.0),
		}
		st.SkyTint = st.FogColor
	}

	return st, true
}

// buildScatterUniforms fills the scatter.nvo constants of 0x61D240 from a
// .sca stage. The Go shader (glslScatterFunc) is not a port of scatter.nvo:
// the original links it for planes with flag 0x40 (plane +0x100, set by
// 0x5D6E20 for sky / clouds; FACTS i38#3.1) and shades oD0 = exp2(-beta * eye z * c0.w) * reflectance *
// sun * 100 and oD1 = inscatter * c_term_multpliers.y * sun * 100, with c0.w
// a shared constant whose writer is not traced; the port applies it to the
// terrain with its own distance scale. So TermMultipliers (.x inscattering,
// .y distance scale) and TerrainReflectance keep the port's values, not the
// [C] c_term_multpliers = (0, Inscattering, 0, 0) and c_terrain_reflectance
// = S+0x00 (defaults 0.0138, 0.0113, 0.008; FACTS i30c#Gap 7, i72 Q5).
func buildScatterUniforms(sc resources.ScatterStage, fallbackDir [3]float32) ScatterUniforms {
	// Betas of the scatter.nvo constants 0x61D240 from the 0x617EE0 stage
	// defaults S+0x0C / +0x18 / +0x24 [C: FACTS i30c#Gap 7, i72 Q5]:
	// b1 = S0C*Rayleigh*100, b2 = (S18+S24)*Mie*100,
	// beta1+beta2 = (b1+b2)*DistanceModifier, beta'1 = S0C*Rayleigh*5.9683104,
	// beta'2 = S18*Mie*7.957747. c_one_over_beta1_plus_beta2 is 1/(b1+b2),
	// without DistanceModifier [C dq 0x61D240].
	var b1, b2, bSum, oneOver, bDash1, bDash2 [3]float32
	for i := 0; i < 3; i++ {
		b1[i] = scatterRayleighBeta[i] * (sc.Rayleigh * scatterIntensity)
		b2[i] = (scatterMieBeta[i] + scatterMieBeta2[i]) * (sc.Mie * scatterIntensity)
		bSum[i] = (b1[i] + b2[i]) * sc.DistanceModifier
		if b := b1[i] + b2[i]; b != 0 {
			oneOver[i] = 1.0 / b
		}
		bDash1[i] = scatterRayleighBeta[i] * (scatterRayleighDash * sc.Rayleigh)
		bDash2[i] = scatterMieBeta[i] * (scatterMieDash * sc.Mie)
	}
	g := sc.G // c_f_hg = (1-g^2, 1+g, 2g), g not clamped (0x61D240)
	sunDir := fallbackDir
	dLen := float32(math.Sqrt(float64(
		sc.Direction[0]*sc.Direction[0] +
			sc.Direction[1]*sc.Direction[1] +
			sc.Direction[2]*sc.Direction[2],
	)))
	if dLen > 1e-4 {
		sunDir = [3]float32{sc.Direction[0] / dLen, sc.Direction[1] / dLen, sc.Direction[2] / dLen}
	}
	// c_sun_color = S+0x3C..+0x44, the stage Red / Green / Blue as read
	// (no rescale, no clamp, no fallback) [C dq 0x61D240, FACTS i72 Q5];
	// its w = S+0x48 = 100.0 is not uploaded (see above).
	sunCol := [3]float32{sc.Red, sc.Green, sc.Blue}
	return ScatterUniforms{
		Enabled:            true,
		Beta1PlusBeta2:     bSum,
		BetaDash1:          bDash1,
		BetaDash2:          bDash2,
		OneOverBeta:        oneOver,
		HG:                 [3]float32{1 - g*g, 1 + g, 2 * g},
		TermMultipliers:    [3]float32{sc.Inscattering, 0.0004, 1.0},
		SunColor:           sunCol,
		SunDirection:       sunDir,
		TerrainReflectance: [3]float32{0.85, 0.85, 0.85},
	}
}

// sunDirFromAngles converts .lgt HDir/VDir (degrees) to a unit vector pointing
// FROM the surface TOWARD the sun in Z-up world space (doc 06 §5: VDir 45 at
// 06:00 -> 90 at noon -> 135 at 18:00).
func sunDirFromAngles(hDirDeg, vDirDeg float32) [3]float32 {
	h := float64(hDirDeg) * math.Pi / 180.0
	v := float64(vDirDeg) * math.Pi / 180.0
	// At VDir=90° (noon), sin(v)=1 (sun overhead +Z), cos(v)=0.
	// At VDir=45° (morning), sun is low in the sky along +HDir; at 135° along -HDir.
	elev := math.Sin(v)
	horiz := math.Cos(v)
	vec := mgl32.Vec3{
		float32(math.Cos(h) * horiz),
		float32(math.Sin(h) * horiz),
		float32(elev),
	}
	if vec.Len() < 1e-5 {
		return [3]float32{0, 0, 1}
	}
	vec = vec.Normalize()
	return [3]float32{vec[0], vec[1], vec[2]}
}

// normalizeColorRGB handles both [0..1] float colors and [0..255] byte-range
// colors encountered across .lgt and .sca files.
func normalizeColorRGB(r, g, b float32) [3]float32 {
	if r > 1.0 || g > 1.0 || b > 1.0 {
		r /= 255.0
		g /= 255.0
		b /= 255.0
	}
	return [3]float32{clampF32(r, 0, 1), clampF32(g, 0, 1), clampF32(b, 0, 1)}
}

func lerpLightState(a, b ActiveLightState, t float32) ActiveLightState {
	lerp3 := func(x, y [3]float32) [3]float32 {
		return [3]float32{
			x[0] + (y[0]-x[0])*t,
			x[1] + (y[1]-x[1])*t,
			x[2] + (y[2]-x[2])*t,
		}
	}
	lerp1 := func(x, y float32) float32 { return x + (y-x)*t }

	sunDir := lerp3(a.SunDirection, b.SunDirection)
	if v := mgl32.Vec3(sunDir); v.Len() > 1e-5 {
		v = v.Normalize()
		sunDir = [3]float32{v[0], v[1], v[2]}
	}

	out := ActiveLightState{
		StageName:     a.StageName + "->" + b.StageName,
		SunDirection:  sunDir,
		SunColor:      lerp3(a.SunColor, b.SunColor),
		AmbientColor:  lerp3(a.AmbientColor, b.AmbientColor),
		SkyTint:       lerp3(a.SkyTint, b.SkyTint),
		FogColor:      lerp3(a.FogColor, b.FogColor),
		FogStart:      lerp1(a.FogStart, b.FogStart),
		FogEnd:        lerp1(a.FogEnd, b.FogEnd),
		HeightFogBase: lerp1(a.HeightFogBase, b.HeightFogBase),
		HeightFogDens: lerp1(a.HeightFogDens, b.HeightFogDens),
		ShadowAlpha:   lerp1(a.ShadowAlpha, b.ShadowAlpha),
		Scatter: ScatterUniforms{
			Enabled:            a.Scatter.Enabled || b.Scatter.Enabled,
			Beta1PlusBeta2:     lerp3(a.Scatter.Beta1PlusBeta2, b.Scatter.Beta1PlusBeta2),
			BetaDash1:          lerp3(a.Scatter.BetaDash1, b.Scatter.BetaDash1),
			BetaDash2:          lerp3(a.Scatter.BetaDash2, b.Scatter.BetaDash2),
			OneOverBeta:        lerp3(a.Scatter.OneOverBeta, b.Scatter.OneOverBeta),
			HG:                 lerp3(a.Scatter.HG, b.Scatter.HG),
			TermMultipliers:    lerp3(a.Scatter.TermMultipliers, b.Scatter.TermMultipliers),
			SunColor:           lerp3(a.Scatter.SunColor, b.Scatter.SunColor),
			SunDirection:       sunDir,
			TerrainReflectance: lerp3(a.Scatter.TerrainReflectance, b.Scatter.TerrainReflectance),
		},
		LightDir:    lerp3(a.LightDir, b.LightDir),
		ShadowLight: a.ShadowLight || b.ShadowLight,
		scHave:      a.scHave || b.scHave,
	}
	for i := range out.scRaw {
		out.scRaw[i] = lerp1(a.scRaw[i], b.scRaw[i])
	}
	return out
}

func clampF32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// Scatter stage constants (0x617EE0 defaults, 0x614760 / 0x61D240) [C: i72 Q5].
var (
	scatterRayleighBeta = [3]float32{6.95e-6, 1.18e-5, 2.44e-5} // S+0x0C
	scatterMieBeta      = [3]float32{2.0e-5, 3.0e-5, 4.0e-5}    // S+0x18
	scatterMieBeta2     = [3]float32{3.7e-5, 4.4e-5, 6.5e-5}    // S+0x24
)

const (
	scatterIntensity    = 100.0     // S+0x48, the loader's constant 0x42C80000 (never interpolated)
	scatterRayleighDash = 5.9683104 // 0x9D9D38
	scatterMieDash      = 7.957747  // 0x9D9D34
	fogScatterDistance  = 2000      // int global 0xA19174 (fimul, no writer)
)

// scatterFogColor is the fog / clear colour of 0x614760 for the stage block
// S given as raw .sca parameters (R, G, B, Rayleigh, Mie, Inscattering, G,
// DistanceModifier = S+0x3C..+0x44, +0x4C..+0x5C), the sun direction S+0x30
// and the camera forward vector (flattened to z = 0 and normalised) [C: i72 Q5]:
//
//	ext   = (S0C*(Rayleigh*100) + (S18+S24)*(Mie*100)) * DistanceModifier
//	phase = S0C*(5.9683104*Rayleigh)*(c^2+1) + S18*(7.957747*Mie)*(1-g^2)/pow(2gc+1+g, 1.5)
//	col_i = (1-exp(-ext_i*2000))/ext_i * RGB_i * phase_i * Inscattering * 100
//
// with c = dot(forward, S+0x30); each byte is 255 when col*255 > 255, the
// truncation when >= 0, else 0 (NaN included).
func scatterFogColor(raw [scRawN]float32, sunDir, forward [3]float32) [3]float32 {
	v := [3]float32{forward[0], forward[1], 0}
	if l := float32(math.Sqrt(float64(v[0]*v[0] + v[1]*v[1]))); l > 0 {
		v[0], v[1] = v[0]/l, v[1]/l
	}
	c := v[0]*sunDir[0] + v[1]*sunDir[1] + v[2]*sunDir[2]
	ray, mie := raw[scRawRayleigh], raw[scRawMie]
	g := float64(raw[scRawPhaseG])
	hg := (1 - g*g) / math.Pow(2*g*float64(c)+1+g, 1.5)
	scale := float64(raw[scRawInscatter]) * scatterIntensity
	var out [3]float32
	for i := 0; i < 3; i++ {
		bR := scatterRayleighBeta[i] * (ray * scatterIntensity)
		bM := (scatterMieBeta[i] + scatterMieBeta2[i]) * (mie * scatterIntensity)
		ext := float64((bR + bM) * raw[scRawDistMod])
		bR1 := float64(scatterRayleighBeta[i] * (scatterRayleighDash * ray))
		bM1 := float64(scatterMieBeta[i] * (scatterMieDash * mie))
		phase := bR1*(float64(c)*float64(c)+1) + bM1*hg
		col := (1 - math.Exp(-ext*fogScatterDistance)) / ext * float64(raw[scRawR+i]) * phase * scale
		b := col * 255
		switch {
		case b > 255:
			out[i] = 1
		case b >= 0:
			out[i] = float32(int32(b)) / 255
		}
	}
	return out
}

// ViewFogColor is the fog and clear colour of a view looking along forward:
// 0x614760 evaluated from the live S block (the Lightning record while the
// Lightning stage is applied). States without a scatter stage keep FogColor.
func (st ActiveLightState) ViewFogColor(forward [3]float32) [3]float32 {
	if st.fogAlt {
		return scatterFogColor(st.fogRaw, st.fogDir, forward)
	}
	if !st.scHave {
		return st.FogColor
	}
	return scatterFogColor(st.scRaw, st.LightDir, forward)
}
