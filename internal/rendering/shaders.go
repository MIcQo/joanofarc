package rendering

import (
	"fmt"
	"strings"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

// FogMode selects the fog equation matching SHADER/fog.nvo (doc 06 §4).
type FogMode uint8

const (
	FogNone FogMode = iota
	FogLinear
	FogHeight
)

// ShaderKind selects the high-level rendering shader family.
type ShaderKind uint8

const (
	ShaderStandard ShaderKind = iota
	ShaderTerrain
	ShaderSky
	ShaderWater
	ShaderShadowVolume
	ShaderShadowQuad
	ShaderUI2D
	ShaderGammaRamp
)

// ShaderKey uniquely identifies a GLSL 330 core program permutation assembled
// from the NVLink fragment vocabulary (doc 06 §4, §9).
type ShaderKey struct {
	Kind        ShaderKind
	Skinned     bool
	Fog         FogMode
	Scatter     bool
	ClipPlane   bool
	AlphaTest   bool
	VertexColor bool
	Unlit       bool  // light 0: the fragment is texture x material x vertex colour
	WaterLevel  uint8 // 0 = static, 1 = env-map, 2 = planar reflection
	WaterEMBM   bool
	// ColorOp / AlphaOp are the stage-0 operation codes of a simple
	// (0x1xxxx / 0x2xxxx) combine word (SimpleCombineCodes): 0 MOD(TEX,
	// DIFF), 1 DIFF, 2 TEX, 3 MOD2X, 4 MOD4X.
	ColorOp, AlphaOp uint8
	// TexMatrix applies the stage-0 texture matrix of a texture-effect
	// layer (0x5FA360, TTFLAGS COUNT2): uv * uTexMat.xy + uTexMat.zw.
	TexMatrix bool
	// TexOps is the stage-0 state of a texture-effect material (texteff.res,
	// set by 0x5FA360 for combine 0x01xxxxxx): COLOROP, COLORARG1,
	// COLORARG2, ALPHAOP, ALPHAARG1, ALPHAARG2 (D3DTOP / D3DTA codes);
	// all zero for any other plane (ColorOp / AlphaOp apply then).
	TexOps [6]uint8
}

// texEffOps is the TexOps key of a texture-effect layer (zero for nil or a
// layer with an op or argument code outside a byte).
func texEffOps(l *resources.TexEffectLayer) (k [6]uint8) {
	if l == nil {
		return k
	}
	v := [6]uint32{l.ColorOp, l.ColorArg1, l.ColorArg2, l.AlphaOp, l.AlphaArg1, l.AlphaArg2}
	for i, x := range v {
		if x > 0xFF {
			return [6]uint8{}
		}
		k[i] = uint8(x)
	}
	if k[0] == 0 || k[3] == 0 {
		return [6]uint8{}
	}
	return k
}

// glslTexArg is one D3DTA argument of stage 0 as a vec4: DIFFUSE (0) and
// CURRENT (1, the diffuse at stage 0) the lit diffuse, TEXTURE (2) the
// sample, TFACTOR (3) uTFactor, SPECULAR (4) and TEMP (5) zero; modifier
// 0x20 replicates the alpha, 0x10 complements.
func glslTexArg(a uint8) string {
	var b string
	switch a & 0x0F {
	case 0, 1:
		b = "diff4"
	case 2:
		b = "tex"
	case 3:
		b = "uTFactor"
	default:
		b = "vec4(0.0)"
	}
	if a&0x20 != 0 {
		b = "vec4(" + b + ".a)"
	}
	if a&0x10 != 0 {
		b = "(vec4(1.0) - " + b + ")"
	}
	return b
}

// glslTexOp is one D3DTOP of stage 0 on arguments x and y (vec4
// expressions); ok is false for an op the port does not evaluate.
func glslTexOp(op uint8, x, y string) (string, bool) {
	switch op {
	case 1: // DISABLE: stage 0 passes the diffuse
		return "diff4", true
	case 2:
		return x, true
	case 3:
		return y, true
	case 4:
		return "(" + x + " * " + y + ")", true
	case 5:
		return "clamp(2.0 * " + x + " * " + y + ", 0.0, 1.0)", true
	case 6:
		return "clamp(4.0 * " + x + " * " + y + ", 0.0, 1.0)", true
	case 7:
		return "clamp(" + x + " + " + y + ", 0.0, 1.0)", true
	case 8:
		return "clamp(" + x + " + " + y + " - vec4(0.5), 0.0, 1.0)", true
	case 9:
		return "clamp(2.0 * (" + x + " + " + y + " - vec4(0.5)), 0.0, 1.0)", true
	case 10:
		return "clamp(" + x + " - " + y + ", 0.0, 1.0)", true
	case 11:
		return "clamp(" + x + " + " + y + " - " + x + " * " + y + ", 0.0, 1.0)", true
	case 12:
		return "mix(" + y + ", " + x + ", diff4.a)", true
	case 13:
		return "mix(" + y + ", " + x + ", tex.a)", true
	case 14:
		return "mix(" + y + ", " + x + ", uTFactor.a)", true
	case 15:
		return "clamp(" + x + " + " + y + " * (1.0 - tex.a), 0.0, 1.0)", true
	case 16:
		return "mix(" + y + ", " + x + ", diff4.a)", true
	}
	return "", false
}

// glslTexEffStage is the stage-0 colour and alpha of a TexOps key; ok is
// false when an op is not evaluated (the plane keeps MOD / MOD then).
func glslTexEffStage(k [6]uint8) (rgb, alpha string, ok bool) {
	c, ok1 := glslTexOp(k[0], glslTexArg(k[1]), glslTexArg(k[2]))
	a, ok2 := glslTexOp(k[3], glslTexArg(k[4]), glslTexArg(k[5]))
	if !ok1 || !ok2 {
		return "", "", false
	}
	return c + ".rgb", a + ".a", true
}

// combineKey returns the shader operation codes of a plane's combine word;
// planes without a simple combine (0 or a stage-table mode) keep MOD/MOD.
func combineKey(c uint32) (colour, alpha uint8) {
	col, alp, ok := SimpleCombineCodes(c)
	if !ok {
		return 0, 0
	}
	return uint8(col), uint8(alp)
}

// glslStageOp is one stage-0 operation on texture t and diffuse d.
func glslStageOp(op uint8, t, d string) string {
	switch op {
	case 1:
		return d
	case 2:
		return t
	case 3:
		return "clamp(2.0 * " + t + " * " + d + ", 0.0, 1.0)"
	case 4:
		return "clamp(4.0 * " + t + " * " + d + ", 0.0, 1.0)"
	}
	return t + " * " + d
}

// MaxSkinBones is the bone palette capacity in skinned shaders (enough for all
// shipped skeletal meshes, up to 133 bones; doc 06 §4, S05 §3b).
const MaxSkinBones = 140

// Skinning palette uniform block: std140 "BoneBlock { mat4 uBones[140]; }",
// 140 × 64 = 8,960 bytes (GL 3.3 guarantees 16 KiB per block; a plain
// uniform array of that size exceeds the guaranteed 1,024 vertex components).
const (
	BoneBlockName    = "BoneBlock"
	BoneBlockBinding = 0
	BoneBlockSize    = MaxSkinBones * 64
)

// MaxGPUInfluences is the number of bone influences a skinned GPU vertex
// carries. Shipped vertices have up to 7; the 63 with more than 4 keep their
// 4 heaviest, renormalised (animation.SkinCPU is the exact reference).
const MaxGPUInfluences = 4

// skinAttribDecl declares the skinned vertex inputs: influence 0 uses aPos /
// aNormal, influences 1-3 their own bone-space position (and normal). Each
// influence carries the vertex in its bone's space (S05 §3), so the skinned
// position is Σ wᵢ·(Mᵢ·pᵢ), not (Σ wᵢ·Mᵢ)·p.
func skinAttribDecl(withNormals bool) string {
	var b strings.Builder
	b.WriteString("layout(location = 5) in vec4 aBoneIdx;\n")
	b.WriteString("layout(location = 6) in vec4 aBoneWgt;\n")
	for i := 1; i < MaxGPUInfluences; i++ {
		fmt.Fprintf(&b, "layout(location = %d) in vec3 aSkinPos%d;\n", 6+i, i)
	}
	if withNormals {
		for i := 1; i < MaxGPUInfluences; i++ {
			fmt.Fprintf(&b, "layout(location = %d) in vec3 aSkinNrm%d;\n", 9+i, i)
		}
	}
	fmt.Fprintf(&b, "layout(std140) uniform %s { mat4 uBones[%d]; };\n", BoneBlockName, MaxSkinBones)
	return b.String()
}

// skinBody computes localPos (and localNorm) from the skinned attributes.
// Doc 06 §2a: the palette holds each D3DMATRIX unchanged, read as a
// column-major mat4, so uBones[b] * vec4(p, 1.0) needs no extra transpose.
func skinBody(withNormals bool) string {
	var b strings.Builder
	b.WriteString("    ivec4 bi = ivec4(aBoneIdx + 0.5);\n")
	b.WriteString("    vec3 skinP = aBoneWgt.x * (uBones[bi.x] * vec4(aPos, 1.0)).xyz;\n")
	comp := "xyzw"
	for i := 1; i < MaxGPUInfluences; i++ {
		fmt.Fprintf(&b, "    skinP += aBoneWgt.%c * (uBones[bi.%c] * vec4(aSkinPos%d, 1.0)).xyz;\n", comp[i], comp[i], i)
	}
	if withNormals {
		b.WriteString("    vec3 skinN = aBoneWgt.x * (mat3(uBones[bi.x]) * aNormal);\n")
		for i := 1; i < MaxGPUInfluences; i++ {
			fmt.Fprintf(&b, "    skinN += aBoneWgt.%c * (mat3(uBones[bi.%c]) * aSkinNrm%d);\n", comp[i], comp[i], i)
		}
		b.WriteString("    localNorm = skinN;\n")
	}
	b.WriteString("    localPos = vec4(skinP, 1.0);\n")
	return b.String()
}

// GenerateGLSL synthesizes the vertex and fragment GLSL 330 core shader sources
// for key from the NVLink fragment vocabulary (doc 06 §4).
func GenerateGLSL(key ShaderKey) (vertSrc, fragSrc string) {
	switch key.Kind {
	case ShaderUI2D:
		return genUI2DShaders(key.ColorOp == 3)
	case ShaderShadowVolume:
		return genShadowVolumeShaders(key.Skinned)
	case ShaderShadowQuad:
		return genShadowQuadShaders()
	case ShaderGammaRamp:
		return genGammaRampShaders()
	case ShaderSky:
		return genSkyShaders(key.ClipPlane, key.Scatter)
	case ShaderWater:
		return genWaterShaders(key)
	case ShaderTerrain:
		return genTerrainShaders(key)
	default:
		return genStandardShaders(key)
	}
}

func glslFogFunc(mode FogMode) string {
	switch mode {
	case FogLinear:
		return `
float calcFogFactor(vec3 worldPos, float eyeDist) {
    float f = (uFogParams.y - eyeDist) / max(uFogParams.y - uFogParams.x, 1.0);
    return clamp(f, 0.0, 1.0);
}
`
	case FogHeight:
		return `
float calcFogFactor(vec3 worldPos, float eyeDist) {
    float lin = clamp((uFogParams.y - eyeDist) / max(uFogParams.y - uFogParams.x, 1.0), 0.0, 1.0);
    float hDelta = max(uFogParams.z - worldPos.z, 0.0);
    float hf = exp(-hDelta * max(uFogParams.w, 0.0));
    return clamp(lin * hf, 0.0, 1.0);
}
`
	default:
		return `
float calcFogFactor(vec3 worldPos, float eyeDist) {
    return 1.0;
}
`
	}
}

// glslPointLightFunc declares the point light uniforms (MaxPointLights
// slots) and pointLights(n), the sum of the D3D point light terms (0x5C5C30
// D3DLIGHT8): colour * max(N.L, 0) / (a0 + a1 d + a2 d^2) within Range, 0
// beyond it.
var glslPointLightFunc = fmt.Sprintf(`
uniform int uPointCount;
uniform vec3 uPointPos[%[1]d];
uniform vec3 uPointColor[%[1]d];
uniform vec3 uPointAtt[%[1]d];
uniform float uPointRange[%[1]d];

vec3 pointLights(vec3 n) {
    vec3 sum = vec3(0.0);
    for (int i = 0; i < uPointCount && i < %[1]d; i++) {
        vec3 d = uPointPos[i] - vWorldPos;
        float dist = length(d);
        float att = dist > uPointRange[i] ? 0.0 : 1.0 / dot(uPointAtt[i], vec3(1.0, dist, dist * dist));
        sum += uPointColor[i] * max(dot(n, d / max(dist, 1e-4)), 0.0) * att;
    }
    return sum;
}
`, MaxPointLights)

func glslScatterFunc(enabled bool) string {
	if !enabled {
		return `
vec3 applyScattering(vec3 baseColor, vec3 worldPos, vec3 eyePos) {
    return baseColor;
}
`
	}
	return `
// Hoffman-Preetham atmospheric scattering mirroring SHADER/scatter.nvo (doc 06 §4-5).
vec3 applyScattering(vec3 baseColor, vec3 worldPos, vec3 eyePos) {
    vec3 toVert = worldPos - eyePos;
    float s = length(toVert) * uScatterTerm.y;
    vec3 viewDir = toVert / max(length(toVert), 1e-4);
    float cosTheta = clamp(dot(viewDir, normalize(uSunDir)), -1.0, 1.0);

    vec3 fex = exp(-uBeta1PlusBeta2 * s);
    float rayPhase = 1.0 + cosTheta * cosTheta;
    float mieDenom = max(uHG.y + uHG.z * cosTheta, 1e-3);
    float miePhase = uHG.x * pow(mieDenom, -1.5);

    vec3 brTheta = uBetaDash1 * rayPhase;
    vec3 bmTheta = uBetaDash2 * miePhase;
    vec3 lin = (brTheta + bmTheta) * uOneOverBeta * (vec3(1.0) - fex) * uScatterSunColor * uScatterTerm.x * 100.0;
    return clamp(baseColor * fex * uTerrainReflectance + lin, 0.0, 1.0);
}
`
}

func genStandardShaders(key ShaderKey) (string, string) {
	var vb strings.Builder
	vb.WriteString("#version 330 core\n")
	vb.WriteString("layout(location = 0) in vec3 aPos;\n")
	vb.WriteString("layout(location = 1) in vec3 aNormal;\n")
	vb.WriteString("layout(location = 2) in vec2 aUV0;\n")
	vb.WriteString("layout(location = 3) in vec4 aColor;\n")
	if key.Skinned {
		vb.WriteString(skinAttribDecl(true))
	}
	vb.WriteString(`
uniform mat4 uModel;
uniform mat4 uViewProj;
uniform vec4 uClipPlane;
uniform vec4 uTexMat;

out vec3 vWorldPos;
out vec3 vWorldNormal;
out vec2 vUV0;
out vec4 vColor;
out float vClipDist;

void main() {
    vec4 localPos = vec4(aPos, 1.0);
    vec3 localNorm = aNormal;
`)
	if key.Skinned {
		vb.WriteString(skinBody(true))
	}
	uv := "aUV0"
	if key.TexMatrix {
		uv = "aUV0 * uTexMat.xy + uTexMat.zw"
	}
	vb.WriteString(`
    vec4 world = uModel * localPos;
    vWorldPos = world.xyz;
    vWorldNormal = normalize(mat3(uModel) * localNorm);
    vUV0 = ` + uv + `;
    vColor = aColor;
    vClipDist = dot(world, uClipPlane);
    gl_Position = uViewProj * world;
}
`)

	var fb strings.Builder
	fb.WriteString("#version 330 core\n")
	fb.WriteString(`
in vec3 vWorldPos;
in vec3 vWorldNormal;
in vec2 vUV0;
in vec4 vColor;
in float vClipDist;

uniform sampler2D uTex0;
uniform vec4 uMatDiffuse;
uniform vec4 uTFactor;
uniform vec3 uSunDir;
uniform vec3 uSunColor;
uniform vec3 uAmbientColor;
uniform vec3 uEyePos;
uniform vec3 uFogColor;
uniform vec4 uFogParams;
uniform float uAlphaRef;
uniform vec3 uBeta1PlusBeta2;
uniform vec3 uBetaDash1;
uniform vec3 uBetaDash2;
uniform vec3 uOneOverBeta;
uniform vec3 uHG;
uniform vec3 uScatterTerm;
uniform vec3 uScatterSunColor;
uniform vec3 uTerrainReflectance;

out vec4 FragColor;
`)
	fb.WriteString(glslFogFunc(key.Fog))
	fb.WriteString(glslScatterFunc(key.Scatter))
	fb.WriteString(glslPointLightFunc)
	fb.WriteString("\nvoid main() {\n")
	if key.ClipPlane {
		fb.WriteString("    if (vClipDist < 0.0) discard;\n")
	}
	fb.WriteString("    vec4 tex = texture(uTex0, vUV0);\n")
	_, _, texEff := glslTexEffStage(key.TexOps)
	if key.AlphaTest && !texEff {
		fb.WriteString("    if (tex.a < uAlphaRef) discard;\n")
	}
	fb.WriteString(`
    float nLen = length(vWorldNormal);
    vec3 n = nLen > 0.0001 ? vWorldNormal / nLen : vec3(0.0, 0.0, 1.0);
    float sunLen = length(uSunDir);
    float ndl = sunLen > 0.0001 ? max(dot(n, uSunDir / sunLen), 0.0) : 0.0;
    vec3 lit = uAmbientColor + uSunColor * ndl;
    lit += pointLights(n);
    vec4 matCol = uMatDiffuse;
`)
	if key.VertexColor {
		fb.WriteString("    matCol *= vColor;\n")
	}
	if key.Unlit {
		fb.WriteString("    lit = vec3(1.0);\n")
	}
	fb.WriteString(`
    vec3 diffRGB = matCol.rgb * lit;
`)
	if rgbX, alphaX, ok := glslTexEffStage(key.TexOps); ok {
		fb.WriteString("    vec4 diff4 = vec4(diffRGB, matCol.a);\n")
		fb.WriteString("    vec3 rgb = " + rgbX + ";\n")
		fb.WriteString("    float alpha = " + alphaX + ";\n")
		if key.AlphaTest {
			// D3D tests the stage output alpha (ALPHAREF 4 of flags 0x100).
			fb.WriteString("    if (alpha < uAlphaRef) discard;\n")
		}
	} else {
		fb.WriteString("    vec3 rgb = " + glslStageOp(key.ColorOp, "tex.rgb", "diffRGB") + ";\n")
		fb.WriteString("    float alpha = " + glslStageOp(key.AlphaOp, "tex.a", "matCol.a") + ";\n")
	}
	fb.WriteString(`    rgb = applyScattering(rgb, vWorldPos, uEyePos);
    float eyeDist = length(vWorldPos - uEyePos);
    float fog = calcFogFactor(vWorldPos, eyeDist);
    rgb = mix(uFogColor, rgb, fog);
    FragColor = vec4(rgb, alpha);
}
`)
	return vb.String(), fb.String()
}

func genTerrainShaders(key ShaderKey) (string, string) {
	vert := `#version 330 core
layout(location = 0) in vec3 aPos;
layout(location = 1) in vec3 aNormal;
layout(location = 2) in vec2 aUV0;
layout(location = 3) in vec4 aColor;
layout(location = 4) in vec2 aUV1;

uniform mat4 uModel;
uniform mat4 uViewProj;
uniform vec4 uClipPlane;

out vec3 vWorldPos;
out vec3 vWorldNormal;
out vec2 vUV0;
out vec2 vUV1;
out vec4 vColor;
out float vClipDist;

void main() {
    vec4 world = uModel * vec4(aPos, 1.0);
    vWorldPos = world.xyz;
    vWorldNormal = normalize(mat3(uModel) * aNormal);
    vUV0 = aUV0;
    vUV1 = aUV1;
    vColor = aColor;
    vClipDist = dot(world, uClipPlane);
    gl_Position = uViewProj * world;
}
`
	var fb strings.Builder
	fb.WriteString(`#version 330 core
in vec3 vWorldPos;
in vec3 vWorldNormal;
in vec2 vUV0;
in vec2 vUV1;
in vec4 vColor;
in float vClipDist;

uniform sampler2D uTex0; // base terrain texture (plane 11)
uniform sampler2D uTex1; // second terrain texture (plane 13)
uniform sampler2D uTex2; // sector colour map (SnL1_scene_sector_N.dds)
uniform int uHasLayer2;
uniform int uHasSectorMap;
uniform vec3 uSunDir;
uniform vec3 uSunColor;
uniform vec3 uAmbientColor;
uniform vec3 uEyePos;
uniform vec3 uFogColor;
uniform vec4 uFogParams;
uniform vec3 uBeta1PlusBeta2;
uniform vec3 uBetaDash1;
uniform vec3 uBetaDash2;
uniform vec3 uOneOverBeta;
uniform vec3 uHG;
uniform vec3 uScatterTerm;
uniform vec3 uScatterSunColor;
uniform vec3 uTerrainReflectance;

out vec4 FragColor;
`)
	fb.WriteString(glslFogFunc(key.Fog))
	fb.WriteString(glslScatterFunc(key.Scatter))
	fb.WriteString(glslPointLightFunc)
	fb.WriteString("\nvoid main() {\n")
	if key.ClipPlane {
		fb.WriteString("    if (vClipDist < 0.0) discard;\n")
	}
	fb.WriteString(`
    vec3 baseCol = texture(uTex0, vUV0).rgb;
    if (uHasLayer2 != 0) {
        vec3 layer2 = texture(uTex1, vUV0).rgb;
        baseCol = mix(baseCol, layer2, clamp(vColor.a, 0.0, 1.0));
    }
    if (uHasSectorMap != 0) {
        baseCol *= texture(uTex2, vUV1).rgb; // combine 0x13 stage 2 MODULATE (g7 Q5.4)
    }
    vec3 vtxRGB = mix(vec3(1.0), vColor.rgb, 0.65);
    vec3 n = normalize(vWorldNormal);
    float ndl = max(dot(n, normalize(uSunDir)), 0.0);
    vec3 lit = uAmbientColor + uSunColor * ndl + pointLights(n);
    vec3 rgb = baseCol * vtxRGB * lit;
    rgb = applyScattering(rgb, vWorldPos, uEyePos);
    float eyeDist = length(vWorldPos - uEyePos);
    float fog = calcFogFactor(vWorldPos, eyeDist);
    rgb = mix(uFogColor, rgb, fog);
    FragColor = vec4(rgb, 1.0);
}
`)
	return vert, fb.String()
}

// genSkyShaders is the sky mesh program. The sky plane has +0x100 set
// (0x5D6E20), so 0x5D5F60 gives it vertex-shader flag 0x40; the applier
// 0x6014D0 keeps the flag for combine 0xF / 0x10 only (the shader sky of
// 0x49AE00 is combine 0x10, SkyMaterial(true)) and the linker 0x618E40 then
// emits the scattering fragments with no diffuse, no specular and no fog
// fragment (i38 3.1): this program has no fog term.
func genSkyShaders(clipPlane, scatter bool) (string, string) {
	vert := `#version 330 core
layout(location = 0) in vec3 aPos;
layout(location = 1) in vec3 aNormal;
layout(location = 2) in vec2 aUV0;

uniform mat4 uModel;
uniform mat4 uViewProj;
uniform vec4 uClipPlane;

out vec2 vUV0;
out vec3 vLocalPos;
out float vClipDist;

void main() {
    vec4 world = uModel * vec4(aPos, 1.0);
    vUV0 = aUV0;
    vLocalPos = aPos;
    vClipDist = dot(world, uClipPlane);
    gl_Position = uViewProj * world;
}
`
	var fb strings.Builder
	fb.WriteString(`#version 330 core
in vec2 vUV0;
in vec3 vLocalPos;
in float vClipDist;

uniform sampler2D uTex0; // sky dome texture
uniform sampler2D uTex1; // cloud layer 1
uniform sampler2D uTex2; // cloud layer 2
uniform int uHasClouds;
uniform vec2 uCloudOffset1;
uniform vec2 uCloudOffset2;
uniform vec3 uSkyTint;
`)
	if scatter {
		fb.WriteString(`uniform vec3 uSunDir;
uniform vec3 uBeta1PlusBeta2;
uniform vec3 uBetaDash1;
uniform vec3 uBetaDash2;
uniform vec3 uOneOverBeta;
uniform vec3 uHG;
uniform vec3 uScatterTerm;
uniform vec3 uScatterSunColor;
`)
	}
	fb.WriteString(`
out vec4 FragColor;

void main() {
`)
	if clipPlane {
		fb.WriteString("    if (vClipDist < 0.0) discard;\n")
	}
	if scatter {
		// 0x49AE00 / 0x61D240 / 0x614760: sky dome atmospheric scattering
		// evaluated along the dome direction at distance 2000 (0xA19174) so
		// the horizon matches the 0x614760 fog colour seamlessly.
		fb.WriteString(`
    vec3 dir = normalize(vLocalPos);
    float sunLen = length(uSunDir);
    vec3 sDir = sunLen > 1e-4 ? uSunDir / sunLen : vec3(0.0, 0.0, -1.0);
    float cosTheta = clamp(dot(dir, sDir), -1.0, 1.0);
    vec3 fex = exp(-uBeta1PlusBeta2 * 2000.0);
    float rayPhase = 1.0 + cosTheta * cosTheta;
    float mieDenom = max(uHG.y + uHG.z * cosTheta, 1e-3);
    float miePhase = uHG.x * pow(mieDenom, -1.5);
    vec3 phase = uBetaDash1 * rayPhase + uBetaDash2 * miePhase;
    vec3 sky = clamp((vec3(1.0) - fex) * uOneOverBeta * uScatterSunColor * phase * uScatterTerm.x * 100.0, 0.0, 1.0);
    if (uHasClouds != 0) {
        vec4 c1 = texture(uTex1, vUV0 + uCloudOffset1);
        vec4 c2 = texture(uTex2, vUV0 * 1.3 + uCloudOffset2);
        float elev = clamp(dir.z * 3.0, 0.0, 1.0);
        sky = mix(sky, c1.rgb, c1.a * 0.45 * elev);
        sky = mix(sky, c2.rgb, c2.a * 0.35 * elev);
    }
    FragColor = vec4(sky, 1.0);
}
`)
	} else {
		fb.WriteString(`
    vec3 sky = texture(uTex0, vUV0).rgb * uSkyTint;
    if (uHasClouds != 0) {
        vec4 c1 = texture(uTex1, vUV0 + uCloudOffset1);
        vec4 c2 = texture(uTex2, vUV0 * 1.3 + uCloudOffset2);
        sky = mix(sky, c1.rgb, c1.a * 0.45);
        sky = mix(sky, c2.rgb, c2.a * 0.35);
    }
    FragColor = vec4(sky, 1.0);
}
`)
	}
	return vert, fb.String()
}

func genWaterShaders(key ShaderKey) (string, string) {
	vert := `#version 330 core
layout(location = 0) in vec3 aPos;
layout(location = 1) in vec3 aNormal;
layout(location = 2) in vec2 aUV0;

uniform mat4 uModel;
uniform mat4 uViewProj;

out vec3 vWorldPos;
out vec3 vWorldNormal;
out vec2 vUV0;
out vec4 vClipPos;

void main() {
    vec4 world = uModel * vec4(aPos, 1.0);
    vWorldPos = world.xyz;
    vWorldNormal = normalize(mat3(uModel) * aNormal);
    vUV0 = aUV0;
    vClipPos = uViewProj * world;
    gl_Position = vClipPos;
}
`
	var fb strings.Builder
	fb.WriteString(`#version 330 core
in vec3 vWorldPos;
in vec3 vWorldNormal;
in vec2 vUV0;
in vec4 vClipPos;

uniform sampler2D uTex0; // waterpool / base texture
uniform sampler2D uTex1; // level 1 env-map OR level 2 planar reflection FBO
uniform sampler2D uTex2; // optional EMBM bump/du-dv texture
uniform float uWaterTime;
uniform vec3 uEyePos;
uniform vec3 uSunDir;
uniform vec3 uSunColor;
uniform vec3 uAmbientColor;
uniform vec3 uFogColor;
uniform vec4 uFogParams;
uniform vec4 uMatDiffuse;
uniform vec4 uTexMat;
uniform vec4 uTFactor;

out vec4 FragColor;
`)
	fb.WriteString(glslFogFunc(key.Fog))
	flow := "vUV0 + vec2(uWaterTime * 0.02, uWaterTime * 0.015)"
	if key.TexMatrix {
		flow = "vUV0 * uTexMat.xy + uTexMat.zw" // texture-effect layer 0 (0x5FA360)
	}
	fb.WriteString(`
void main() {
    vec2 flowUV = ` + flow + `;
    vec2 bumpOffset = vec2(0.0);
`)
	if key.WaterEMBM {
		fb.WriteString(`
    vec2 embm = texture(uTex2, flowUV * 2.0).rg * 2.0 - 1.0;
    bumpOffset = embm * 0.035;
`)
	}
	fb.WriteString(`
    vec4 base = texture(uTex0, flowUV + bumpOffset);
`)
	// A texture-effect water material (combine 0x01000000 | effect id,
	// 0x4F5210) runs stage 0 with the texteff.res colour / alpha operations
	// and TEXTUREFACTOR (0x5FA360), as the standard planes do; the env-map
	// or reflection stages blend over that result.
	if rgbX, alphaX, ok := glslTexEffStage(key.TexOps); ok {
		fb.WriteString(`    vec4 tex = base;
    vec4 diff4 = vec4(uMatDiffuse.rgb * (uAmbientColor + uSunColor * 0.65), uMatDiffuse.a);
    vec3 rgb = ` + rgbX + `;
    float alpha = ` + alphaX + `;
`)
	} else {
		fb.WriteString(`    vec3 rgb = base.rgb * uMatDiffuse.rgb * (uAmbientColor + uSunColor * 0.65);
    float alpha = clamp(uMatDiffuse.a, 0.55, 0.92);
`)
	}
	switch key.WaterLevel {
	case 1:
		fb.WriteString(`
    vec3 viewDir = normalize(vWorldPos - uEyePos);
    vec3 refl = reflect(viewDir, normalize(vWorldNormal));
    vec2 envUV = refl.xy * 0.5 + 0.5 + bumpOffset;
    vec3 envCol = texture(uTex1, envUV).rgb;
    rgb = mix(rgb, envCol, 0.45);
`)
	case 2:
		fb.WriteString(`
    vec2 projUV = (vClipPos.xy / max(vClipPos.w, 1e-4)) * 0.5 + 0.5;
    projUV.y = 1.0 - projUV.y;
    vec3 reflCol = texture(uTex1, clamp(projUV + bumpOffset, 0.002, 0.998)).rgb;
    rgb = mix(rgb, reflCol, 0.55);
`)
	}
	fb.WriteString(`
    float eyeDist = length(vWorldPos - uEyePos);
    float fog = calcFogFactor(vWorldPos, eyeDist);
    rgb = mix(uFogColor, rgb, fog);
    FragColor = vec4(rgb, alpha);
}
`)
	return vert, fb.String()
}

func genShadowVolumeShaders(skinned bool) (string, string) {
	var vb strings.Builder
	vb.WriteString("#version 330 core\n")
	vb.WriteString("layout(location = 0) in vec3 aPos;\n")
	if skinned {
		vb.WriteString(skinAttribDecl(false))
	}
	vb.WriteString("uniform mat4 uModel;\nuniform mat4 uViewProj;\nvoid main() {\n")
	vb.WriteString("    vec4 localPos = vec4(aPos, 1.0);\n")
	if skinned {
		vb.WriteString(skinBody(false))
	}
	vb.WriteString("    gl_Position = uViewProj * (uModel * localPos);\n}\n")

	frag := `#version 330 core
out vec4 FragColor;
void main() {
    FragColor = vec4(0.0);
}
`
	return vb.String(), frag
}

func genShadowQuadShaders() (string, string) {
	vert := `#version 330 core
layout(location = 0) in vec2 aPos;
void main() {
    gl_Position = vec4(aPos, 0.0, 1.0);
}
`
	frag := `#version 330 core
uniform vec4 uShadowColor;
out vec4 FragColor;
void main() {
    FragColor = uShadowColor;
}
`
	return vert, frag
}

// genGammaRampShaders is the post pass of the gamma ramp (GammaRamp, the
// 0x602CD0 table): every channel c of the frame, as the 8-bit index
// i = c * 255, maps to pow(max(128 * bright + (i + off) * contrast, 0) /
// 255, 1 / gamma), clamped to 0..1.
func genGammaRampShaders() (string, string) {
	vert := `#version 330 core
layout(location = 0) in vec2 aPos;
out vec2 vUV;
void main() {
    vUV = aPos * 0.5 + 0.5;
    gl_Position = vec4(aPos, 0.0, 1.0);
}
`
	frag := `#version 330 core
in vec2 vUV;
uniform sampler2D uTex0;
uniform vec4 uRamp;   // brightness, contrast, 1 / gamma, unused
uniform vec4 uRampOff; // R, G, B index offsets
out vec4 FragColor;
void main() {
    vec3 c = texture(uTex0, vUV).rgb;
    vec3 i = floor(c * 255.0 + 0.5);
    vec3 x = max(vec3(128.0 * uRamp.x) + (i + uRampOff.rgb) * uRamp.y, vec3(0.0));
    FragColor = vec4(clamp(pow(x / 255.0, vec3(uRamp.z)), 0.0, 1.0), 1.0);
}
`
	return vert, frag
}

// genUI2DShaders is the 2D quad program; mod2x selects colour and alpha
// MOD2X(TEX, DIFF) (en2d table index 3, the lens flare) instead of MOD.
func genUI2DShaders(mod2x bool) (string, string) {
	vert := `#version 330 core
layout(location = 0) in vec2 aPos;
layout(location = 1) in vec2 aUV;
layout(location = 2) in vec4 aColor;

uniform vec2 uCanvasSize;

out vec2 vUV;
out vec4 vColor;

void main() {
    vec2 ndc = (aPos / uCanvasSize) * 2.0 - 1.0;
    ndc.y = -ndc.y;
    vUV = aUV;
    vColor = aColor;
    gl_Position = vec4(ndc, 0.0, 1.0);
}
`
	frag := `#version 330 core
in vec2 vUV;
in vec4 vColor;

uniform sampler2D uTex0;
out vec4 FragColor;

void main() {
    FragColor = texture(uTex0, vUV) * vColor;
}
`
	if mod2x {
		frag = strings.Replace(frag, "texture(uTex0, vUV) * vColor;", "min(texture(uTex0, vUV) * vColor * 2.0, vec4(1.0));", 1)
	}
	return vert, frag
}

// ShaderCache lazily compiles and caches GLSL programs keyed by ShaderKey.
type ShaderCache struct {
	dev   platform.RenderDevice
	progs map[ShaderKey]platform.ProgramID
}

// NewShaderCache constructs a ShaderCache backed by dev.
func NewShaderCache(dev platform.RenderDevice) *ShaderCache {
	return &ShaderCache{
		dev:   dev,
		progs: make(map[ShaderKey]platform.ProgramID),
	}
}

// Get returns the compiled ProgramID for key, compiling it on first use.
func (c *ShaderCache) Get(key ShaderKey) (platform.ProgramID, error) {
	if id, ok := c.progs[key]; ok {
		return id, nil
	}
	vs, fs := GenerateGLSL(key)
	id, err := c.dev.CreateProgram(vs, fs)
	if err != nil {
		return 0, fmt.Errorf("rendering: compile shader %+v: %w", key, err)
	}
	c.progs[key] = id
	return id, nil
}

// Count returns the number of cached shader permutations.
func (c *ShaderCache) Count() int {
	return len(c.progs)
}

// Close deletes all compiled GPU programs.
func (c *ShaderCache) Close() {
	for k, id := range c.progs {
		c.dev.DeleteProgram(id)
		delete(c.progs, k)
	}
}
