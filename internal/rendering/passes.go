package rendering

// Per-pass material tables of the original engine (ghidra h7-render-passes
// section 2). The original has no separate particle/sky/UI pipelines: every
// one is a plane whose material words are written by its creating code. Each
// constructor below documents the creator address. Material.Layer is the
// pass key (+0x40).

// Blend pairs of the shipped particle scripts (SourceBlending/DestBlending
// D3DBLEND numbers, 266 files): 5/2 additive (191), 5/6 alpha (53), 5/7
// dest-alpha (22).
var ParticleBlendPairs = [][2]uint32{{5, 2}, {5, 6}, {5, 7}}

// CustomRS builds the 0x1000N custom blend RS (src | dst<<4).
func CustomRS(src, dst uint32) uint32 { return RSCustomBlend | src&0xF | (dst&0xF)<<4 }

// ParticleMaterial is a quad-emitter material (0x67FAF0): custom RS (no
// light, Z test, Z write off), combine 0x20000, pass 2.
func ParticleMaterial(src, dst uint32) Material {
	return Material{RS: CustomRS(src, dst), Combine: 0x20000, Layer: PassTransparent}
}

// ParticleModelMaterial is the material 0x681070 writes into every
// material of a model particle (IsSmo) actor: RS src | 0x10000 | dst << 4,
// combine seq +0x12C | 0x20000 | seq +0x130, pass key 2; the flags word is
// left as loaded. Both sequence words are the ColorOp / AlphaOp keys, zeroed
// by the sequence constructor 0x67EF90 and set by no shipped script (the
// port's parser has no such keys), so the combine is 0x20000: colour and
// alpha MOD(TEX, DIFF).
func ParticleModelMaterial(src, dst uint8) Material {
	return Material{RS: CustomRS(uint32(src), uint32(dst)), Combine: CombineAlphaTexture, Layer: PassTransparent}
}

// ApplyParticleModel writes the model-particle material and the particle
// colour rgba (the actor colour 0x5E95B0) onto the planes of one particle
// model. The custom RS draws unlit, without alpha test and blended with
// (src, dst); the combine word goes onto the plane (RenderPlane.Combine), so
// the standard shader takes its stage-0 operations from it: 0x20000 is
// colour and alpha MOD(TEX, DIFF).
func ApplyParticleModel(planes []RenderPlane, src, dst uint8, rgba [4]uint8) {
	m := ParticleModelMaterial(src, dst)
	st, _ := DecodeRS(m.RS)
	col := [4]float32{float32(rgba[0]) / 255, float32(rgba[1]) / 255, float32(rgba[2]) / 255, float32(rgba[3]) / 255}
	for i := range planes {
		p := &planes[i]
		p.Diffuse = col
		p.Transparent = m.Layer == PassTransparent
		p.Unlit = !st.Lighting
		p.AlphaTest = st.AlphaTest
		p.Blend = [2]uint8{src, dst}
		p.Combine = m.Combine
	}
}

// ParticleAdditive, ParticleAlpha, ParticleDestAlpha are the three shipped
// pairs (RS 0x10025, 0x10065, 0x10075).
func ParticleAdditive() Material  { return ParticleMaterial(5, 2) }
func ParticleAlpha() Material     { return ParticleMaterial(5, 6) }
func ParticleDestAlpha() Material { return ParticleMaterial(5, 7) }

// CloudMaterial is cloud layer 1/2 (0x458720): RS 0x10, texture-effect
// combine, soft alpha ref (0x100), pass 2.
func CloudMaterial(effectID uint32) Material {
	return Material{RS: RSAlphaNoZ, Combine: CombineTexEffectBase | effectID, Flags: FlagSoftAlpha, Layer: PassTransparent}
}

// SkyMaterial is the sky mesh/box (0x49AE00): RS 2, combine 0x10 (shader sky)
// or 1, pass 1.
func SkyMaterial(shaderSky bool) Material {
	c := uint32(CombineSingle)
	if shaderSky {
		c = 0x10
	}
	return Material{RS: RSOverlay, Combine: c, Layer: PassOpaque}
}

// SunMoonMaterial is the sun/moon billboard (0x4A7980/0x4A7BA0): RS 4,
// combine 0x20002, pass 1.
func SunMoonMaterial() Material {
	return Material{RS: RSAdditiveGlow, Combine: 0x20002, Layer: PassOpaque}
}

// LensFlareMaterial is a lens-flare sprite (0x6628A0): RS 4, combine 0x10033,
// filter 0 (LINEAR), pass 1.
func LensFlareMaterial() Material {
	return Material{RS: RSAdditiveGlow, Combine: 0x10033, Layer: PassOpaque}
}

// SlashTrailMaterial is the weapon slash ribbon (0x687CC0): RS 7, combine 1,
// flags cull NONE | soft alpha (0x102), pass 2.
func SlashTrailMaterial() Material {
	return Material{RS: RSUnlitAdd, Combine: CombineSingle, Flags: FlagSoftAlpha | FlagCullNone, Layer: PassTransparent}
}

// MarkerMaterial is an order/target marker billboard (0x42A050): RS 3,
// combine 0x20021, pass 2.
func MarkerMaterial() Material {
	return Material{RS: RSUIBlend, Combine: 0x20021, Layer: PassTransparent}
}

// GlowMaterial is a hit/torch glow decal (0x486720): RS 0xB, combine 1,
// soft alpha, pass 2.
func GlowMaterial() Material {
	return Material{RS: RSAddNoZ, Combine: CombineSingle, Flags: FlagSoftAlpha, Layer: PassTransparent}
}

// LightningFlashMaterial is the thunder flash billboard (0x68BBB0): RS 0x11,
// combine 1, pass 2.
func LightningFlashMaterial() Material {
	return Material{RS: RSAddNoZ2, Combine: CombineSingle, Layer: PassTransparent}
}

// HealthBarMaterial is the overhead bar (0x520270/0x46BA20): RS 6, combine
// 0x20000, pass 1. The frame draws with ZBIAS 1 (flags 0x10).
func HealthBarMaterial(frame bool) Material {
	m := Material{RS: RSUnlitAlpha, Combine: CombineAlphaTexture, Layer: PassOpaque}
	if frame {
		m.Flags = 1 << FlagZBiasShift
	}
	return m
}

// UIImageMaterial is a 2D image quad (FUN_00632A70): RS 3, combine
// 0x10000 | colour | alpha<<4 (default colour SEL1(tex)=0x2... see tables),
// POINT filter for index 0, pass 2. ci/ai/fi index the en2d tables.
func UIImageMaterial(rs uint32, ci, ai, fi int) Material {
	colourTbl := [5]uint32{2, 1, 0, 3, 4}
	alphaTbl := [5]uint32{0x20, 0x10, 0x00, 0x30, 0x40}
	filterTbl := [7]uint32{1, 0, 0, 0, 0, 0, 0}
	return Material{
		RS:      rs,
		Combine: colourTbl[ci%5] | 0x10000 | alphaTbl[ai%5],
		Filter:  filterTbl[fi%7],
		Layer:   PassTransparent,
	}
}

// UIDefaultMaterial is the default widget image: RS 3, ci 0, ai 2 -> combine
// 0x10002, POINT filter.
func UIDefaultMaterial() Material { return UIImageMaterial(RSUIBlend, 0, 2, 0) }

// UITextMaterial is a glyph quad (0x6360F0/0x636FF0): RS 6, combine 0x20000
// (or 0x20001 for alpha-only fonts), pass 1.
func UITextMaterial(alphaOnlyFont, softAlpha bool) Material {
	m := Material{RS: RSUnlitAlpha, Combine: 0x20000, Layer: PassOpaque}
	if alphaOnlyFont {
		m.Combine = 0x20001
	}
	if softAlpha {
		m.Flags = FlagSoftAlpha
	}
	return m
}

// CursorMaterial is the mouse cursor quad (0x71BF10): RS 3, combine 0x10002,
// pass 2.
func CursorMaterial() Material {
	return Material{RS: RSUIBlend, Combine: 0x10002, Layer: PassTransparent}
}

// --- Frame setup (FUN_00614760, h7 section 1.1) ---

const (
	// ClearDepth and ClearStencil are the per-frame Clear values.
	ClearDepth   float32 = 1.0
	ClearStencil int32   = 0
	// ShadowLightClearStencil is the stencil clear of the per-light shadow
	// pass 0x5F0F80 (0x5F1637); the other shadow paths clear to 0.
	ShadowLightClearStencil int32 = 1
)

// PolygonOffsetForZBias maps a D3D8 ZBIAS (0..3) to GL (factor, units).
// Negative values move toward the camera.
func PolygonOffsetForZBias(zbias int) (enabled bool, factor, units float32) {
	if zbias <= 0 {
		return false, 0, 0
	}
	n := float32(zbias)
	return true, -n, -n
}

// SetPolygonOffset applies (and caches) a polygon offset.
func (s *StateCache) SetPolygonOffset(enabled bool, factor, units float32) {
	st := [3]float32{b2f(enabled), factor, units}
	if s.validPoly && s.poly == st {
		s.RedundantSkipped++
		return
	}
	s.validPoly = true
	s.poly = st
	s.dev.SetPolygonOffset(enabled, factor, units)
}

func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// SetZBias applies a D3D ZBIAS value through the polygon offset.
func (s *StateCache) SetZBias(zbias int) {
	on, f, u := PolygonOffsetForZBias(zbias)
	s.SetPolygonOffset(on, f, u)
}

// --- Fog and clip distances (FUN_005634E0, FUN_005C0460, h7 section 1.3) ---

// Mission view near plane and the far-plane margin behind the fog end.
const (
	MissionNearPlane float32 = 4.0
	FogFarMargin     float32 = 200
)

// FogDistance is the per-frame fog state machine of FUN_005634E0.
type FogDistance struct {
	ViewDist float32 // D: view-distance option
	End      float32 // E: current fog end (init 4096)
	Start    float32
	LOD      float32 // E/4
	Far      float32 // far clip: min(D, E+200) while clamped
	// ClampFar mirrors view+0x5C (set to 1 in mission init).
	ClampFar bool
}

// NewFogDistance returns the mission-start state (start 900, end 4096).
func NewFogDistance(viewDist float32) *FogDistance {
	f := &FogDistance{ViewDist: viewDist, End: 4096, Start: 900, ClampFar: true}
	f.Far = f.farClip()
	return f
}

func (f *FogDistance) farClip() float32 {
	far := f.ViewDist
	if f.ClampFar && f.End+FogFarMargin < far {
		far = f.End + FogFarMargin
	}
	return far
}

// Update advances the state one frame. stageFog is F (fog distance of the
// light stage), minute the game minute, weather whether rain/snow is
// active, frameMS the frame time in milliseconds.
func (f *FogDistance) Update(stageFog, minute float32, weather bool, frameMS float32) {
	night := minute > 1080 || minute <= 360
	t := stageFog
	if night {
		t *= 0.7
	}
	if weather {
		t *= 0.7
	}
	target := t
	if f.ViewDist-FogFarMargin < target {
		target = f.ViewDist - FogFarMargin
	}
	// The original moves E by clamp(frame ms, 20, 50)/1000*500 per frame while
	// |E-target| > 100, so above 50 fps it eases faster and stops anywhere
	// inside the dead band. The port moves 500 units per second of real frame
	// time (capped at 50 ms per frame as the original) and stops exactly on the
	// dead band edge, so the ease is the same at any frame length [PORT].
	if d := f.End - target; d > 100 || d < -100 {
		ms := frameMS
		if ms < 0 {
			ms = 0
		}
		if ms > 50 {
			ms = 50
		}
		step := ms / 1000 * 500
		if d < 0 {
			step = min(step, -d-100)
			f.End += step
		} else {
			step = min(step, d-100)
			f.End -= step
		}
	}
	if f.ClampFar && f.End > f.ViewDist-FogFarMargin {
		f.End = f.ViewDist - FogFarMargin
	}
	start := float32(900)
	if f.End < 2000 {
		start = 900 - (2000-f.End)*0.5
		if start < 1 {
			start = 1
		}
	}
	if night {
		start *= 0.8
	}
	if weather {
		start *= 0.8
	}
	if start < 1 {
		start = 1
	}
	f.Start = start
	f.LOD = f.End / 4
	// TODO(ghidra h7 1.3): the original rewrites far only when it moves >= 1.
	if nf := f.farClip(); nf-f.Far >= 1 || f.Far-nf >= 1 {
		f.Far = nf
	}
}
