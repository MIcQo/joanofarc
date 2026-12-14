package resources

import (
	"fmt"
	"math"
	"strings"

	"joanofarc/internal/format/res"
	"joanofarc/internal/format/text"
	"joanofarc/internal/resources/vfs"
)

// Texture-effect table Resource\texteff.res (loader 0x4DEB70, record parser
// 0x4DED90, op-name decoder 0x4DF9F0; g7 Q5.4 section 8). The file is a RES38
// container; entry i (1-based) is parsed into record i of 0xD51 bytes whose
// +0 short is i, the effect id. The record body is read by position: every
// field is a "Key : value" pair and the reader takes the value of the next
// pair whatever its key says.
//
// Record layout: ModelName +0x02 (char[0x21]), NumMaterial +0x23 (short),
// per material m (at most 6): MaterialID +0x25+2m, NumLayers +0x31+2m,
// AlphaValue +0x3D+2m (shorts), AlphaValuePerSecond +0x49+4m (float); per
// layer l of material m (at most 4, offset 0x10*m + 4*l): AlphaArg1 +0x61,
// AlphaArg2 +0xC1, AlphaOp +0x121, ColorArg1 +0x181, ColorArg2 +0x1E1,
// ColorOp +0x241, LayerNumFrames +0x2A1 (decoded through 0x4DF9F0 too, so
// every numeric value reads 0), LayerSecondsPerFrame +0x301, LayerNumTexture
// +0x361, LayerTextureName +0x3C1 + 0x84*m + 0x21*l, UShiftPerSecond +0x6F1,
// UWrap +0x751 (strcmp "true" -> 1 else 3), VShiftPerSecond +0x7B1, VWrap
// +0x811, IsBump +0x871 (then BumpEnvMat00/01/10/11, LScale, LOffset at
// +0x991/+0x9F1/+0xA51/+0xAB1/+0xB11/+0xB71 only when IsBump), IsCubeMap
// +0x8D1, IsReflective +0x931, InitialUShift +0xBD1, InitialVShift +0xC31,
// InitialUScale +0xC91, InitialVScale +0xCF1, TextureCoordinate byte
// +0x6D9 + 4m + l (NORMAL 0, OBJECT 1, anything else leaves 0).

// TexEffectLayer is one texture stage of a texture-effect material.
type TexEffectLayer struct {
	AlphaArg1, AlphaArg2, AlphaOp uint32
	ColorArg1, ColorArg2, ColorOp uint32
	SecondsPerFrame               float32
	NumTexture                    int32
	Texture                       string
	UShiftPerSecond               float32
	UWrap                         uint32 // D3DTADDRESS: 1 WRAP ("true"), 3 CLAMP
	VShiftPerSecond               float32
	VWrap                         uint32
	IsBump                        bool
	BumpEnvMat                    [4]float32 // 00, 01, 10, 11
	BumpEnvLScale, BumpEnvLOffset float32
	IsCubeMap, IsReflective       bool
	InitialUShift, InitialVShift  float32
	InitialUScale, InitialVScale  float32
	TexCoord                      uint8 // 0 NORMAL, 1 OBJECT
}

// TexEffectMaterial is one MaterialID block: the model material it replaces
// and its stages.
type TexEffectMaterial struct {
	MaterialID     int16 // 1-based material of the model the block applies to
	AlphaValue     int16 // TFACTOR alpha byte of 0x5FA360
	AlphaPerSecond float32
	Layers         []TexEffectLayer
}

// TexEffect is one record of texteff.res.
type TexEffect struct {
	ID        int    // 1-based record number (record +0)
	Model     string // ModelName, matched against model file names (_stricmp)
	Materials []TexEffectMaterial
}

// TexEffects is the loaded table (0x4DFF70 searches it).
type TexEffects struct {
	List []TexEffect
}

// Record capacities of the 0xD51-byte layout.
const (
	texEffMaxMaterials = 6
	texEffMaxLayers    = 4
)

// LoadTexEffects reads Resource\texteff.res.
func LoadTexEffects(fsys *vfs.FS) (*TexEffects, error) {
	b, err := fsys.ReadFile("Resource/texteff.res")
	if err != nil {
		return nil, fmt.Errorf("resources: read texteff.res: %w", err)
	}
	return ParseTexEffects(b)
}

// ParseTexEffects decodes a texteff.res RES38 container.
func ParseTexEffects(b []byte) (*TexEffects, error) {
	c, err := res.Parse(b, res.RES38)
	if err != nil {
		return nil, fmt.Errorf("resources: texteff.res: %w", err)
	}
	out := &TexEffects{List: make([]TexEffect, 0, len(c.Entries))}
	for i, e := range c.Entries {
		p, err := c.Payload(e)
		if err != nil {
			return nil, fmt.Errorf("resources: texteff.res entry %d: %w", i+1, err)
		}
		eff, err := parseTexEffect(p)
		if err != nil {
			return nil, fmt.Errorf("resources: texteff.res entry %d (%s): %w", i+1, e.Name, err)
		}
		eff.ID = i + 1
		out.List = append(out.List, eff)
	}
	return out, nil
}

// texEffReader hands out the values of the pairs in file order (the
// positional token reader 0x589C70 of 0x4DED90).
type texEffReader struct {
	pairs []text.KeyValuePair
	i     int
}

func (r *texEffReader) next() string {
	if r.i >= len(r.pairs) {
		return ""
	}
	v := r.pairs[r.i].Value
	r.i++
	return v
}

func (r *texEffReader) atoi() int     { return cAtoi(r.next()) }
func (r *texEffReader) atof() float32 { return cAtof32(r.next()) }
func (r *texEffReader) op() uint32    { return TexEffectOpCode(r.next()) }
func (r *texEffReader) isTrue() bool  { return r.next() == "true" } // _strcmp, case-sensitive
func (r *texEffReader) wrap() uint32 {
	if r.isTrue() {
		return 1
	}
	return 3
}
func (r *texEffReader) word() string    { return strings.TrimSpace(r.next()) }
func (r *texEffReader) clipped() string { return clipName(r.word(), 0x20) }

// clipName keeps the first n bytes of s (a char[n+1] field).
func clipName(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func parseTexEffect(b []byte) (TexEffect, error) {
	doc, err := text.ParseKeyValueLenient(b)
	if err != nil {
		return TexEffect{}, err
	}
	r := &texEffReader{pairs: doc.Pairs}
	var eff TexEffect
	r.next() // Version (atoi, discarded)
	nMat := int(int16(r.atoi()))
	eff.Model = r.clipped()
	for m := 0; m < nMat && m < texEffMaxMaterials; m++ {
		mat := TexEffectMaterial{
			MaterialID: int16(r.atoi()),
		}
		nLayers := int(int16(r.atoi()))
		mat.AlphaValue = int16(r.atoi())
		mat.AlphaPerSecond = r.atof()
		for l := 0; l < nLayers && l < texEffMaxLayers; l++ {
			var ly TexEffectLayer
			ly.AlphaArg1, ly.AlphaArg2, ly.AlphaOp = r.op(), r.op(), r.op()
			ly.ColorArg1, ly.ColorArg2, ly.ColorOp = r.op(), r.op(), r.op()
			r.op() // LayerNumFrames through 0x4DF9F0: no numeric name, stored 0
			ly.SecondsPerFrame = r.atof()
			ly.NumTexture = int32(r.atoi())
			ly.Texture = r.clipped()
			ly.UShiftPerSecond = r.atof()
			ly.UWrap = r.wrap()
			ly.VShiftPerSecond = r.atof()
			ly.VWrap = r.wrap()
			ly.IsBump = r.isTrue()
			if ly.IsBump {
				for k := range ly.BumpEnvMat {
					ly.BumpEnvMat[k] = r.atof()
				}
				ly.BumpEnvLScale, ly.BumpEnvLOffset = r.atof(), r.atof()
			}
			ly.IsCubeMap = r.isTrue()
			ly.IsReflective = r.isTrue()
			ly.InitialUShift, ly.InitialVShift = r.atof(), r.atof()
			ly.InitialUScale, ly.InitialVScale = r.atof(), r.atof()
			switch tc := r.next(); {
			case strings.EqualFold(tc, "NORMAL"):
				ly.TexCoord = 0
			case strings.EqualFold(tc, "OBJECT"):
				ly.TexCoord = 1
			}
			mat.Layers = append(mat.Layers, ly)
		}
		eff.Materials = append(eff.Materials, mat)
	}
	return eff, nil
}

// Lookup is 0x4DFF70: the 1-based id of the first record whose ModelName
// equals name (_stricmp), 0 when none does.
func (t *TexEffects) Lookup(name string) int {
	if t == nil {
		return 0
	}
	for i := range t.List {
		if strings.EqualFold(t.List[i].Model, name) {
			return i + 1
		}
	}
	return 0
}

// ByID is 0x4B27B0: the record of effect id, nil when out of range.
func (t *TexEffects) ByID(id int) *TexEffect {
	if t == nil || id < 1 || id > len(t.List) {
		return nil
	}
	return &t.List[id-1]
}

// Material is the block of e for the 1-based model material number k (the
// MaterialID scan of the model loader 0x4B0F40, first 6 blocks): its index
// in Materials and true, or -1 and false.
func (e *TexEffect) Material(k int) (int, bool) {
	for j := 0; j < len(e.Materials) && j < texEffMaxMaterials; j++ {
		if int(e.Materials[j].MaterialID) == k {
			return j, true
		}
	}
	return -1, false
}

// texEffOps is the name table of 0x4DF9F0, in its test order (first match
// wins; the comparison is _stricmp). Names not listed decode to 0.
var texEffOps = []struct {
	name string
	code uint32
}{
	{"disable", 1}, {"arg1", 2}, {"arg2", 3}, {"modulate", 4}, {"modulate2", 5}, {"modulate4", 6},
	{"add", 7}, {"addsigned", 8}, {"addsigned2", 9}, {"subtract", 10}, {"addsmooth", 0xB},
	{"blenddiffusealpha", 0xC}, {"blendtexturealpha", 0xD}, {"blendfactoralpha", 0xE},
	{"blendtexturealphapm", 0xF}, {"blendcurrentalpha", 0x10}, {"premodulate", 0x11},
	{"modulatealpha_addcolor", 0x12}, {"modulatecolor_addalpha", 0x13},
	{"modulateinvalpha_addcolor", 0x14}, {"modulateinvcolor_addalpha", 0x15},
	{"bumpenvmap", 0x16}, {"bumpenvmapluminance", 0x17}, {"dotproduct3", 0x18},
	{"multiplyadd", 0x19}, {"lerp", 0x1A}, {"force_dword", 0x7FFFFFFF},
	{"current", 1}, {"diffuse", 0}, {"selectmask", 0xF}, {"specular", 4}, {"temp", 5},
	{"texture", 2}, {"tfactor", 3}, {"complement", 0x12}, {"alphareplicate", 0x20},
}

// TexEffectOpCode is 0x4DF9F0: the D3DTOP / D3DTA value of an operation or
// argument name.
func TexEffectOpCode(s string) uint32 {
	s = strings.TrimSpace(s)
	for _, o := range texEffOps {
		if strings.EqualFold(s, o.name) {
			return o.code
		}
	}
	return 0
}

// TexEffectUV is the texture matrix 0x5FA360 sets for a NORMAL-coordinate
// layer at game clock clockMs (DAT_00A500BA): scale (InitialUScale,
// InitialVScale) and shift InitialShift + fmod(t, 1000/s) * s / 1000 per
// axis with a non-zero ShiftPerSecond s, as (scaleU, scaleV, shiftU,
// shiftV). ok is false when 0x5FA360 sets no matrix: an OBJECT layer, or a
// layer whose shifts are 0 and scales 1 (TTFLAGS 0).
func TexEffectUV(l *TexEffectLayer, clockMs uint32) (m [4]float32, ok bool) {
	if l == nil || l.TexCoord == 1 {
		return [4]float32{1, 1, 0, 0}, false
	}
	if l.UShiftPerSecond == 0 && l.VShiftPerSecond == 0 && l.InitialUShift == 0 && l.InitialVShift == 0 &&
		l.InitialUScale == 1 && l.InitialVScale == 1 {
		return [4]float32{1, 1, 0, 0}, false
	}
	t := float64(float32(clockMs)) // (float)DAT_00A500BA, widened for fmod
	shift := func(s, init float32) float32 {
		var v float32
		if s != 0 {
			p := float64(float32(1000) / s)
			v = float32(math.Mod(t, p) * float64(s) / 1000)
		}
		return v + init
	}
	return [4]float32{l.InitialUScale, l.InitialVScale, shift(l.UShiftPerSecond, l.InitialUShift), shift(l.VShiftPerSecond, l.InitialVShift)}, true
}
