package rendering

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
)

const (
	// WaterReflectionSize is the Water Level 2 real-time reflection FBO size
	// (doc 06 §2, §6: 1024x1024).
	WaterReflectionSize = 1024

	// SavePreviewWidth and SavePreviewHeight match the original 512x256
	// save-game preview render target (doc 06 §2, §7; S12 §3.2a).
	SavePreviewWidth  = 512
	SavePreviewHeight = 256
)

// cloudEffectNames are the texture-effect records the cloud layers 1 and 2
// look up with 0x4DFF70 in their setup 0x458720 (strings 0x9D0344,
// 0x9D0318); the shipped records scroll sky01 / sky01a by V -0.018 / -0.012
// per second (i39 2.5).
var cloudEffectNames = [2]string{"cloud_layer_1", "cloud_layer_2"}

// cloudEffects is the first stage of each cloud layer's effect record (nil
// when the record or its stage is missing: no texture matrix).
func cloudEffects(te *resources.TexEffects) [2]*resources.TexEffectLayer {
	var out [2]*resources.TexEffectLayer
	for i, n := range cloudEffectNames {
		e := te.ByID(te.Lookup(n))
		if e == nil || len(e.Materials) == 0 || len(e.Materials[0].Layers) == 0 {
			continue
		}
		out[i] = &e.Materials[0].Layers[0]
	}
	return out
}

// CloudScroll is the (U, V) offset of each cloud layer at game clock
// clockMs: the shift part of the layer's texture-effect matrix 0x5FA360
// (resources.TexEffectUV), wrapped to [0,1) as the textures wrap. It depends
// on the clock only, so frame length does not matter. [PORT] The sky shader
// takes an offset only, not the matrix scale; both shipped records have
// scale 1.
func CloudScroll(fx [2]*resources.TexEffectLayer, clockMs uint32) [2][2]float32 {
	var out [2][2]float32
	for i, l := range fx {
		if m, ok := resources.TexEffectUV(l, clockMs); ok {
			out[i] = [2]float32{wrapUnit(m[2]), wrapUnit(m[3])}
		}
	}
	return out
}

func wrapUnit(x float32) float32 {
	x -= float32(math.Floor(float64(x)))
	if x >= 1 {
		x = 0
	}
	return x
}

// PlaneType classifies a renderable mesh batch into the original engine's
// plane types (doc 06 §3: wall | road | water | 2D | actor | billboard | particles | others).
type PlaneType uint8

const (
	PlaneWall PlaneType = iota
	PlaneRoad
	PlaneWater
	_ // Plane2D
	PlaneActor
	PlaneBillboard
	PlaneParticles
	PlaneOther
)

// RenderPlane is one draw batch (en3d\plane.cpp equivalent, doc 06 §3).
type RenderPlane struct {
	Name        string
	Type        PlaneType
	Mesh        platform.MeshID
	Model       mgl32.Mat4
	Diffuse     [4]float32
	Tex0        platform.TextureID
	Tex1        platform.TextureID
	Tex2        platform.TextureID
	Transparent bool
	AlphaTest   bool
	AlphaDepth  bool // alpha-textured SMO material (RS 1) writes depth while blending
	AlphaRef    float32
	DoubleSided bool
	Billboard   bool // orient quad/mesh toward camera (billboard/particle planes)
	Fog         FogMode
	Scatter     bool
	Bones       [][16]float32 // optional GPU skinning palette (M5)
	OrderKey    int32         // sorting key for late RenderOrder queue
	Min, Max    [3]float32
	HasBounds   bool
	// Cull is a bounding sphere (x, y, z, radius) of everything the plane
	// draws; radius 0 means none. A static plane whose sphere is outside this
	// frame's view frustum is skipped: it would draw no pixel.
	Cull [4]float32
	// Blend is a D3DBLEND source / destination pair overriding the default
	// alpha blend of a transparent plane (custom-blend RS 0x1000N, e.g. the
	// particle quads of 0x67FAF0); zero keeps the default.
	Blend [2]uint8
	// Combine is the material combine word (+0x34) when a draw path sets
	// one; a simple 0x1xxxx / 0x2xxxx word selects the stage-0 colour and
	// alpha operations (SimpleCombineCodes), anything else (0 included)
	// draws MOD(TEX, DIFF) for both.
	Combine uint32
	// Unlit draws with light 0 (the RS light bit off): no sun, ambient or
	// point light term.
	Unlit bool
	// WorldQuads marks a particle plane whose vertices are already built
	// facing the camera (BuildParticleQuads): no billboard matrix.
	WorldQuads bool
	// NoDepth draws without the depth test (RS 0x11 Z disable, e.g. the
	// thunder bolt billboards of 0x68BBB0).
	NoDepth bool
	// Prop is the 1-based .stg prop index of a static prop plane (0: none),
	// the key of Scene.TranslucentProps.
	Prop int32
	// Decor marks the planes of a class 6 decoration, faded with its sector
	// batch (SectorFade).
	Decor bool
	// TexLayer is stage 0 of the texteff.res material that replaces this
	// plane's material (combine 0x01000000 | id | block << 16, set by the
	// model loader 0x4B0F40); its texture matrix scrolls with Scene.ClockMs.
	TexLayer *resources.TexEffectLayer
	// TexFactor is the TEXTUREFACTOR alpha 0x5FA360 sets for a
	// texture-effect material: the low byte of the block's AlphaValue
	// (record +0x3D + 2 * block) / 255, colour white.
	TexFactor float32
	// Shadow is the stencil shadow caster of an actor (#S / #V), set on
	// the actor's first plane only; static sector planes never cast.
	Shadow *ShadowCaster
	// Sector is the scene sector the plane is drawn with: its point lights
	// light the plane (0x5F07F0). Sector planes get their own; an actor
	// plane gets the sector of the unit's link (nil: global lights only).
	Sector *Sector
}

// Sector groups static and dynamic RenderPlanes within a 1024-unit map sector
// (CreateSceneSector in .stg, doc 06 §3).
type Sector struct {
	Name      string
	IndexX    int
	IndexY    int
	Min, Max  [3]float32
	Planes    []RenderPlane
	distSq    float32
	occluded  bool
	inFrustum bool
	// decorMin/decorMax bound the sector's class 6 decoration batch (the
	// merged plane +0x40 / actor +0x3C of 0x4F3DF0); hasDecor false: none.
	decorMin, decorMax [3]float32
	hasDecor           bool
	// Lights are the sector's point lights (stage CreateLight blocks naming
	// this sector).
	Lights []SectorLight
}

// addDecor grows the sector's decoration batch box.
func (sec *Sector) addDecor(lo, hi [3]float32) {
	if !sec.hasDecor {
		sec.decorMin, sec.decorMax, sec.hasDecor = lo, hi, true
		return
	}
	expandAABB(&sec.decorMin, &sec.decorMax, lo)
	expandAABB(&sec.decorMin, &sec.decorMax, hi)
}

// decorFade is 0x5F3FE0 / 0x5F41F0 for the sector's decoration batch: the
// planar distance from the camera eye to the batch box centre gives the
// alpha (SectorFade). [C: 0x6141A0 l.31-35, 0x5F3FE0, 0x5F41F0] the camera point +0xA4/+0xA8 is taken as the eye.
func (sec *Sector) decorFade(eye mgl32.Vec3) (alpha uint8, draw bool) {
	cx, cy := (sec.decorMin[0]+sec.decorMax[0])/2, (sec.decorMin[1]+sec.decorMax[1])/2
	dx, dy := float64(eye[0]-cx), float64(eye[1]-cy)
	a, _, ok := SectorFade(float32(math.Sqrt(dx*dx+dy*dy)), 0)
	return a, ok
}

// rampIdentity is GammaRamp.Identity cached on the last ramp (768 pow calls).
func (s *Scene) rampIdentity(r GammaRamp) bool {
	if r != s.rampLast || (r == GammaRamp{}) {
		s.rampLast, s.rampIdent = r, r.Identity()
	}
	return s.rampIdent
}

// applyTranslucent is TranslucentOn for one plane drawn by the scene: alpha
// TranslucentAlpha, transparent pass, soft alpha reference.
func applyTranslucent(p *RenderPlane) {
	p.Diffuse[3] *= float32(TranslucentAlpha) / 255
	p.Transparent = true
	p.AlphaRef = 0
}

// WaterOptions configures water rendering levels 0/1/2 and EMBM bump mapping
// (config bytes 0xA58055 and 0xA58056, doc 06 §2, §6).
type WaterOptions struct {
	Level    int     // 0 = static, 1 = env-map, 2 = 1024x1024 planar reflection
	BumpEMBM bool    // enable EMBM UV perturbation
	WaterZ   float32 // horizontal reflection plane height for Level 2
	EnvTex   platform.TextureID
	BumpTex  platform.TextureID
}

// ShadowOptions configures actor shadow rendering (config byte 0xA58054, doc 06 §2, §7).
type ShadowOptions struct {
	Level int // 0 = off, 1 = blob/simple, 2-3 = z-pass stencil shadow volumes
}

// PointLight is a D3D fixed-function point light submitted for the current
// frame: the D3DLIGHT8 that 0x5C5C30 fills for a light of type 3 (point,
// D3DLIGHT_POINT 1). Color is the diffuse colour, Att the attenuation
// factors dvAttenuation0..2 (light +0x48, +0x4C, +0x50) and Range dvRange
// (light +0x2C, the CreateLight "Radius" key). The fragment shader applies the
// D3D point attenuation 1 / (a0 + a1*d + a2*d*d) within Range, 0 beyond it.
type PointLight struct {
	Position [3]float32
	Color    [3]float32
	Att      [3]float32
	Range    float32
}

// BMPointLight is the PointLight of one point CreateLight record of a .BM
// scene (0x731B00): position X, Y, Z (+0x0C..+0x14), the Red, Green, Blue
// bytes (+0x34..+0x36) scaled by 1/255 and the light intensity (+0x30, 1.0
// from the ctor 0x5C58A0; 0x5E9130), ATT0..ATT2 (+0x48..+0x50) and Radius
// (+0x2C) as the D3D range, all copied unchanged by 0x5C5C30.
func BMPointLight(pos [3]float32, red, green, blue uint8, intensity float32, att [3]float32, radius float32) PointLight {
	k := intensity * (1.0 / 255.0)
	return PointLight{
		Position: pos,
		Color:    [3]float32{float32(red) * k, float32(green) * k, float32(blue) * k},
		Att:      att,
		Range:    radius,
	}
}

// MaxPointLights is the point light slots of one draw (SelectPointLights).
// [PORT] the original's limit is the device's MaxActiveLights (D3DCAPS8,
// read at run time: LightEnable fails past it and 0x5C6110 leaves the light
// off); 8 is the uniform array size, and shipped stages list at most 7
// lights in one sector.
const MaxPointLights = 8

// SectorLight is one stage CreateLight of a scene sector (0x49B970 ->
// 0x5F0040, sector +0xDA): a point light enabled only while that sector's
// geometry and actors are drawn (0x5F07F0). Group is its light group id (-1:
// none); the group's flicker writes ATT1 (Scene.SetLightGroupAtt1).
type SectorLight struct {
	PointLight
	Group int
}

// FrameStats summarizes one RenderFrame execution for diagnostics and tests.
type FrameStats struct {
	PassOrder         []string
	ActiveLightStage  string
	VisibleSectors    int
	FrustumCulled     int
	AntiPortalCulled  int
	OpaqueDraws       int
	ActorDraws        int
	TransparentDraws  int
	GrassDraws        int
	PlanesCulled      int // static sector planes skipped by their Cull sphere
	ShadowVolumeDraws int
	OrderedDraws      int
	SubViewDraws      int
	UI2DDraws         int
	WaterReflected    bool
}

// Scene owns the complete 3D/2D rendering state for a stage (doc 06 §3).
type Scene struct {
	State   *StateCache
	Shaders *ShaderCache
	Lights  *LightController
	UI2D    *Batch2D

	// Optional forced light stage name (e.g. CLI --light-stage override).
	ForcedLightStage string

	// TranslucentProps marks the static props (by .stg index) the camera
	// boom ray made translucent this frame (0x424010 -> 0x5AE590).
	TranslucentProps []bool
	// Ramp is the device gamma ramp (0x602CD0) applied to the whole frame,
	// nil while the game never set one (device default, identity). The
	// thunder flash sets it (renderGammaRamp).
	Ramp *GammaRamp

	// Skybox meshes + scrolling cloud textures (.day).
	SkyMeshes []RenderPlane
	CloudTex1 platform.TextureID
	CloudTex2 platform.TextureID
	// CloudFX are the texture-effect stages of cloud layers 1 and 2
	// (texteff.res cloud_layer_1 / cloud_layer_2); they scroll with ClockMs.
	CloudFX   [2]*resources.TexEffectLayer
	WaterTime float32
	// ClockMs is the game clock DAT_00A500BA of the frame (set by the
	// caller): the time base of the texture-effect matrices (0x5FA360).
	ClockMs uint32
	// Sky is the moon billboard and the sun lens flare (sky_bodies.go).
	Sky SkyBodies

	// World geometry & visibility.
	Terrain     *Terrain
	Grass       *GrassSystem
	Sectors     []*Sector
	AntiPortals []resources.AntiPortal
	Ordered     []RenderPlane
	PointLights []PointLight
	// WorldOrigin is the stage origin (world = scene + origin on x and y):
	// the skinned light pick of 0x61C390 measures from the world origin.
	WorldOrigin [2]float32
	// SubViews are the extra menu cameras of the frame (subview.go), drawn
	// after the world and before the 2D UI. The caller replaces the slice.
	SubViews []SubView

	// Actors are the skinned/dynamic actor planes of the current frame (doc
	// 06 §3: "render actors → update bones / update skins"), drawn after the
	// opaque sectors. The caller replaces the slice every frame.
	Actors []RenderPlane

	// Graphics options.
	Water   WaterOptions
	Shadows ShadowOptions
	// ShadowFrame is the frame's caster state (RTS mode, cut-scene override).
	ShadowFrame ShadowFrame
	FogMode     FogMode
	// Fog, when set, drives fog start/end and the far clip per frame
	// (FUN_005634E0, h7 section 1.3). Nil keeps the light stage's fog.
	Fog *FogDistance

	// Internal resources lazily created on demand.
	whiteTex       platform.TextureID
	shadowQuadMesh platform.MeshID
	shadowDyn      []platform.MeshID // pooled dynamic #S volume meshes
	// litSector is the sector whose point lights the current draw adds
	// (nil: global lights only).
	litSector *Sector
	// litSkinned: the current draw is a skinned mesh (shader key type 7),
	// which takes one point light only (0x61C390).
	litSkinned     bool
	pointScratch   []PointLight
	sectorIdx      map[string]*Sector
	shadowVerts    []float32
	waterReflRT    platform.RenderTarget
	rampRT         platform.RenderTarget // frame target of the gamma ramp pass
	rampLast       GammaRamp             // last ramp tested by Identity
	rampIdent      bool                  // its Identity result
	hasWaterRefl   bool
	savePreviewRT  platform.RenderTarget
	hasSavePreview bool
	ownedMeshes    []platform.MeshID
	ownedTextures  []platform.TextureID
	boneUBO        platform.UniformBufferID
	boneBytes      []byte
	boneLast       []byte // the bytes last written to boneUBO (valid when boneValid)
	boneValid      bool

	// Per-frame scratch of renderToTarget.
	transScratch, shadowScratch []RenderPlane
	transKeys                   []float32

	// LastStats are the FrameStats of the last RenderFrame (diagnostics).
	LastStats FrameStats
}

// byDistDesc sorts planes by a parallel distance key, farthest first.
type byDistDesc struct {
	d []float32
	p []RenderPlane
}

func (b byDistDesc) Len() int           { return len(b.d) }
func (b byDistDesc) Less(i, j int) bool { return b.d[i] > b.d[j] }
func (b byDistDesc) Swap(i, j int) {
	b.d[i], b.d[j] = b.d[j], b.d[i]
	b.p[i], b.p[j] = b.p[j], b.p[i]
}

// bindBones uploads a skinning palette into the shared bone uniform buffer
// and binds it to prog's BoneBlock (palettes longer than MaxSkinBones are
// truncated).
func (s *Scene) bindBones(prog platform.ProgramID, bones [][16]float32) {
	dev := s.State.Device()
	if s.boneUBO == 0 {
		s.boneUBO = dev.CreateUniformBuffer(BoneBlockSize)
		s.boneBytes = make([]byte, BoneBlockSize)
		s.boneValid = false
	}
	if len(bones) > MaxSkinBones {
		bones = bones[:MaxSkinBones]
	}
	n := 0
	for _, m := range bones {
		for _, f := range m {
			binary.LittleEndian.PutUint32(s.boneBytes[n:], math.Float32bits(f))
			n += 4
		}
	}
	// Planes that share a palette (every grass patch, a unit's parts) skip
	// the re-upload: rewriting a buffer the GPU still reads stalls the GL
	// driver.
	if !s.boneValid || !bytes.Equal(s.boneLast, s.boneBytes[:n]) {
		dev.UpdateUniformBuffer(s.boneUBO, s.boneBytes[:n])
		s.boneLast = append(s.boneLast[:0], s.boneBytes[:n]...)
		s.boneValid = true
	}
	dev.BindUniformBlock(prog, BoneBlockName, BoneBlockBinding, s.boneUBO)
}

// NewScene creates an empty Scene bound to dev.
func NewScene(dev platform.RenderDevice) *Scene {
	sc := &Scene{
		State:   NewStateCache(dev),
		Shaders: NewShaderCache(dev),
		Lights:  &LightController{},
		UI2D:    NewBatch2D(dev),
		FogMode: FogLinear,
		Shadows: ShadowOptions{Level: 2},
		Water:   WaterOptions{Level: 0},
	}
	sc.whiteTex = CreateSolidTexture(dev, 255, 255, 255, 255)
	sc.shadowQuadMesh = createFullscreenQuad(dev)
	return sc
}

// TrackMesh registers a GPU mesh to be freed by Scene.Close.
func (s *Scene) TrackMesh(id platform.MeshID) {
	if id != 0 {
		s.ownedMeshes = append(s.ownedMeshes, id)
	}
}

// TrackTexture registers a GPU texture to be freed by Scene.Close.
func (s *Scene) TrackTexture(id platform.TextureID) {
	if id != 0 {
		s.ownedTextures = append(s.ownedTextures, id)
	}
}

// AddOrdered queues a late transparent plane into the key-sorted RenderOrder
// queue (doc 06 §3). Cleared automatically after RenderFrame.
func (s *Scene) AddOrdered(p RenderPlane) {
	s.Ordered = append(s.Ordered, p)
}

// RenderFrame renders one complete frame following the exact pass order from
// docs/06-rendering-pipeline.md §3.
func (s *Scene) RenderFrame(cam Camera, winW, winH int, dt, minute float32, weather WeatherOverride, r rules.Rules) (FrameStats, error) {
	st, err := s.renderToTarget(0, cam, winW, winH, dt, minute, weather, r, true)
	s.LastStats = st
	return st, err
}

func (s *Scene) renderToTarget(
	fbo platform.FramebufferID,
	cam Camera,
	winW, winH int,
	dt, minute float32,
	weather WeatherOverride,
	r rules.Rules,
	includeUI bool,
) (FrameStats, error) {
	var stats FrameStats
	if winW <= 0 {
		winW = platform.DefaultWidth
	}
	if winH <= 0 {
		winH = platform.DefaultHeight
	}
	cam.Aspect = float32(winW) / float32(winH)

	s.WaterTime += dt

	dev := s.State.Device()
	s.State.Reset()

	// Pass 2 (resolved early so sky and clear color match active stage): Light stage.
	light := s.resolveActiveLight(minute, weather, r)
	// 0x614760: the fog and clear colour follow the camera forward vector.
	fwd := cam.Forward()
	light.FogColor = light.ViewFogColor([3]float32{fwd[0], fwd[1], fwd[2]})
	stats.ActiveLightStage = light.StageName
	if s.Fog != nil {
		s.Fog.Update(light.FogEnd, minute, weather == WeatherRain || weather == WeatherSnow || weather == WeatherLightning, dt*1000)
		light.FogStart, light.FogEnd = s.Fog.Start, s.Fog.End
		cam.Near, cam.Far = MissionNearPlane, s.Fog.Far
	}

	// Optional Water Level 2 real-time planar reflection pass (1024x1024 FBO with clip plane).
	hasWater := s.hasWaterPlanes()
	if s.Water.Level >= 2 && hasWater {
		if err := s.renderWaterReflection(cam, light); err != nil {
			return stats, err
		}
		stats.WaterReflected = true
	}

	// With a gamma ramp the frame is drawn into an offscreen target and
	// mapped through the ramp at the end (renderGammaRamp).
	target := fbo
	ramp := s.rampTarget(winW, winH)
	if ramp {
		fbo = s.rampRT.FBO
	}

	// Bind target framebuffer and clear color/depth/stencil.
	s.State.BindFramebuffer(fbo)
	s.State.SetViewport(0, 0, winW, winH)
	s.State.SetColorMask(true, true, true, true)
	s.State.SetDepthState(true, true, platform.CompareLessEqual)
	s.State.SetStencilState(platform.StencilState{Enabled: false})
	dev.SetClearDepthStencil(ClearDepth, ClearStencil)
	dev.Clear(true, true, true, [4]float32{light.FogColor[0], light.FogColor[1], light.FogColor[2], 1.0})

	vp := cam.ViewProj()
	eye := cam.EyePosition()
	clipOff := [4]float32{0, 0, 0, 1}

	// Pass 1: Skybox + 2 scrolling cloud layers (texteff.res V shifts).
	stats.PassOrder = append(stats.PassOrder, "skybox")
	if err := s.renderSkybox(cam, light, false, clipOff); err != nil {
		return stats, err
	}
	// Moon billboard (pass key 1, after the sky mesh) and the sun flare
	// test (0x4A7980 / 0x4A7BA0).
	flareW, flareH := flareCanvas(winW, winH)
	s.updateSkyBodies(cam, light, flareW, flareH)
	if err := s.renderMoon(cam, vp, eye, light); err != nil {
		return stats, err
	}

	// Pass 2: Light stage marker (exact doc 06 §3 order).
	stats.PassOrder = append(stats.PassOrder, "lights")

	// 0x5EBAC0 (0x5EC6C4..0x5EC77A): before the sector draw the stencil is
	// enabled with FUNC ALWAYS and PASS REPLACE, so every drawn scene pixel
	// gets the shadow reference; the sky behind nothing keeps the clear 0.
	// [PORT] the original leaves REF at the last frame's quad value (the
	// same 128 from the second frame on); the port writes 128 from the first.
	stencilShadows := s.Shadows.Level >= 2 && !r.ShadowMaps
	if stencilShadows {
		s.State.SetStencilState(shadowBaseStencil())
	}

	// Pass 3: Sort sectors & anti-portal cull (.por).
	stats.PassOrder = append(stats.PassOrder, "sort_cull_sectors")
	visibleSectors := s.cullAndSortSectors(cam, &stats)

	// Pass 4: Render opaque sectors front-to-back (terrain + grouped static planes).
	stats.PassOrder = append(stats.PassOrder, "opaque_front_to_back")
	if err := s.renderTerrain(vp, eye, light, false, clipOff, &stats.OpaqueDraws); err != nil {
		return stats, err
	}
	// Per-frame lists reuse the previous frame's backing arrays.
	frustum := ExtractFrustum(vp)
	transparents := s.transScratch[:0]
	shadowCasters := s.shadowScratch[:0]
	defer func() { s.transScratch, s.shadowScratch = transparents[:0], shadowCasters[:0] }()
	for _, sec := range visibleSectors {
		var decorA uint8 = 255
		decorOn := true
		if sec.hasDecor {
			decorA, decorOn = sec.decorFade(eye)
		}
		// Group opaque planes in doc 06 §3 PlaneType order:
		// Wall, Road, Water, Plane2D, Actor, Billboard, Particles, Other.
		for pt := PlaneWall; pt <= PlaneOther; pt++ {
			for i := range sec.Planes {
				p := sec.Planes[i]
				if p.Type != pt {
					continue
				}
				p.Sector = sec
				if p.Decor {
					if !decorOn {
						continue // beyond 3072: the batch is not drawn
					}
					if decorA < 255 {
						// alpha into the batch colour, alpha-ref nibble cleared
						p.Diffuse[3] *= float32(decorA) / 255
						p.Transparent, p.AlphaRef = true, 0
					}
				}
				if p.Prop > 0 && int(p.Prop) <= len(s.TranslucentProps) && s.TranslucentProps[p.Prop-1] {
					applyTranslucent(&p)
				}
				if p.Cull[3] > 0 && !frustum.IntersectsSphere([3]float32{p.Cull[0], p.Cull[1], p.Cull[2]}, p.Cull[3]) {
					stats.PlanesCulled++
					continue
				}
				if p.Transparent && p.Type != PlaneWater {
					transparents = append(transparents, p)
					continue
				}
				if p.Type == PlaneWater {
					if err := s.renderWaterPlane(p, vp, eye, light); err != nil {
						return stats, err
					}
					stats.OpaqueDraws++
					continue
				}
				if err := s.renderStandardPlane(p, cam, vp, eye, light, false, clipOff); err != nil {
					return stats, err
				}
				stats.OpaqueDraws++
			}
		}
	}

	// Pass 4b: Actors (doc 06 §3: update bones / update skins, then draw).
	// Bones are evaluated by the caller (engine ← animation) into each
	// plane's palette before the frame.
	stats.PassOrder = append(stats.PassOrder, "actors")
	for _, p := range s.Actors {
		if p.Shadow != nil {
			shadowCasters = append(shadowCasters, p)
		}
		if p.Transparent {
			transparents = append(transparents, p)
			continue
		}
		if err := s.renderStandardPlane(p, cam, vp, eye, light, false, clipOff); err != nil {
			return stats, err
		}
		stats.ActorDraws++
	}

	// Pass 5a: Z-pass stencil shadow volumes (doc 06 §7, Q5.3). h7 5.2 / 0.1: FUN_005EBAC0 runs
	// the volumes and tint quad in the opaque pass, before transparents and grass.
	stats.PassOrder = append(stats.PassOrder, "stencil_shadows")
	if stencilShadows {
		draws, err := s.renderStencilShadows(shadowCasters, cam, vp, light)
		if err != nil {
			return stats, err
		}
		stats.ShadowVolumeDraws = draws
		s.State.SetStencilState(platform.StencilState{Enabled: false})
	}

	// Pass 5: Render transparent geometry back-to-front + dynamic grass with distance alpha.
	stats.PassOrder = append(stats.PassOrder, "transparent_back_to_front")
	if len(transparents) > 1 {
		// Farthest first, stable; the distances are computed once per plane.
		keys := s.transKeys[:0]
		for i := range transparents {
			keys = append(keys, planeCenter(transparents[i]).Sub(eye).LenSqr())
		}
		sort.Stable(byDistDesc{keys, transparents})
		s.transKeys = keys[:0]
	}
	for _, p := range transparents {
		if err := s.renderStandardPlane(p, cam, vp, eye, light, false, clipOff); err != nil {
			return stats, err
		}
		stats.TransparentDraws++
	}
	if err := s.renderGrass(vp, eye, light, &stats.GrassDraws); err != nil {
		return stats, err
	}

	// Pass 7: Key-sorted late RenderOrder queue (doc 06 §3).
	stats.PassOrder = append(stats.PassOrder, "render_order")
	if len(s.Ordered) > 0 {
		sort.SliceStable(s.Ordered, func(i, j int) bool {
			return s.Ordered[i].OrderKey < s.Ordered[j].OrderKey
		})
		for _, p := range s.Ordered {
			if err := s.renderStandardPlane(p, cam, vp, eye, light, false, clipOff); err != nil {
				return stats, err
			}
			stats.OrderedDraws++
		}
		s.Ordered = s.Ordered[:0]
	}

	// Pass 8: 2D UI batcher on 1024x768 virtual canvas (doc 06 §3, §8).
	// The sun flare sprites (0x6628A0, layer 9) go first. A menu that
	// renders a camera between two 2-D passes marks its underlay
	// (Batch2D.MarkUnderlay): that part is drawn before the sub views.
	flared := false
	if includeUI && len(s.SubViews) > 0 && s.UI2D != nil && s.UI2D.HasUnderlay() {
		stats.PassOrder = append(stats.PassOrder, "ui_2d_under")
		n, err := s.renderFlare(winW, winH, flareW, flareH)
		if err != nil {
			return stats, err
		}
		flared = true
		m, err := s.UI2D.FlushUnderlay(s.State, s.Shaders, winW, winH, r.WidescreenUI)
		if err != nil {
			return stats, err
		}
		stats.UI2DDraws += n + m
	}

	// Extra cameras (objective menu previews) before the UI.
	if includeUI && len(s.SubViews) > 0 {
		stats.PassOrder = append(stats.PassOrder, "sub_views")
		if err := s.renderSubViews(winW, winH, r, &stats); err != nil {
			return stats, err
		}
	}

	stats.PassOrder = append(stats.PassOrder, "ui_2d")
	if includeUI && !flared {
		n, err := s.renderFlare(winW, winH, flareW, flareH)
		if err != nil {
			return stats, err
		}
		stats.UI2DDraws += n
	}
	if includeUI && s.UI2D != nil {
		n, err := s.UI2D.Flush(s.State, s.Shaders, winW, winH, r.WidescreenUI)
		if err != nil {
			return stats, err
		}
		stats.UI2DDraws += n
	}
	if ramp {
		if err := s.renderGammaRamp(target, winW, winH); err != nil {
			return stats, err
		}
	}

	return stats, nil
}

// rampTarget reports whether the frame goes through the gamma ramp (a ramp
// that changes the picture and a render target of the window size, made or
// resized here).
func (s *Scene) rampTarget(winW, winH int) bool {
	if s.Ramp == nil || s.shadowQuadMesh == 0 || s.rampIdentity(*s.Ramp) {
		return false
	}
	dev := s.State.Device()
	if s.rampRT.FBO == 0 || s.rampRT.Width != winW || s.rampRT.Height != winH {
		if s.rampRT.FBO != 0 {
			dev.DeleteRenderTarget(s.rampRT)
			s.rampRT = platform.RenderTarget{}
		}
		if rt, err := dev.CreateRenderTarget(winW, winH, true); err == nil {
			s.rampRT = rt
		}
	}
	return s.rampRT.FBO != 0
}

// FlushUI draws the queued 2-D batch into the window framebuffer, through
// the gamma ramp when Ramp is set: the original's SetGammaRamp (0x602CD0)
// is a device state, so the front end, the loading screen and the credits
// are mapped by it as well as the mission. Behind the batch the frame is
// black, ramped like the rest. It returns the draw count.
func (s *Scene) FlushUI(winW, winH int, widescreen bool) (int, error) {
	if winW <= 0 {
		winW = platform.DefaultWidth
	}
	if winH <= 0 {
		winH = platform.DefaultHeight
	}
	// Reset the state cache at frame start just as renderToTarget does: another
	// Scene sharing the GL context (e.g. mission prewarm / 512x256 save preview
	// during the loading screen) may have changed the hardware viewport or FBO.
	s.State.Reset()
	ramp := s.rampTarget(winW, winH)
	if ramp {
		s.State.BindFramebuffer(s.rampRT.FBO)
		s.State.SetViewport(0, 0, winW, winH)
		s.State.SetColorMask(true, true, true, true)
		s.State.Device().Clear(true, true, true, [4]float32{0, 0, 0, 1})
	} else {
		s.State.BindFramebuffer(0)
	}
	n, err := s.UI2D.Flush(s.State, s.Shaders, winW, winH, widescreen)
	if err != nil || !ramp {
		return n, err
	}
	return n, s.renderGammaRamp(0, winW, winH)
}

// renderGammaRamp draws the offscreen frame into target through the gamma
// ramp, the post-pass form of the original's SetGammaRamp (0x602CD0), which
// D3D applies to the presented frame, UI included.
func (s *Scene) renderGammaRamp(target platform.FramebufferID, winW, winH int) error {
	prog, err := s.Shaders.Get(ShaderKey{Kind: ShaderGammaRamp})
	if err != nil {
		return err
	}
	r := s.Ramp
	dev := s.State.Device()
	s.State.BindFramebuffer(target)
	s.State.SetViewport(0, 0, winW, winH)
	s.State.SetColorMask(true, true, true, true)
	s.State.SetDepthState(false, false, platform.CompareAlways)
	s.State.SetCullState(platform.CullNone)
	s.State.SetStencilState(platform.StencilState{Enabled: false})
	s.State.SetBlendState(false, platform.BlendOne, platform.BlendZero)
	s.State.UseProgram(prog)
	s.State.BindTexture(0, s.rampRT.Color)
	dev.SetUniformInt(prog, "uTex0", 0)
	dev.SetUniformVec4(prog, "uRamp", [4]float32{r.Bright, r.Contrast, 1 / r.Gamma, 0})
	dev.SetUniformVec4(prog, "uRampOff", [4]float32{float32(r.Off[0]), float32(r.Off[1]), float32(r.Off[2]), 0})
	dev.DrawMesh(s.shadowQuadMesh)
	return nil
}

func (s *Scene) resolveActiveLight(minute float32, weather WeatherOverride, r rules.Rules) ActiveLightState {
	if s.ForcedLightStage != "" && s.Lights != nil {
		// A weather blend starts from the held stage (i63 Q2).
		if s.Lights.BlendWeather && s.Lights.Schedule != nil && (weather == WeatherRain || weather == WeatherSnow || s.Lights.Weathering()) {
			return s.Lights.EvaluateWith(minute, weather, s.ForcedLightStage)
		}
		if st, ok := s.Lights.EvaluateNamedStage(s.ForcedLightStage); ok {
			return st
		}
	}
	if s.Lights != nil {
		return s.Lights.Evaluate(minute, weather, r)
	}
	return DefaultLightState()
}

func (s *Scene) renderSkybox(cam Camera, light ActiveLightState, clip bool, clipPlane [4]float32) error {
	if len(s.SkyMeshes) == 0 {
		return nil
	}
	prog, err := s.Shaders.Get(ShaderKey{Kind: ShaderSky, ClipPlane: clip, Scatter: light.Scatter.Enabled})
	if err != nil {
		return err
	}
	dev := s.State.Device()
	eye := cam.EyePosition()
	// sky01.smo has bounding radius ~4055.8, larger than mission Fog.Far
	// (1600-2000), so extend the sky projection far plane to at least 8193
	// (0x613CA0) to prevent the dome from clipping against the fog far plane.
	skyCam := cam
	if skyCam.Far < 8193.0 {
		skyCam.Far = 8193.0
	}
	vp := skyCam.ViewProj()

	s.State.SetDepthState(false, false, platform.CompareAlways)
	s.State.SetBlendState(false, platform.BlendOne, platform.BlendZero)
	s.State.SetCullState(platform.CullNone)
	s.State.UseProgram(prog)
	dev.SetUniformMat4(prog, "uViewProj", vp)
	dev.SetUniformVec4(prog, "uClipPlane", clipPlane)
	dev.SetUniformVec3(prog, "uSkyTint", light.SkyTint)
	if light.Scatter.Enabled {
		sc := light.Scatter
		dev.SetUniformVec3(prog, "uSunDir", sc.SunDirection)
		dev.SetUniformVec3(prog, "uBeta1PlusBeta2", sc.Beta1PlusBeta2)
		dev.SetUniformVec3(prog, "uBetaDash1", sc.BetaDash1)
		dev.SetUniformVec3(prog, "uBetaDash2", sc.BetaDash2)
		dev.SetUniformVec3(prog, "uOneOverBeta", sc.OneOverBeta)
		dev.SetUniformVec3(prog, "uHG", sc.HG)
		dev.SetUniformVec3(prog, "uScatterTerm", sc.TermMultipliers)
		dev.SetUniformVec3(prog, "uScatterSunColor", sc.SunColor)
	}
	dev.SetUniformInt(prog, "uTex0", 0)
	dev.SetUniformInt(prog, "uTex1", 1)
	dev.SetUniformInt(prog, "uTex2", 2)
	hasClouds := int32(0)
	if s.CloudTex1 != 0 || s.CloudTex2 != 0 {
		hasClouds = 1
		c1 := s.CloudTex1
		if c1 == 0 {
			c1 = s.whiteTex
		}
		c2 := s.CloudTex2
		if c2 == 0 {
			c2 = c1
		}
		s.State.BindTexture(1, c1)
		s.State.BindTexture(2, c2)
	} else {
		// Samplers uTex1/uTex2 must never sample an empty unit: macOS GL logs
		// "GLD_TEXTURE_INDEX_2D is unloadable" for an unbound sampler.
		s.State.BindTexture(1, s.whiteTex)
		s.State.BindTexture(2, s.whiteTex)
	}
	dev.SetUniformInt(prog, "uHasClouds", hasClouds)
	cloud := CloudScroll(s.CloudFX, s.ClockMs)
	dev.SetUniformVec2(prog, "uCloudOffset1", cloud[0])
	dev.SetUniformVec2(prog, "uCloudOffset2", cloud[1])

	// Center sky dome on the camera eye so it surrounds the viewer.
	skyModel := mgl32.Translate3D(eye[0], eye[1], eye[2])
	for _, sm := range s.SkyMeshes {
		model := skyModel.Mul4(sm.Model)
		dev.SetUniformMat4(prog, "uModel", model)
		tex := sm.Tex0
		if tex == 0 {
			tex = s.whiteTex
		}
		s.State.BindTexture(0, tex)
		dev.DrawMesh(sm.Mesh)
	}
	return nil
}

// reflFog is FOGVERTEXMODE during the planar reflection: NONE (h7 section 1.3,
// DAT_00A52569 != 0) instead of the scene's linear fog.
func reflFog(reflecting bool, f FogMode) FogMode {
	if reflecting {
		return FogNone
	}
	return f
}

func (s *Scene) renderTerrain(vp mgl32.Mat4, eye mgl32.Vec3, light ActiveLightState, clip bool, clipPlane [4]float32, drawCount *int) error {
	if s.Terrain == nil || len(s.Terrain.Batches) == 0 {
		return nil
	}
	// 0x61A8C0 / 0x5D6E20: scatter.nvo is only linked for sky/cloud planes
	// with flag 0x40; terrain uses standard lighting + linear fog only.
	key := ShaderKey{
		Kind:      ShaderTerrain,
		Fog:       reflFog(clip, s.FogMode),
		Scatter:   false,
		ClipPlane: clip,
	}
	prog, err := s.Shaders.Get(key)
	if err != nil {
		return err
	}
	dev := s.State.Device()
	s.State.SetDepthState(true, true, platform.CompareLessEqual)
	s.State.SetBlendState(false, platform.BlendOne, platform.BlendZero)
	s.State.SetCullState(platform.CullNone)
	s.State.UseProgram(prog)

	dev.SetUniformMat4(prog, "uModel", mgl32.Ident4())
	dev.SetUniformMat4(prog, "uViewProj", vp)
	dev.SetUniformVec4(prog, "uClipPlane", clipPlane)
	s.uploadLightUniforms(prog, eye, light)
	dev.SetUniformInt(prog, "uTex0", 0)
	dev.SetUniformInt(prog, "uTex1", 1)
	dev.SetUniformInt(prog, "uTex2", 2)

	frustum := ExtractFrustum(vp)
	shifted := false // uModel holds a batch offset
	for _, b := range s.Terrain.Batches {
		if !frustum.IntersectsAABB(b.Min, b.Max) {
			continue
		}
		t0 := b.BaseTexID
		if t0 == 0 {
			t0 = s.whiteTex
		}
		s.State.BindTexture(0, t0)

		if b.SecTexID != 0 {
			s.State.BindTexture(1, b.SecTexID)
			dev.SetUniformInt(prog, "uHasLayer2", 1)
		} else {
			s.State.BindTexture(1, s.whiteTex)
			dev.SetUniformInt(prog, "uHasLayer2", 0)
		}

		// 0x5F07F0: the sector's point lights light its terrain mesh.
		sec := b.Sector
		if sec == nil && b.SectorName != "" {
			sec = s.SectorByName(b.SectorName)
		}
		if b.Offset != ([2]float32{}) {
			dev.SetUniformMat4(prog, "uModel", mgl32.Translate3D(b.Offset[0], b.Offset[1], 0))
			shifted = true
		} else if shifted {
			dev.SetUniformMat4(prog, "uModel", mgl32.Ident4())
			shifted = false
		}
		s.uploadPointLights(prog, sec)

		if b.SectorMap != 0 {
			s.State.BindTexture(2, b.SectorMap)
			dev.SetUniformInt(prog, "uHasSectorMap", 1)
		} else {
			s.State.BindTexture(2, s.whiteTex)
			dev.SetUniformInt(prog, "uHasSectorMap", 0)
		}

		dev.DrawMesh(b.Mesh)
		*drawCount++
	}
	return nil
}

func (s *Scene) renderStandardPlane(p RenderPlane, cam Camera, vp mgl32.Mat4, eye mgl32.Vec3, light ActiveLightState, clip bool, clipPlane [4]float32) error {
	fog := p.Fog
	if fog == FogNone {
		fog = s.FogMode
	}
	fog = reflFog(clip, fog)
	key := ShaderKey{
		Kind:        ShaderStandard,
		Skinned:     len(p.Bones) > 0,
		Fog:         fog,
		Scatter:     p.Scatter && light.Scatter.Enabled,
		ClipPlane:   clip,
		AlphaTest:   p.AlphaTest,
		VertexColor: p.Type == PlaneBillboard || p.Type == PlaneParticles,
		Unlit:       p.Unlit,
	}
	key.ColorOp, key.AlphaOp = combineKey(p.Combine)
	key.TexOps = texEffOps(p.TexLayer)
	texMat, hasTexMat := resources.TexEffectUV(p.TexLayer, s.ClockMs)
	key.TexMatrix = hasTexMat
	prog, err := s.Shaders.Get(key)
	if err != nil {
		return err
	}
	dev := s.State.Device()

	if p.Transparent {
		s.State.SetDepthState(!p.NoDepth, p.AlphaDepth && !p.NoDepth, platform.CompareLessEqual)
		if p.Blend != ([2]uint8{}) {
			s.State.SetBlendState(true, GLBlendFactor(int(p.Blend[0])), GLBlendFactor(int(p.Blend[1])))
		} else {
			s.State.SetBlendState(true, platform.BlendSrcAlpha, platform.BlendOneMinusSrcAlpha)
		}
	} else {
		s.State.SetDepthState(true, true, platform.CompareLessEqual)
		s.State.SetBlendState(false, platform.BlendOne, platform.BlendZero)
	}
	if p.DoubleSided || p.Billboard || p.Type == PlaneBillboard || p.Type == PlaneParticles {
		s.State.SetCullState(platform.CullNone)
	} else {
		s.State.SetCullState(platform.CullBack)
	}

	s.State.UseProgram(prog)
	model := p.Model
	if (p.Billboard || p.Type == PlaneBillboard || p.Type == PlaneParticles) && !p.WorldQuads {
		model = billboardMatrix(p.Model, eye, cam.Up())
	}
	dev.SetUniformMat4(prog, "uModel", model)
	dev.SetUniformMat4(prog, "uViewProj", vp)
	dev.SetUniformVec4(prog, "uClipPlane", clipPlane)
	if hasTexMat {
		dev.SetUniformVec4(prog, "uTexMat", texMat)
	}
	diff := p.Diffuse
	if diff == ([4]float32{}) {
		diff = [4]float32{1, 1, 1, 1}
	}
	dev.SetUniformVec4(prog, "uMatDiffuse", diff)
	if key.TexOps != ([6]uint8{}) {
		dev.SetUniformVec4(prog, "uTFactor", [4]float32{1, 1, 1, p.TexFactor})
	}
	alphaRef := p.AlphaRef
	if alphaRef <= 0 {
		alphaRef = AlphaRef(0) // ALPHAFUNC >= 0x80 (4 for soft alpha, flags 0x100)
	}
	dev.SetUniformFloat(prog, "uAlphaRef", alphaRef)
	if len(p.Bones) > 0 {
		s.bindBones(prog, p.Bones)
	}
	s.litSector = p.Sector
	s.litSkinned = len(p.Bones) > 0
	s.uploadLightUniforms(prog, eye, light)
	s.litSector, s.litSkinned = nil, false
	dev.SetUniformInt(prog, "uTex0", 0)
	tex := p.Tex0
	if tex == 0 {
		tex = s.whiteTex
	}
	s.State.BindTexture(0, tex)
	dev.DrawMesh(p.Mesh)
	return nil
}

func (s *Scene) renderWaterPlane(p RenderPlane, vp mgl32.Mat4, eye mgl32.Vec3, light ActiveLightState) error {
	level := s.Water.Level
	if level < 0 {
		level = 0
	}
	if level > 2 {
		level = 2
	}
	if level == 2 && !s.hasWaterRefl {
		level = 1
	}
	texMat, hasTexMat := resources.TexEffectUV(p.TexLayer, s.ClockMs)
	key := ShaderKey{
		Kind:       ShaderWater,
		Fog:        s.FogMode,
		WaterLevel: uint8(level),
		WaterEMBM:  s.Water.BumpEMBM && s.Water.BumpTex != 0,
		TexMatrix:  hasTexMat,
		TexOps:     texEffOps(p.TexLayer),
	}
	prog, err := s.Shaders.Get(key)
	if err != nil {
		return err
	}
	dev := s.State.Device()
	s.State.SetDepthState(true, false, platform.CompareLessEqual)
	s.State.SetBlendState(true, platform.BlendSrcAlpha, platform.BlendOneMinusSrcAlpha)
	s.State.SetCullState(platform.CullNone)
	s.State.UseProgram(prog)

	dev.SetUniformMat4(prog, "uModel", p.Model)
	dev.SetUniformMat4(prog, "uViewProj", vp)
	dev.SetUniformFloat(prog, "uWaterTime", s.WaterTime)
	if hasTexMat {
		dev.SetUniformVec4(prog, "uTexMat", texMat)
	}
	diff := p.Diffuse
	if diff == ([4]float32{}) {
		diff = [4]float32{0.6, 0.75, 0.85, 0.78}
	}
	dev.SetUniformVec4(prog, "uMatDiffuse", diff)
	if key.TexOps != ([6]uint8{}) {
		dev.SetUniformVec4(prog, "uTFactor", [4]float32{1, 1, 1, p.TexFactor})
	}
	s.uploadLightUniforms(prog, eye, light)

	dev.SetUniformInt(prog, "uTex0", 0)
	dev.SetUniformInt(prog, "uTex1", 1)
	dev.SetUniformInt(prog, "uTex2", 2)
	t0 := p.Tex0
	if t0 == 0 {
		t0 = s.whiteTex
	}
	s.State.BindTexture(0, t0)
	switch level {
	case 2:
		s.State.BindTexture(1, s.waterReflRT.Color)
	case 1:
		t1 := p.Tex1
		if t1 == 0 {
			t1 = s.Water.EnvTex
		}
		if t1 == 0 {
			t1 = s.whiteTex
		}
		s.State.BindTexture(1, t1)
	default:
		s.State.BindTexture(1, s.whiteTex)
	}
	if s.Water.BumpEMBM && s.Water.BumpTex != 0 {
		s.State.BindTexture(2, s.Water.BumpTex)
	} else {
		s.State.BindTexture(2, s.whiteTex)
	}
	dev.DrawMesh(p.Mesh)
	return nil
}

func (s *Scene) renderWaterReflection(cam Camera, light ActiveLightState) error {
	dev := s.State.Device()
	if !s.hasWaterRefl {
		rt, err := dev.CreateRenderTarget(WaterReflectionSize, WaterReflectionSize, true)
		if err != nil {
			return fmt.Errorf("rendering: create water reflection RT: %w", err)
		}
		s.waterReflRT = rt
		s.hasWaterRefl = true
	}

	reflCam := cam.ReflectAcrossZ(s.Water.WaterZ)
	reflCam.Aspect = 1.0
	reflVP := reflCam.ViewProj()
	reflEye := reflCam.EyePosition()
	// Clip geometry below the water plane: z - WaterZ >= 0 (clip_plane.nvo + clip_am/at.pso).
	clipPlane := [4]float32{0, 0, 1, -s.Water.WaterZ}

	s.State.BindFramebuffer(s.waterReflRT.FBO)
	s.State.SetViewport(0, 0, s.waterReflRT.Width, s.waterReflRT.Height)
	s.State.SetColorMask(true, true, true, true)
	s.State.SetDepthState(true, true, platform.CompareLessEqual)
	dev.Clear(true, true, false, [4]float32{light.FogColor[0], light.FogColor[1], light.FogColor[2], 1.0}) // h7 1.3: fog colour clear

	if err := s.renderSkybox(reflCam, light, true, clipPlane); err != nil {
		return err
	}
	var reflDraws int
	if err := s.renderTerrain(reflVP, reflEye, light, true, clipPlane, &reflDraws); err != nil {
		return err
	}
	reflFrustum := ExtractFrustum(reflVP)
	for _, sec := range s.Sectors {
		for _, p := range sec.Planes {
			if p.Type == PlaneWater || p.Transparent {
				continue
			}
			if p.Cull[3] > 0 && !reflFrustum.IntersectsSphere([3]float32{p.Cull[0], p.Cull[1], p.Cull[2]}, p.Cull[3]) {
				continue
			}
			if err := s.renderStandardPlane(p, reflCam, reflVP, reflEye, light, true, clipPlane); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Scene) renderGrass(vp mgl32.Mat4, eye mgl32.Vec3, light ActiveLightState, drawCount *int) error {
	if s.Grass == nil || len(s.Grass.Patches) == 0 {
		return nil
	}
	s.Grass.UpdateAlpha(eye)
	prog, err := s.Shaders.Get(ShaderKey{
		Kind:        ShaderStandard,
		Fog:         s.FogMode,
		AlphaTest:   true,
		VertexColor: true,
	})
	if err != nil {
		return err
	}
	dev := s.State.Device()
	s.State.SetDepthState(true, false, platform.CompareLessEqual)
	s.State.SetBlendState(true, platform.BlendSrcAlpha, platform.BlendOneMinusSrcAlpha)
	s.State.SetCullState(platform.CullNone)
	s.State.UseProgram(prog)
	dev.SetUniformMat4(prog, "uModel", mgl32.Ident4())
	dev.SetUniformMat4(prog, "uViewProj", vp)
	dev.SetUniformVec4(prog, "uClipPlane", [4]float32{0, 0, 0, 1})
	// TODO(ghidra g7 Q5.4): particle/grass/billboard states unresolved; keep 0.15.
	dev.SetUniformFloat(prog, "uAlphaRef", 0.15)
	s.uploadLightUniforms(prog, eye, light)
	dev.SetUniformInt(prog, "uTex0", 0)
	tex := s.Grass.Texture
	if tex == 0 {
		tex = s.whiteTex
	}
	s.State.BindTexture(0, tex)

	for _, patch := range s.Grass.Patches {
		if patch.Alpha <= 0.01 {
			continue
		}
		dev.SetUniformVec4(prog, "uMatDiffuse", [4]float32{1, 1, 1, patch.Alpha})
		dev.DrawMesh(patch.Mesh)
		*drawCount++
	}
	return nil
}

// shadowBaseStencil is the stencil state of the scene draw (0x5EBAC0):
// FUNC ALWAYS, PASS REPLACE with ShadowStencilRef, FAIL / ZFAIL KEEP.
func shadowBaseStencil() platform.StencilState {
	return platform.StencilState{
		Enabled:   true,
		Func:      platform.CompareAlways,
		Ref:       ShadowStencilRef,
		FuncMask:  0xFFFFFFFF,
		WriteMask: 0xFFFFFFFF,
		SFail:     platform.StencilKeep,
		DPFail:    platform.StencilKeep,
		DPPass:    platform.StencilReplace,
	}
}

// renderStencilShadows is the global light pass of 0x5EE1D0 for the
// directional weather light (the only caster light, i70 Q1): colour writes
// off, depth test on without writes, ZBIAS 1; per caster (0x5F1CC0) the
// dynamic #S volume (built by BuildShadowVolume from the skinned silhouette)
// or the static #V volume, drawn with the normal cull and STENCILPASS INCRSAT,
// then the opposite cull and DECRSAT. When a caster drew, the full-screen
// quad (black, alpha 0x80) shades the pixels whose stencil exceeds
// ShadowStencilRef (D3D LESS: ref < stencil) and REPLACE puts the reference
// back. The scene pixels hold ShadowStencilRef from the scene draw
// (shadowBaseStencil).
func (s *Scene) renderStencilShadows(casters []RenderPlane, cam Camera, vp mgl32.Mat4, light ActiveLightState) (int, error) {
	dir, ok := shadowLightDir(light)
	if !ok || len(casters) == 0 {
		return 0, nil
	}
	dev := s.State.Device()
	pivot := mgl32.Vec3{cam.Pose.PivotX, cam.Pose.PivotY, cam.Pose.PivotZ}
	frustum := ExtractFrustum(vp)
	prog, err := s.Shaders.Get(ShaderKey{Kind: ShaderShadowVolume})
	if err != nil {
		return 0, err
	}
	// The volume draw state is the #V material (RS 0xD: Z test without
	// writes, blend ZERO / ONE); the colour mask off matches the ZERO / ONE
	// blend and keeps the stencil-only pass cheap.
	vst, _ := DecodeRS(ShadowVolumeMaterial(0).RS)
	s.State.SetColorMask(false, false, false, false)
	s.State.SetDepthState(vst.ZEnable, vst.ZWrite, platform.CompareLess)
	s.State.SetBlendState(vst.Blend, GLBlendFactor(vst.SrcBlend), GLBlendFactor(vst.DstBlend))
	s.State.SetZBias(ShadowZBias) // 0x5F1D05
	s.State.UseProgram(prog)
	dev.SetUniformMat4(prog, "uViewProj", vp)

	volume := func(op platform.StencilOp) platform.StencilState {
		return platform.StencilState{
			Enabled:   true,
			Func:      platform.CompareAlways,
			Ref:       1,
			FuncMask:  0xFFFFFFFF,
			WriteMask: 0xFFFFFFFF,
			SFail:     platform.StencilKeep,
			DPFail:    platform.StencilKeep,
			DPPass:    op,
		}
	}
	draw := func(meshes ...platform.MeshID) {
		// D3D CULL CW (the game's normal cull) + INCRSAT, then CCW + DECRSAT.
		s.State.SetCullState(platform.CullBack)
		s.State.SetStencilState(volume(platform.StencilIncr))
		for _, m := range meshes {
			dev.DrawMesh(m)
		}
		s.State.SetCullState(platform.CullFront)
		s.State.SetStencilState(volume(platform.StencilDecr))
		for _, m := range meshes {
			dev.DrawMesh(m)
		}
	}

	draws, dyn := 0, 0
	for i := range casters {
		p := &casters[i]
		c := p.Shadow
		if c == nil || !shadowCasterVisible(frustum, c) {
			continue
		}
		actor := mgl32.Vec3{p.Model[12], p.Model[13], p.Model[14]}
		switch selectShadowMode(c, s.Shadows.Level, s.ShadowFrame, actor, pivot) {
		case shadowDynamic:
			sm := c.Silhouette
			pos := sm.skin(p.Bones)
			BuildShadowVolume(pos, sm.tris, lightDirLocal(p.Model, dir), ShadowExtrude+c.Extra, &sm.vol)
			if len(sm.vol.Indices) == 0 {
				continue
			}
			mesh := s.dynamicShadowMesh(dyn, &sm.vol, &s.shadowVerts)
			dyn++
			dev.SetUniformMat4(prog, "uModel", p.Model)
			draw(mesh)
			draws += 2
		case shadowStatic:
			dev.SetUniformMat4(prog, "uModel", p.Model)
			draw(c.Volume...)
			draws += 2 * len(c.Volume)
		}
	}
	s.State.SetZBias(0)
	s.State.SetCullState(platform.CullBack)
	s.State.SetColorMask(true, true, true, true)
	if draws == 0 {
		return 0, nil
	}

	quadProg, err := s.Shaders.Get(ShaderKey{Kind: ShaderShadowQuad})
	if err != nil {
		return draws, err
	}
	s.State.SetDepthState(false, false, platform.CompareAlways)
	s.State.SetCullState(platform.CullNone)
	s.State.SetBlendState(true, platform.BlendSrcAlpha, platform.BlendOneMinusSrcAlpha)
	s.State.SetStencilState(platform.StencilState{
		Enabled:   true,
		Func:      platform.CompareLess, // D3D LESS: ref < stencil
		Ref:       ShadowStencilRef,     // 1 << (bits-1) - count, count always 0 (0x5E3040)
		FuncMask:  0xFFFFFFFF,
		WriteMask: 0xFFFFFFFF,
		SFail:     platform.StencilReplace,
		DPFail:    platform.StencilReplace,
		DPPass:    platform.StencilReplace,
	})
	s.State.UseProgram(quadProg)
	// The quad alpha is a fixed 0x80 in the global pass (0x5EE751/0x5EE754).
	dev.SetUniformVec4(quadProg, "uShadowColor", [4]float32{0, 0, 0, ShadowQuadAlpha / 255.0})
	dev.DrawMesh(s.shadowQuadMesh)
	draws++
	return draws, nil
}

func (s *Scene) uploadLightUniforms(prog platform.ProgramID, eye mgl32.Vec3, light ActiveLightState) {
	dev := s.State.Device()
	dev.SetUniformVec3(prog, "uSunDir", light.SunDirection)
	dev.SetUniformVec3(prog, "uSunColor", light.SunColor)
	dev.SetUniformVec3(prog, "uAmbientColor", light.AmbientColor)
	dev.SetUniformVec3(prog, "uEyePos", [3]float32{eye[0], eye[1], eye[2]})
	dev.SetUniformVec3(prog, "uFogColor", light.FogColor)
	dev.SetUniformVec4(prog, "uFogParams", [4]float32{
		light.FogStart,
		light.FogEnd,
		light.HeightFogBase,
		light.HeightFogDens,
	})

	s.uploadPointLights(prog, s.litSector)

	sc := light.Scatter
	dev.SetUniformVec3(prog, "uBeta1PlusBeta2", sc.Beta1PlusBeta2)
	dev.SetUniformVec3(prog, "uBetaDash1", sc.BetaDash1)
	dev.SetUniformVec3(prog, "uBetaDash2", sc.BetaDash2)
	dev.SetUniformVec3(prog, "uOneOverBeta", sc.OneOverBeta)
	dev.SetUniformVec3(prog, "uHG", sc.HG)
	dev.SetUniformVec3(prog, "uScatterTerm", sc.TermMultipliers)
	dev.SetUniformVec3(prog, "uScatterSunColor", sc.SunColor)
	dev.SetUniformVec3(prog, "uTerrainReflectance", sc.TerrainReflectance)
}

// pointUniformNames are the uniform names of the point light slots.
var pointUniformNames = func() (n [MaxPointLights][4]string) {
	for i := range n {
		n[i] = [4]string{
			fmt.Sprintf("uPointPos[%d]", i), fmt.Sprintf("uPointColor[%d]", i),
			fmt.Sprintf("uPointAtt[%d]", i), fmt.Sprintf("uPointRange[%d]", i),
		}
	}
	return n
}()

// uploadPointLights sets the point light slots of prog from SelectPointLights
// over the scene's global PointLights and the lights of sector sec.
func (s *Scene) uploadPointLights(prog platform.ProgramID, sec *Sector) {
	dev := s.State.Device()
	var secLights []SectorLight
	if sec != nil {
		secLights = sec.Lights
	}
	var at *[3]float32
	if s.litSkinned {
		// 0x61C390 measures from the translation of the identity matrix it
		// loads as the skinned world (0x61C432..0x61C4D0): the world origin,
		// which sits at -WorldOrigin in the stage-local scene.
		o := [3]float32{-s.WorldOrigin[0], -s.WorldOrigin[1], 0}
		at = &o
	}
	sel := SelectPointLights(s.pointScratch[:0], s.PointLights, secLights, at)
	s.pointScratch = sel
	for n, pl := range sel {
		nm := &pointUniformNames[n]
		dev.SetUniformVec3(prog, nm[0], pl.Position)
		dev.SetUniformVec3(prog, nm[1], pl.Color)
		dev.SetUniformVec3(prog, nm[2], pl.Att)
		dev.SetUniformFloat(prog, nm[3], pl.Range)
	}
	dev.SetUniformInt(prog, "uPointCount", int32(len(sel)))
}

// SelectPointLights is the point light set of one draw, appended to dst.
// The device slots are handed out lowest free first (0x5F8030): the global
// lights enabled for the whole view (0x5EEBC0 -> 0x5C6110, scene list
// order) take the first slots, the drawn sector's lights (0x5F07F0, sector
// list order) the next; the shader upload walks the slots in order
// (0x61AE30), so the first MaxPointLights of globals then sector lights
// are used. A skinned mesh (shader key type 7, 0x61A8C0 -> 0x61C390) takes
// one point light only: the enabled one whose squared distance to the point
// at is strictly the smallest (the first on a tie).
func SelectPointLights(dst []PointLight, globals []PointLight, sector []SectorLight, at *[3]float32) []PointLight {
	for _, pl := range globals {
		if len(dst) == MaxPointLights {
			break
		}
		dst = append(dst, pl)
	}
	for i := range sector {
		if len(dst) == MaxPointLights {
			break
		}
		dst = append(dst, sector[i].PointLight)
	}
	if at == nil || len(dst) <= 1 {
		return dst
	}
	best, bestD := 0, float32(0)
	for i, pl := range dst {
		dx, dy, dz := at[0]-pl.Position[0], at[1]-pl.Position[1], at[2]-pl.Position[2]
		d := dz*dz + dy*dy + dx*dx
		if i == 0 || d < bestD {
			best, bestD = i, d
		}
	}
	dst[0] = dst[best]
	return dst[:1]
}

// SectorByName returns the scene sector called name (case-insensitive), nil
// when there is none.
func (s *Scene) SectorByName(name string) *Sector {
	if s.sectorIdx == nil || len(s.sectorIdx) == 0 && len(s.Sectors) > 0 {
		s.sectorIdx = make(map[string]*Sector, len(s.Sectors))
		for _, sec := range s.Sectors {
			k := strings.ToLower(sec.Name)
			if _, ok := s.sectorIdx[k]; !ok {
				s.sectorIdx[k] = sec
			}
		}
	}
	return s.sectorIdx[strings.ToLower(name)]
}

// SetLightGroupAtt1 writes the flicker value v into ATT1 (light +0x4C) of
// every sector light of group id (0x4AFD60 mode 1 for each light of the
// group); the next draw that enables the light uses it (0x5C5C00 dirty, refilled
// by 0x5C5C30).
func (s *Scene) SetLightGroupAtt1(id int, v float32) {
	if id < 0 {
		return
	}
	for _, sec := range s.Sectors {
		for i := range sec.Lights {
			if sec.Lights[i].Group == id {
				sec.Lights[i].Att[1] = v
			}
		}
	}
}

func (s *Scene) cullAndSortSectors(cam Camera, stats *FrameStats) []*Sector {
	frustum := ExtractFrustum(cam.ViewProj())
	eye := cam.EyePosition()

	volumes := make([]antiPortalVolume, 0, len(s.AntiPortals))
	for _, ap := range s.AntiPortals {
		if vol, ok := buildAntiPortalVolume(ap, eye); ok {
			volumes = append(volumes, vol)
		}
	}

	vis := make([]*Sector, 0, len(s.Sectors))
	for _, sec := range s.Sectors {
		sec.inFrustum = frustum.IntersectsAABB(sec.Min, sec.Max)
		if !sec.inFrustum {
			stats.FrustumCulled++
			continue
		}
		sec.occluded = false
		for _, v := range volumes {
			if v.occludesAABB(sec.Min, sec.Max) {
				sec.occluded = true
				break
			}
		}
		if sec.occluded {
			stats.AntiPortalCulled++
			continue
		}
		center := mgl32.Vec3{
			(sec.Min[0] + sec.Max[0]) * 0.5,
			(sec.Min[1] + sec.Max[1]) * 0.5,
			(sec.Min[2] + sec.Max[2]) * 0.5,
		}
		sec.distSq = center.Sub(eye).LenSqr()
		vis = append(vis, sec)
	}
	sort.Slice(vis, func(i, j int) bool {
		return vis[i].distSq < vis[j].distSq
	})
	stats.VisibleSectors = len(vis)
	return vis
}

func (s *Scene) hasWaterPlanes() bool {
	for _, sec := range s.Sectors {
		for _, p := range sec.Planes {
			if p.Type == PlaneWater {
				return true
			}
		}
	}
	return false
}

// RenderSavePreviewBMP renders the current 3D view into the 512x256 save-preview
// FBO and encodes a 24-bit bottom-up BGR .BMP (393,270 bytes; doc 06 §7, S12 §3.2a).
func (s *Scene) RenderSavePreviewBMP(cam Camera, minute float32, weather WeatherOverride, r rules.Rules) ([]byte, error) {
	dev := s.State.Device()
	if !s.hasSavePreview {
		rt, err := dev.CreateRenderTarget(SavePreviewWidth, SavePreviewHeight, true)
		if err != nil {
			return nil, fmt.Errorf("rendering: create 512x256 save preview RT: %w", err)
		}
		s.savePreviewRT = rt
		s.hasSavePreview = true
	}
	if _, err := s.renderToTarget(s.savePreviewRT.FBO, cam, SavePreviewWidth, SavePreviewHeight, 0, minute, weather, r, false); err != nil {
		return nil, err
	}
	rgba := dev.ReadPixelsRGBA(0, 0, SavePreviewWidth, SavePreviewHeight)
	s.State.BindFramebuffer(0)
	return resources.MarshalBMP24(SavePreviewWidth, SavePreviewHeight, rgba)
}

// CaptureRGBA renders the scene into an offscreen FBO of (width, height) and
// returns top-down RGBA8 pixels (width*height*4 bytes).
func (s *Scene) CaptureRGBA(cam Camera, width, height int, minute float32, weather WeatherOverride, r rules.Rules) ([]byte, FrameStats, error) {
	if width <= 0 {
		width = platform.DefaultWidth
	}
	if height <= 0 {
		height = platform.DefaultHeight
	}
	dev := s.State.Device()
	rt, err := dev.CreateRenderTarget(width, height, true)
	if err != nil {
		return nil, FrameStats{}, fmt.Errorf("rendering: create capture RT %dx%d: %w", width, height, err)
	}
	defer func() {
		s.State.BindFramebuffer(0)
		dev.DeleteRenderTarget(rt)
	}()

	stats, err := s.renderToTarget(rt.FBO, cam, width, height, 0, minute, weather, r, false)
	if err != nil {
		return nil, stats, err
	}
	rgba := dev.ReadPixelsRGBA(0, 0, width, height)
	return rgba, stats, nil
}

// PrewarmFrame renders one full frame (sky, terrain, props, actors, grass, UI
// batch) into a throw-away offscreen target with dt 0, so every shader
// permutation, texture upload and mesh the first visible frame needs is created
// during the loading screen instead of on the first gameplay frame. Nothing is
// presented and the scene's animated clocks do not advance.
func (s *Scene) PrewarmFrame(cam Camera, width, height int, minute float32, weather WeatherOverride, r rules.Rules) error {
	if width <= 0 {
		width = platform.DefaultWidth
	}
	if height <= 0 {
		height = platform.DefaultHeight
	}
	dev := s.State.Device()
	rt, err := dev.CreateRenderTarget(width, height, true)
	if err != nil {
		return fmt.Errorf("rendering: create prewarm RT %dx%d: %w", width, height, err)
	}
	defer func() {
		s.State.BindFramebuffer(0)
		dev.DeleteRenderTarget(rt)
	}()
	_, err = s.renderToTarget(rt.FBO, cam, width, height, 0, minute, weather, r, true)
	if err != nil {
		return err
	}
	// Particle and thunder planes (Unlit, vertex colour) appear only once an
	// effect runs: compile their variants now so the first one does not.
	for _, fog := range [...]FogMode{FogNone, FogLinear, FogHeight} {
		for _, at := range [...]bool{false, true} {
			if _, err := s.Shaders.Get(ShaderKey{Kind: ShaderStandard, Fog: fog, AlphaTest: at, VertexColor: true, Unlit: true}); err != nil {
				return err
			}
		}
	}
	// Pre-pool dynamic shadow meshes for all silhouette casters in s.Actors so
	// an actor entering the frustum after the loading screen reuses an existing
	// dynamic mesh instead of allocating a new GPU object mid-frame.
	needDyn := 0
	for i := range s.Actors {
		if c := s.Actors[i].Shadow; c != nil && c.Silhouette != nil {
			needDyn++
		}
	}
	for len(s.shadowDyn) < needDyn {
		id := dev.CreateMesh(nil, shadowVolumeLayout, nil, true)
		s.TrackMesh(id)
		s.shadowDyn = append(s.shadowDyn, id)
	}
	return nil
}

// Close releases all GPU resources owned by the Scene.
func (s *Scene) Close() {
	dev := s.State.Device()
	if s.Terrain != nil {
		s.Terrain.Destroy(dev)
	}
	if s.Grass != nil {
		s.Grass.Destroy(dev)
	}
	if s.UI2D != nil {
		s.UI2D.Destroy(dev)
	}
	if s.Sky.batch != nil {
		s.Sky.batch.Destroy(dev)
		s.Sky.batch = nil
	}
	if s.Shaders != nil {
		s.Shaders.Close()
	}
	if s.hasWaterRefl {
		dev.DeleteRenderTarget(s.waterReflRT)
		s.hasWaterRefl = false
	}
	if s.rampRT.FBO != 0 {
		dev.DeleteRenderTarget(s.rampRT)
		s.rampRT = platform.RenderTarget{}
	}
	if s.hasSavePreview {
		dev.DeleteRenderTarget(s.savePreviewRT)
		s.hasSavePreview = false
	}
	if s.shadowQuadMesh != 0 {
		dev.DeleteMesh(s.shadowQuadMesh)
		s.shadowQuadMesh = 0
	}
	if s.whiteTex != 0 {
		dev.DeleteTexture(s.whiteTex)
		s.whiteTex = 0
	}
	if s.boneUBO != 0 {
		dev.DeleteUniformBuffer(s.boneUBO)
		s.boneUBO = 0
	}
	for _, m := range s.ownedMeshes {
		dev.DeleteMesh(m)
	}
	s.ownedMeshes = nil
	for _, t := range s.ownedTextures {
		dev.DeleteTexture(t)
	}
	s.ownedTextures = nil
}

// antiPortalVolume is a 5-plane occlusion frustum built from a .por quad and eye.
type antiPortalVolume struct {
	planes [5]mgl32.Vec4 // plane[0] = quad plane pointing away from eye; planes[1..4] = side planes pointing inward
}

func buildAntiPortalVolume(ap resources.AntiPortal, eye mgl32.Vec3) (antiPortalVolume, bool) {
	c := [4]mgl32.Vec3{
		ap.Corners[0],
		ap.Corners[1],
		ap.Corners[2],
		ap.Corners[3],
	}
	// Shipped .por quads list a triangle strip. Traversing its diagonals
	// as edges puts the centre on both side planes, so roundoff flips
	// the occluded half-space as the eye moves. Accept perimeter input too.
	if c[1].Sub(c[0]).Cross(c[2].Sub(c[0])).Dot(c[2].Sub(c[1]).Cross(c[3].Sub(c[1]))) < 0 {
		c[2], c[3] = c[3], c[2]
	}
	e1 := c[1].Sub(c[0])
	e2 := c[2].Sub(c[0])
	n := e1.Cross(e2)
	if n.Len() < 1e-4 {
		return antiPortalVolume{}, false
	}
	n = n.Normalize()

	// Ensure normal points away from eye (into the occluded shadow volume behind the quad).
	toEye := eye.Sub(c[0])
	if math.Abs(float64(toEye.Dot(n))) < 1e-3 {
		// Eye lies on the occluder plane -> zero projected area.
		return antiPortalVolume{}, false
	}
	if toEye.Dot(n) > 0 {
		n = n.Mul(-1)
		// Reverse quad winding so side-plane normals stay consistent.
		c[1], c[3] = c[3], c[1]
	}

	var vol antiPortalVolume
	vol.planes[0] = mgl32.Vec4{n[0], n[1], n[2], -n.Dot(c[0])}

	quadCenter := c[0].Add(c[1]).Add(c[2]).Add(c[3]).Mul(0.25)
	for i := 0; i < 4; i++ {
		a := c[i]
		b := c[(i+1)%4]
		sn := a.Sub(eye).Cross(b.Sub(eye))
		if sn.Len() < 1e-5 {
			return antiPortalVolume{}, false
		}
		sn = sn.Normalize()
		// Orient side plane normal to point inward toward the quad center.
		if sn.Dot(quadCenter.Sub(eye)) < 0 {
			sn = sn.Mul(-1)
		}
		vol.planes[i+1] = mgl32.Vec4{sn[0], sn[1], sn[2], -sn.Dot(eye)}
	}
	return vol, true
}

// occludesAABB returns true iff all 8 corners of [min, max] lie strictly inside
// the anti-portal's shadow volume behind the quad.
func (v antiPortalVolume) occludesAABB(min, max [3]float32) bool {
	corners := [8][3]float32{
		{min[0], min[1], min[2]},
		{max[0], min[1], min[2]},
		{min[0], max[1], min[2]},
		{max[0], max[1], min[2]},
		{min[0], min[1], max[2]},
		{max[0], min[1], max[2]},
		{min[0], max[1], max[2]},
		{max[0], max[1], max[2]},
	}
	for _, p := range v.planes {
		for _, c := range corners {
			if p[0]*c[0]+p[1]*c[1]+p[2]*c[2]+p[3] < 0 {
				return false
			}
		}
	}
	return true
}

// IsOccludedByAntiPortal tests whether an AABB is fully hidden behind ap when
// viewed from eye (exported for unit tests and scene debugging).
func IsOccludedByAntiPortal(ap resources.AntiPortal, eye mgl32.Vec3, min, max [3]float32) bool {
	vol, ok := buildAntiPortalVolume(ap, eye)
	if !ok {
		return false
	}
	return vol.occludesAABB(min, max)
}

func planeCenter(p RenderPlane) mgl32.Vec3 {
	if p.HasBounds {
		return mgl32.Vec3{
			(p.Min[0] + p.Max[0]) * 0.5,
			(p.Min[1] + p.Max[1]) * 0.5,
			(p.Min[2] + p.Max[2]) * 0.5,
		}
	}
	return mgl32.Vec3{p.Model[12], p.Model[13], p.Model[14]}
}

func billboardMatrix(model mgl32.Mat4, eye, camUp mgl32.Vec3) mgl32.Mat4 {
	pos := mgl32.Vec3{model[12], model[13], model[14]}
	scaleX := mgl32.Vec3{model[0], model[1], model[2]}.Len()
	scaleY := mgl32.Vec3{model[4], model[5], model[6]}.Len()
	scaleZ := mgl32.Vec3{model[8], model[9], model[10]}.Len()
	if scaleX < 1e-5 {
		scaleX = 1
	}
	if scaleY < 1e-5 {
		scaleY = 1
	}
	if scaleZ < 1e-5 {
		scaleZ = 1
	}
	toEye := eye.Sub(pos)
	if toEye.Len() < 1e-5 {
		return model
	}
	fwd := toEye.Normalize()
	right := camUp.Cross(fwd)
	if right.Len() < 1e-5 {
		right = mgl32.Vec3{1, 0, 0}
	} else {
		right = right.Normalize()
	}
	up := fwd.Cross(right).Normalize()
	return mgl32.Mat4{
		right[0] * scaleX, right[1] * scaleX, right[2] * scaleX, 0,
		up[0] * scaleY, up[1] * scaleY, up[2] * scaleY, 0,
		fwd[0] * scaleZ, fwd[1] * scaleZ, fwd[2] * scaleZ, 0,
		pos[0], pos[1], pos[2], 1,
	}
}

func createFullscreenQuad(dev platform.RenderDevice) platform.MeshID {
	verts := []float32{
		-1, -1,
		1, -1,
		1, 1,
		-1, 1,
	}
	layout := platform.VertexLayout{
		Stride: 8,
		Attrs:  []platform.VertexAttr{{Location: 0, Components: 2, Offset: 0}},
	}
	return dev.CreateMesh(floatsToBytes(verts), layout, []uint32{0, 1, 2, 0, 2, 3}, false)
}

// Occluders are the stage anti-portal volumes for one eye: the data the
// occluder test 0x615ED0 walks (stage +0x58 records, planes +0x38).
type Occluders []antiPortalVolume

// AppendOccluders appends the volumes of the scene's anti-portals for cam to
// dst (pass dst[:0] to reuse its storage).
func (s *Scene) AppendOccluders(dst Occluders, cam Camera) Occluders {
	out := dst
	if s == nil || len(s.AntiPortals) == 0 {
		return out
	}
	eye := cam.EyePosition()
	for _, ap := range s.AntiPortals {
		if vol, ok := buildAntiPortalVolume(ap, eye); ok {
			out = append(out, vol)
		}
	}
	return out
}

// SphereOccluded is 0x615ED0: the sphere (c, r) is occluded by a volume when
// n.c + d >= r for every one of its planes (all planes point into the shadow
// volume) [C: i52 1].
func (o Occluders) SphereOccluded(c [3]float32, r float32) bool {
	for _, v := range o {
		in := true
		for _, p := range v.planes {
			if p[0]*c[0]+p[1]*c[1]+p[2]*c[2]+p[3] < r {
				in = false
				break
			}
		}
		if in {
			return true
		}
	}
	return false
}
