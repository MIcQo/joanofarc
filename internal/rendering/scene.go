package rendering

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"sort"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
)

const (
	// CloudLayer1VShift and CloudLayer2VShift are the texture-effect V shifts
	// per second of cloud_layer_1 (sky01) and cloud_layer_2 (sky01a) in
	// Resource\texteff.res; the U shift is 0. CL_SPD is dead in the original
	// (i39 2.5).
	CloudLayer1VShift float32 = -0.018
	CloudLayer2VShift float32 = -0.012

	// WaterReflectionSize is the Water Level 2 real-time reflection FBO size
	// (doc 06 §2, §6: 1024x1024).
	WaterReflectionSize = 1024

	// SavePreviewWidth and SavePreviewHeight match the original 512x256
	// save-game preview render target (doc 06 §2, §7; S12 §3.2a).
	SavePreviewWidth  = 512
	SavePreviewHeight = 256
)

// AdvanceCloudScroll moves the two cloud layers' V offsets by dt seconds of
// their texteff.res V shifts. Offsets wrap to [0,1) (the textures wrap) so
// float32 precision does not decay over long sessions.
func AdvanceCloudScroll(v [2]float32, dt float32) [2]float32 {
	v[0] = wrapUnit(v[0] + dt*CloudLayer1VShift)
	v[1] = wrapUnit(v[1] + dt*CloudLayer2VShift)
	return v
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
	ShadowMesh  platform.MeshID // optional closed shadow-volume mesh for z-pass stencil shadows
	Model       mgl32.Mat4
	Diffuse     [4]float32
	Tex0        platform.TextureID
	Tex1        platform.TextureID
	Tex2        platform.TextureID
	Transparent bool
	AlphaTest   bool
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
	CloudV    [2]float32 // V offsets of cloud layers 1 and 2, wrapped to [0,1)
	WaterTime float32

	// World geometry & visibility.
	Terrain     *Terrain
	Grass       *GrassSystem
	Sectors     []*Sector
	AntiPortals []resources.AntiPortal
	Ordered     []RenderPlane
	PointLights []PointLight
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
	FogMode FogMode
	// Fog, when set, drives fog start/end and the far clip per frame
	// (FUN_005634E0, h7 section 1.3). Nil keeps the light stage's fog.
	Fog *FogDistance

	// Internal resources lazily created on demand.
	whiteTex       platform.TextureID
	shadowQuadMesh platform.MeshID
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

	s.CloudV = AdvanceCloudScroll(s.CloudV, dt)
	s.WaterTime += dt

	dev := s.State.Device()
	s.State.Reset()

	// Pass 2 (resolved early so sky and clear color match active stage): Light stage.
	light := s.resolveActiveLight(minute, weather, r)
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

	// Pass 2: Light stage marker (exact doc 06 §3 order).
	stats.PassOrder = append(stats.PassOrder, "lights")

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
				if p.ShadowMesh != 0 {
					shadowCasters = append(shadowCasters, p)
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
		if p.ShadowMesh != 0 {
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
	if s.Shadows.Level >= 2 && !r.ShadowMaps && len(shadowCasters) > 0 {
		draws, err := s.renderStencilShadows(shadowCasters, vp, light)
		if err != nil {
			return stats, err
		}
		stats.ShadowVolumeDraws = draws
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

	// Extra cameras (objective menu previews) before the UI.
	if includeUI && len(s.SubViews) > 0 {
		stats.PassOrder = append(stats.PassOrder, "sub_views")
		if err := s.renderSubViews(winW, winH, r, &stats); err != nil {
			return stats, err
		}
	}

	// Pass 8: 2D UI batcher on 1024x768 virtual canvas (doc 06 §3, §8).
	stats.PassOrder = append(stats.PassOrder, "ui_2d")
	if includeUI && s.UI2D != nil {
		n, err := s.UI2D.Flush(s.State, s.Shaders, winW, winH, r.WidescreenUI)
		if err != nil {
			return stats, err
		}
		stats.UI2DDraws = n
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
	ramp := s.rampTarget(winW, winH)
	if ramp {
		s.State.BindFramebuffer(s.rampRT.FBO)
		s.State.SetViewport(0, 0, winW, winH)
		s.State.SetColorMask(true, true, true, true)
		s.State.Device().Clear(true, true, true, [4]float32{0, 0, 0, 1})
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
	prog, err := s.Shaders.Get(ShaderKey{Kind: ShaderSky, ClipPlane: clip})
	if err != nil {
		return err
	}
	dev := s.State.Device()
	eye := cam.EyePosition()
	vp := cam.ViewProj()

	s.State.SetDepthState(false, false, platform.CompareAlways)
	s.State.SetBlendState(false, platform.BlendOne, platform.BlendZero)
	s.State.SetCullState(platform.CullNone)
	s.State.UseProgram(prog)
	dev.SetUniformMat4(prog, "uViewProj", vp)
	dev.SetUniformVec4(prog, "uClipPlane", clipPlane)
	dev.SetUniformVec3(prog, "uSkyTint", light.SkyTint)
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
	dev.SetUniformVec2(prog, "uCloudOffset1", [2]float32{0, s.CloudV[0]})
	dev.SetUniformVec2(prog, "uCloudOffset2", [2]float32{0, s.CloudV[1]})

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
	key := ShaderKey{
		Kind:      ShaderTerrain,
		Fog:       reflFog(clip, s.FogMode),
		Scatter:   light.Scatter.Enabled,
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
	prog, err := s.Shaders.Get(key)
	if err != nil {
		return err
	}
	dev := s.State.Device()

	if p.Transparent {
		s.State.SetDepthState(!p.NoDepth, false, platform.CompareLessEqual)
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
	diff := p.Diffuse
	if diff == ([4]float32{}) {
		diff = [4]float32{1, 1, 1, 1}
	}
	dev.SetUniformVec4(prog, "uMatDiffuse", diff)
	alphaRef := p.AlphaRef
	if alphaRef <= 0 {
		alphaRef = AlphaRef(0) // ALPHAFUNC >= 0x80 (4 for soft alpha, flags 0x100)
	}
	dev.SetUniformFloat(prog, "uAlphaRef", alphaRef)
	if len(p.Bones) > 0 {
		s.bindBones(prog, p.Bones)
	}
	s.uploadLightUniforms(prog, eye, light)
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
	key := ShaderKey{
		Kind:       ShaderWater,
		Fog:        s.FogMode,
		WaterLevel: uint8(level),
		WaterEMBM:  s.Water.BumpEMBM && s.Water.BumpTex != 0,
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
	diff := p.Diffuse
	if diff == ([4]float32{}) {
		diff = [4]float32{0.6, 0.75, 0.85, 0.78}
	}
	dev.SetUniformVec4(prog, "uMatDiffuse", diff)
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

// renderStencilShadows executes the z-pass stencil shadow volume algorithm
// (doc 06 §7, Q5.3: 0x5EE1D0, 0x5F1CC0):
//  1. Color writes off, depth write off, stencil enabled.
//  2. Per caster: draw front faces (CullBack) with StencilIncr, then back faces
//     (CullFront) with StencilDecr.
//  3. Color writes back on, draw fullscreen dark quad (alpha = light.ShadowAlpha)
//     where stencil > 0, resetting stencil to 0.
func (s *Scene) renderStencilShadows(casters []RenderPlane, vp mgl32.Mat4, light ActiveLightState) (int, error) {
	dev := s.State.Device()
	s.State.SetColorMask(false, false, false, false)
	s.State.SetDepthState(true, false, platform.CompareLess)
	s.State.SetBlendState(false, platform.BlendOne, platform.BlendZero)

	draws := 0
	for _, c := range casters {
		if c.ShadowMesh == 0 {
			continue
		}
		prog, err := s.Shaders.Get(ShaderKey{Kind: ShaderShadowVolume, Skinned: len(c.Bones) > 0})
		if err != nil {
			return draws, err
		}
		s.State.UseProgram(prog)
		dev.SetUniformMat4(prog, "uModel", c.Model)
		dev.SetUniformMat4(prog, "uViewProj", vp)
		if len(c.Bones) > 0 {
			s.bindBones(prog, c.Bones)
		}

		// ZBIAS 1 (0x5F1D05) -> glPolygonOffset(-1,-1) on volume draws.
		s.State.SetZBias(ShadowZBias)
		// Front faces (D3D CULL CW): INCRSAT on depth pass.
		s.State.SetCullState(platform.CullBack)
		s.State.SetStencilState(platform.StencilState{
			Enabled:   true,
			Func:      platform.CompareAlways,
			Ref:       1,
			FuncMask:  0xFFFFFFFF,
			WriteMask: 0xFFFFFFFF,
			SFail:     platform.StencilKeep,
			DPFail:    platform.StencilKeep,
			DPPass:    platform.StencilIncr,
		})
		dev.DrawMesh(c.ShadowMesh)
		draws++

		// Back faces: decrement-saturate stencil on depth pass.
		s.State.SetCullState(platform.CullFront)
		s.State.SetStencilState(platform.StencilState{
			Enabled:   true,
			Func:      platform.CompareAlways,
			Ref:       1,
			FuncMask:  0xFFFFFFFF,
			WriteMask: 0xFFFFFFFF,
			SFail:     platform.StencilKeep,
			DPFail:    platform.StencilKeep,
			DPPass:    platform.StencilDecr,
		})
		dev.DrawMesh(c.ShadowMesh)
		draws++
	}

	s.State.SetZBias(0)
	// Fullscreen shadow tint quad where stencil != 0 (i.e., > 0), resetting stencil.
	quadProg, err := s.Shaders.Get(ShaderKey{Kind: ShaderShadowQuad})
	if err != nil {
		return draws, err
	}
	s.State.SetColorMask(true, true, true, true)
	s.State.SetDepthState(false, false, platform.CompareAlways)
	s.State.SetCullState(platform.CullNone)
	s.State.SetBlendState(true, platform.BlendSrcAlpha, platform.BlendOneMinusSrcAlpha)
	s.State.SetStencilState(platform.StencilState{
		Enabled:   true,
		Func:      platform.CompareLess, // D3D LESS: Ref < Stencil (0x5F1CC0)
		Ref:       0,
		FuncMask:  0xFFFFFFFF,
		WriteMask: 0xFFFFFFFF,
		SFail:     platform.StencilReplace, // pass/fail/zfail = REPLACE(ref) clears the count
		DPFail:    platform.StencilReplace,
		DPPass:    platform.StencilReplace,
	})
	s.State.UseProgram(quadProg)
	dev.SetUniformVec4(quadProg, "uShadowColor", [4]float32{0, 0, 0, ShadowQuadAlpha / 255.0}) // quad alpha is a fixed 0x80 (RS 0xE, combine 0x20011)
	_ = light
	dev.DrawMesh(s.shadowQuadMesh)
	draws++

	s.State.SetStencilState(platform.StencilState{Enabled: false})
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

	ptCount := len(s.PointLights)
	if ptCount > 4 {
		ptCount = 4
	}
	dev.SetUniformInt(prog, "uPointCount", int32(ptCount))
	for i := 0; i < ptCount; i++ {
		pl := s.PointLights[i]
		dev.SetUniformVec3(prog, fmt.Sprintf("uPointPos[%d]", i), pl.Position)
		dev.SetUniformVec3(prog, fmt.Sprintf("uPointColor[%d]", i), pl.Color)
		dev.SetUniformVec3(prog, fmt.Sprintf("uPointAtt[%d]", i), pl.Att)
		dev.SetUniformFloat(prog, fmt.Sprintf("uPointRange[%d]", i), pl.Range)
	}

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
