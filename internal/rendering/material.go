package rendering

import (
	"strings"

	"joanofarc/internal/platform"
)

// This file mirrors the en3d\sysen material record of the original engine
// (docs/ghidra/g7-render.md Q5.4): four words per material (RS mode +0x38,
// combine mode +0x34, filter mode +0x3C, flags +0x20) that select the D3D8
// render states / texture-stage setup. The tables below hold the exact D3D8
// semantics; ApplyRS maps the render-state part onto the GL state cache and
// the combine/filter parts are consumed by shader permutations and sampler
// setup.

// D3D8 constants used by the tables (D3DRS/D3DTSS enum values).
const (
	D3DBlendZero         = 1
	D3DBlendOne          = 2
	D3DBlendSrcAlpha     = 5
	D3DBlendDestAlpha    = 7
	D3DBlendInvSrcAlpha  = 6
	D3DCmpLess           = 2
	D3DCmpLessEqual      = 4
	D3DCmpGreater        = 5
	D3DCmpGreaterEqual   = 7
	D3DCmpAlways         = 8
	D3DStencilKeep       = 1
	D3DStencilReplace    = 3
	D3DStencilIncrSat    = 4
	D3DStencilDecrSat    = 5
	D3DCullNone          = 1
	D3DCullCW            = 2
	D3DCullCCW           = 3
	D3DTopDisable        = 1
	D3DTopSelectArg1     = 2
	D3DTopSelectArg2     = 3
	D3DTopModulate       = 4
	D3DTopModulate2X     = 5
	D3DTopModulate4X     = 6
	D3DTopAdd            = 7
	D3DTopAddSigned      = 8
	D3DTopAddSmooth      = 11
	D3DTopBlendDiffAlpha = 12
	D3DTopBlendTexAlpha  = 13
	D3DTopBumpEnvMap     = 22
	D3DTopBumpEnvMapLum  = 23
	D3DTopDotProduct3    = 24
	D3DTopLerp           = 26
)

// Original device defaults (0x5F8110).
const (
	// AlphaRefDefault is ALPHAREF 0x80 with ALPHAFUNC GREATEREQUAL.
	AlphaRefDefault = 0x80
	// AlphaRefSoft is ALPHAREF 4, selected by material flags bits 8..11 == 1
	// (fading actors, water).
	AlphaRefSoft = 4
	// SpecularPower is the material specular power set by AM1/SMO tag 2.
	SpecularPower = 50.0
	// ShadowQuadAlpha is the diffuse alpha (0x80) of the full-screen shadow quad.
	ShadowQuadAlpha = 0x80
	// ShadowZBias is the ZBIAS applied to shadow volume draws (0x5F1D05).
	ShadowZBias = 1
)

// Render-state modes (material +0x38).
const (
	RSOpaqueLit     = 0
	RSAlphaLit      = 1 // water, fading actors, alpha-texture objects
	RSOverlay       = 2
	RSUIBlend       = 3
	RSAdditiveGlow  = 4
	RSUnlitOpaque   = 5
	RSUnlitAlpha    = 6
	RSUnlitAdd      = 7
	RSDot3Opaque    = 8
	RSDot3Alpha     = 9
	RSEMBMWater     = 10
	RSAddNoZ        = 0xB
	RSTransparent   = 0xC
	RSShadowVolume  = 0xD
	RSShadowQuad    = 0xE
	RSAlphaNoZ      = 0x10
	RSAddNoZ2       = 0x11
	RSSpecularA     = 0x12
	RSAlphaZNoWrite = 0x13
	RSSpecular      = 0x14
	RSCustomBlend   = 0x10000 // 0x1000N: N&0xF = src, (N>>4)&0xF = dst
)

// Combine modes (material +0x34) that matter for the Go renderer.
const (
	CombineUntextured    = 0
	CombineSingle        = 1
	CombineDot3          = 9
	CombineEMBM          = 10
	CombineEnvBump       = 0xB
	CombineSphereEnv     = 0xC // water level 1
	CombineTerrain2      = 0x12
	CombineTerrain3      = 0x13
	CombineAlphaTexture  = 0x20000
	CombineFade          = 0x20010 // fading actors, water level 2
	CombineShadowQuad    = 0x20011
	CombineMinimapMarker = 0x20022
	CombineTexEffectBase = 0x01000000 // | effect id (texteff.res)
)

// Material-flag bits (+0x20).
const (
	FlagCullMask     = 0xF
	FlagZBiasShift   = 4
	FlagAlphaRefMask = 0xF00
	FlagSoftAlpha    = 0x100
)

// Cull values (low nibble of the flags).
const (
	FlagCullCW   = 0
	FlagCullCCW  = 1
	FlagCullNone = 2
)

// Pass keys (material +0x40) compared with the scene pass number.
const (
	PassOpaque      = 1
	PassTransparent = 2
)

// InPass reports whether m is drawn in pass (FUN_00600B30: key == pass).
func (m Material) InPass(pass uint32) bool { return m.Layer == pass }

// Material is the 4-field material record of the original engine.
type Material struct {
	RS      uint32 // +0x38
	Combine uint32 // +0x34
	Filter  uint32 // +0x3C
	Flags   uint32 // +0x20
	// Layer is the +0x40 pass key: 1 draws only in the opaque pass, 2 only in
	// the transparent pass (FUN_005d0570 / FUN_00600B30, ghidra h7 section 0.1).
	Layer uint32
	// SpecPower is the material specular power (+0x10); 0 = default.
	SpecPower float32
}

// DefaultMaterial is the initial material of 0x5D52A0: combine 1, RS 0.
func DefaultMaterial() Material { return Material{Combine: CombineSingle, Layer: 1} }

// RSState is the decoded D3D8 render-state set of one RS mode.
type RSState struct {
	Lighting    bool
	ZEnable     bool
	ZWrite      bool
	Blend       bool
	SrcBlend    int // D3DBLEND
	DstBlend    int
	AlphaTest   bool
	Specular    bool // SPECULARENABLE + LOCALVIEWER
	ClampStage0 bool // stage 0 address mode CLAMP (else WRAP)
	// KeepBlend marks modes that leave the previous blend/alpha-test state
	// untouched (RS 10 alpha test, RS 0xD when device caps bit 0x80 is set).
	KeepBlend bool
}

// rsTable holds RS modes 0..0x14 (0x5F82E0). RS 0xF (SRCCOLOR/ZERO) is
// deliberately absent: no code or shipped data ever selects it (ghidra h7
// section 3), so it is unknown to DecodeRS.
var rsTable = map[uint32]RSState{
	0:    {Lighting: true, ZEnable: true, ZWrite: true},
	1:    {Lighting: true, ZEnable: true, ZWrite: true, Blend: true, SrcBlend: D3DBlendSrcAlpha, DstBlend: D3DBlendInvSrcAlpha, AlphaTest: true},
	2:    {},
	3:    {Blend: true, SrcBlend: D3DBlendSrcAlpha, DstBlend: D3DBlendInvSrcAlpha, ClampStage0: true},
	4:    {Blend: true, SrcBlend: D3DBlendSrcAlpha, DstBlend: D3DBlendOne, ClampStage0: true},
	5:    {ZEnable: true, ZWrite: true},
	6:    {ZEnable: true, ZWrite: true, Blend: true, SrcBlend: D3DBlendSrcAlpha, DstBlend: D3DBlendInvSrcAlpha, AlphaTest: true},
	7:    {ZEnable: true, ZWrite: true, Blend: true, SrcBlend: D3DBlendSrcAlpha, DstBlend: D3DBlendOne, AlphaTest: true},
	8:    {ZEnable: true, ZWrite: true},
	9:    {ZEnable: true, ZWrite: true, Blend: true, SrcBlend: D3DBlendSrcAlpha, DstBlend: D3DBlendInvSrcAlpha, AlphaTest: true},
	10:   {Lighting: true, ZEnable: true, ZWrite: true, Blend: true, SrcBlend: D3DBlendSrcAlpha, DstBlend: D3DBlendZero, KeepBlend: true},
	0xB:  {Blend: true, SrcBlend: D3DBlendSrcAlpha, DstBlend: D3DBlendOne, AlphaTest: true},
	0xC:  {ZEnable: true, Blend: true, SrcBlend: D3DBlendSrcAlpha, DstBlend: D3DBlendInvSrcAlpha},
	0xD:  {ZEnable: true, Blend: true, SrcBlend: D3DBlendZero, DstBlend: D3DBlendOne},
	0xE:  {Blend: true, SrcBlend: D3DBlendSrcAlpha, DstBlend: D3DBlendInvSrcAlpha},
	0x10: {Lighting: true, Blend: true, SrcBlend: D3DBlendSrcAlpha, DstBlend: D3DBlendInvSrcAlpha, AlphaTest: true},
	0x11: {Blend: true, SrcBlend: D3DBlendSrcAlpha, DstBlend: D3DBlendOne, AlphaTest: true},
	0x12: {Lighting: true, ZEnable: true, ZWrite: true, Specular: true},
	0x13: {ZEnable: true, Blend: true, SrcBlend: D3DBlendSrcAlpha, DstBlend: D3DBlendInvSrcAlpha, AlphaTest: true},
	0x14: {Lighting: true, ZEnable: true, ZWrite: true, Specular: true},
}

// customBlendMap is the 0xA17EE4 table: index 0 maps to ZERO, otherwise the
// index is the D3DBLEND value.
func customBlendFactor(idx uint32) int {
	idx &= 0xF
	if idx == 0 {
		return D3DBlendZero
	}
	return int(idx)
}

// DecodeRS returns the render state of an RS mode, including the custom
// 0x1000N blend form. ok is false for unknown modes.
func DecodeRS(mode uint32) (RSState, bool) {
	if mode&0xFFFF0000 == RSCustomBlend {
		n := mode & 0xFF
		return RSState{
			ZEnable: true, Blend: true,
			SrcBlend: customBlendFactor(n),
			DstBlend: customBlendFactor(n >> 4),
		}, true
	}
	st, ok := rsTable[mode]
	return st, ok
}

// AlphaRefByte returns the ALPHAREF (0..255) selected by the flags word:
// 4 when bits 8..11 == 1, else 0x80. The test is always >= ref.
func AlphaRefByte(flags uint32) int {
	if (flags&FlagAlphaRefMask)>>8 == 1 {
		return AlphaRefSoft
	}
	return AlphaRefDefault
}

// AlphaRef returns AlphaRefByte as a 0..1 shader threshold.
func AlphaRef(flags uint32) float32 { return float32(AlphaRefByte(flags)) / 255 }

// ZBias returns the ZBIAS value (0..3) from flags bits 4..7.
func ZBias(flags uint32) int { return int(flags>>FlagZBiasShift) & 0xF }

// CullFromFlags returns the D3D cull mode (1 NONE, 2 CW, 3 CCW) from the low
// nibble of the flags; mirror swaps CW/CCW (reflection render target, 0x603140).
func CullFromFlags(flags uint32, mirror bool) int {
	switch flags & FlagCullMask {
	case FlagCullCW:
		if mirror {
			return D3DCullCCW
		}
		return D3DCullCW
	case FlagCullCCW:
		if mirror {
			return D3DCullCW
		}
		return D3DCullCCW
	default:
		return D3DCullNone
	}
}

// GLBlendFactor maps a D3DBLEND value to the platform factor.
// D3DBLEND_SRCCOLOR is not mapped: RS 0xF is dead (ghidra h7 section 3).
func GLBlendFactor(d3d int) platform.BlendFactor {
	switch d3d {
	case D3DBlendZero:
		return platform.BlendZero
	case D3DBlendOne:
		return platform.BlendOne
	case D3DBlendSrcAlpha:
		return platform.BlendSrcAlpha
	case D3DBlendInvSrcAlpha:
		return platform.BlendOneMinusSrcAlpha
	case D3DBlendDestAlpha:
		return platform.BlendDstAlpha
	case 8: // INVDESTALPHA
		return platform.BlendOneMinusDstAlpha
	}
	return platform.BlendOne
}

// CullToPlatform maps a D3D cull mode to the platform cull mode. The original
// runs in a left-handed, CW-front space; the repo's GL mapping treats D3D CW
// (the default) as back-face culling.
func CullToPlatform(d3d int) platform.CullMode {
	switch d3d {
	case D3DCullCW:
		return platform.CullBack
	case D3DCullCCW:
		return platform.CullFront
	}
	return platform.CullNone
}

// ApplyRS applies the render-state mode and cull flags of m to the GL state
// cache. Unknown modes fall back to RS 0.
func (s *StateCache) ApplyRS(m Material, mirror bool) RSState {
	st, ok := DecodeRS(m.RS)
	if !ok {
		st = rsTable[0]
	}
	s.SetDepthState(st.ZEnable, st.ZWrite, platform.CompareLessEqual)
	if st.Blend {
		s.SetBlendState(true, GLBlendFactor(st.SrcBlend), GLBlendFactor(st.DstBlend))
	} else {
		s.SetBlendState(false, platform.BlendOne, platform.BlendZero)
	}
	s.SetCullState(CullToPlatform(CullFromFlags(m.Flags, mirror)))
	return st
}

// CombineKind classifies a combine word.
type CombineKind uint8

const (
	CombineClassStandard   CombineKind = iota // modes 0..0x13 (stage tables)
	CombineClassSimple                        // 0x1xxxx / 0x2xxxx st0-only forms
	CombineClassTexEffect                     // 0x01xxxxxx
	CombineClassProjective                    // 0x02xxxxxx
)

// ClassifyCombine returns the combine class, the texture-effect id (for
// texture-effect combines) and the variant (bits 16..23).
func ClassifyCombine(c uint32) (kind CombineKind, effectID, variant uint32) {
	switch {
	case c&0xFF000000 == 0x01000000:
		return CombineClassTexEffect, c & 0xFFFF, (c >> 16) & 0xFF
	case c&0xFF000000 == 0x02000000:
		return CombineClassProjective, c & 0xFF, 0
	case c&0xFFFF0000 == 0x10000 || c&0xFFFF0000 == 0x20000:
		return CombineClassSimple, 0, 0
	}
	return CombineClassStandard, 0, 0
}

// StageOp is one D3D8 texture-stage operation (op + args as D3DTA names).
type StageOp struct {
	Op         int
	Arg1, Arg2 string
}

// SimpleCombine decodes the 0x1xxxx / 0x2xxxx st0-only combine forms into
// colour and alpha operations.
func SimpleCombine(c uint32) (colour, alpha StageOp, ok bool) {
	op := func(code uint32) StageOp {
		switch code {
		case 0:
			return StageOp{D3DTopModulate, "tex", "diffuse"}
		case 1:
			return StageOp{D3DTopSelectArg2, "", "diffuse"}
		case 2:
			return StageOp{D3DTopSelectArg1, "tex", ""}
		case 3:
			return StageOp{D3DTopModulate2X, "tex", "diffuse"}
		case 4:
			return StageOp{D3DTopModulate4X, "tex", "diffuse"}
		}
		return StageOp{D3DTopModulate, "tex", "diffuse"}
	}
	switch c & 0xFFFF0000 {
	case 0x10000:
		return op(c & 0xF), op((c & 0xF0) >> 4), true
	case 0x20000:
		return op(c & 3), op((c & 0x30) >> 4), true
	}
	return StageOp{}, StageOp{}, false
}

// FilterState is the sampler filtering of a filter mode for one stage.
type FilterState struct {
	MagMinLinear bool
	Mip          string // "linear", "point" or "none"
}

// StageFilter returns the filter of texture stage `stage` for filter mode
// `mode` (0x5FEC90). trilinear is config byte 0xA5804E.
func StageFilter(mode uint32, stage int, trilinear bool) FilterState {
	mip := "point"
	if trilinear {
		mip = "linear"
	}
	switch mode {
	case 1:
		if stage == 0 {
			return FilterState{MagMinLinear: false, Mip: "point"}
		}
	case 2:
		if stage == 1 {
			return FilterState{MagMinLinear: true, Mip: "none"}
		}
	}
	return FilterState{MagMinLinear: true, Mip: mip}
}

// --- Material derivation from AM1/SMO trailer tags (0x5DB710) ---

// ModelCaps are the device capability bytes that pick material variants
// (DAT_00A52627 dot3/pixel shader, DAT_00A5262F bump env).
type ModelCaps struct {
	Dot3 bool
	Bump bool
}

// ModelMaterialTags are the per-object trailer tag values.
type ModelMaterialTags struct {
	A int32 // tag 1: alpha texture (!= -1 -> transparent)
	B int32 // tag 1: normal-map texture (!= -1)
	C int32 // tag 2: specular marker (!= -1 -> power 50, RS 0x14)
	E bool  // tag 2 byte E: two-sided
}

// NoTag is the "absent" value of tag ints.
const NoTag = int32(-1)

// MaterialFromTags builds the material of a model object per the loader
// 0x5DC420/0x5DB710: default RS 0 / combine 1; A -> RS 1, combine 0x20000,
// layer 2; B -> dot3 (RS 8/9, combine 9) or env-bump (RS 10, combine 0xB);
// C -> specular power 50 and RS 0x14 if still RS 0; E -> cull NONE.
func MaterialFromTags(t ModelMaterialTags, caps ModelCaps) Material {
	m := DefaultMaterial()
	transparent := t.A != NoTag
	if transparent {
		m.Layer = 2
		m.RS = RSAlphaLit
		m.Combine = CombineAlphaTexture
	}
	if t.B != NoTag {
		switch {
		case caps.Dot3:
			m.Combine = CombineDot3
			if transparent {
				m.RS = RSDot3Alpha
			} else {
				m.RS = RSDot3Opaque
			}
		case caps.Bump:
			m.RS = RSEMBMWater
			m.Combine = CombineEnvBump
		}
	}
	if t.C != NoTag {
		m.SpecPower = SpecularPower
		if m.RS == RSOpaqueLit {
			m.RS = RSSpecular
		}
	}
	if t.E {
		m.Flags = m.Flags&^FlagCullMask | FlagCullNone
	}
	return m
}

// FadeMaterial converts m for a fading/dying actor (0x5AB6E0): combine 1 ->
// 0x20010, RS 8/9 -> 9 else 1, layer 2, soft alpha ref.
func FadeMaterial(m Material) Material {
	if m.Combine == CombineSingle {
		m.Combine = CombineFade
	}
	if m.RS == RSDot3Opaque || m.RS == RSDot3Alpha {
		m.RS = RSDot3Alpha
	} else {
		m.RS = RSAlphaLit
	}
	m.Layer = 2
	m.Flags |= FlagSoftAlpha
	return m
}

// WaterMaterial returns the water material (0x4F5210): RS 1, layer 2, soft
// alpha ref. level is the reflection option (0xA58055): 0 = texture effect
// `effectID`, 1 = sphere env map (0xC), 2 = planar reflection (0x20010).
func WaterMaterial(level int, effectID uint32) Material {
	m := Material{RS: RSAlphaLit, Layer: 2, Flags: FlagSoftAlpha}
	switch level {
	case 1:
		m.Combine = CombineSphereEnv
	case 2:
		m.Combine = CombineFade
	default:
		m.Combine = CombineTexEffectBase | effectID
	}
	return m
}

// TerrainMaterial returns the terrain material for a layer count (2 or 3
// textures): RS 0, filter 0, flags 0, combine 0x12 / 0x13.
func TerrainMaterial(textures int) Material {
	c := uint32(CombineTerrain2)
	if textures >= 3 {
		c = CombineTerrain3
	}
	return Material{Combine: c, Layer: 1}
}

// ShadowVolumeMaterial is the #V draw state: RS 0xD, combine 1, filter 0.
func ShadowVolumeMaterial(flags uint32) Material {
	return Material{RS: RSShadowVolume, Combine: CombineSingle, Flags: flags, Layer: 1}
}

// ShadowQuadMaterial is the full-screen shadow quad state: RS 0xE, combine
// 0x20011, flags 0x10 (zbias 1, cull CW).
func ShadowQuadMaterial() Material {
	return Material{RS: RSShadowQuad, Combine: CombineShadowQuad, Flags: 0x10, Layer: 1}
}

// MinimapMaterial is the forced material of minimap marker models.
func MinimapMaterial() Material {
	return Material{Combine: CombineMinimapMarker, Layer: 1}
}

// --- Mesh variant naming (0x5C0EF0, 0x42F9C0, 0x730BE0) ---

// MeshVariantNames lists the sibling files probed for a base model name.
type MeshVariantNames struct {
	Base   string   // <name><ext>
	Morph  []string // <name>#2..#5<ext> (loaded only if they exist)
	Shadow string   // <name>#S.AM1: animated shadow silhouette (skinned only)
	Volume string   // <name>#V.SMO: static shadow volume (rigid)
}

// VariantNames builds the variant file names for a model. ext includes the
// dot (".AM1" skinned, ".SMO" rigid). #S and #V are shadow volumes, not LOD.
func VariantNames(name, ext string) MeshVariantNames {
	v := MeshVariantNames{Base: name + ext}
	for i := 1; i <= 4; i++ {
		v.Morph = append(v.Morph, name+"#"+string(rune('1'+i))+ext)
	}
	v.Shadow = name + "#S.AM1"
	v.Volume = name + "#V.SMO"
	return v
}

// PortraitName returns the portrait mesh name of a unit file (<name>_P.AM1).
func PortraitName(name string) string { return name + "_P.AM1" }

// MinimapPrefix maps a unit name to its minimap marker prefix ("" if none).
func MinimapPrefix(unitName string) string {
	switch strings.ToLower(unitName) {
	case "joan_of_arc":
		return "!joan"
	case "jean_de_metz":
		return "!metz"
	case "alencon":
		return "!alen"
	case "lahire":
		return "!lahi"
	case "orlean":
		return "!bast"
	case "flavy":
		return "!flav"
	case "charlie7":
		return "!char"
	case "arthur_de_richemont":
		return "!rich"
	}
	return ""
}

// MinimapModelName returns the marker model name: suffix _H when the unit's
// order id (+0x2A5) is 0 and its order target (+0x2AA) is non-zero, else _M.
func MinimapModelName(prefix string, orderID, orderTarget int) string {
	if orderID == 0 && orderTarget != 0 {
		return prefix + "_H"
	}
	return prefix + "_M"
}
