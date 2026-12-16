package rendering

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"log/slog"
	"math"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
)

// StaticStageOptions configures loading a self-contained static stage without
// gameplay entities (docs/08-development-roadmap.md M2).
type StaticStageOptions struct {
	Stage       string // e.g. "S1L1" or "map/scenario1/S1L1"
	LightStage  string // optional explicit light stage override (e.g. "Normal_12")
	WaterLevel  int    // 0, 1, or 2
	WaterEMBM   bool
	ShadowLevel int  // 0..3
	EnableGrass bool // generate dynamic grass from .gri terrain
	// TextureQuality is the CONFIG texture detail (folder search order) when
	// SetTextureQuality is true; otherwise High as before.
	TextureQuality    resources.TextureQuality
	SetTextureQuality bool
	// PropModel resolves a .stg object to the model file the original loads
	// and the VFS directory to load it from (the object type's .pro Model in
	// item\<type dir>). An empty file keeps the ObjectFile lookup.
	PropModel func(p resources.StageProp) (file, dir string)
	// PropDecor reports class 6 decorations (type+0x02 == 6, the "Grass
	// Terrain Object" types): the original merges them per scene sector and
	// fades that batch with the camera distance (SectorFade, i39 2.7).
	PropDecor func(p resources.StageProp) bool
	// Day, when set, is the time-of-day schedule to light the stage with
	// instead of the stage's own <stage>.day. In a mission the original loads
	// only the world's MAP\<world>.day (0x4A5020 -> 0x4A7450, path
	// "MAP\" + world name + ".day"): S1L1w.day (Normal_06..Normal_Night) for
	// mission 1, never S1L1.day (Special_Night_1..3).
	Day *resources.DaySchedule
}

// StaticStage holds a loaded static stage (terrain, sectors, props, sky,
// lighting, anti-portals, and optional camera tracks) ready for live preview
// or headless pose capture.
type StaticStage struct {
	Prefix       string
	Scene        *Scene
	GRI          *resources.GRI
	Stage        *resources.Stage
	CameraTracks []resources.CameraTrack
	PropsLoaded  int
	PropsMissing int
	// ResolveTexture loads (once) and uploads a texture by name, searching
	// extraDirs; the scene owns the result. 0 when not found.
	ResolveTexture func(name string, extraDirs ...string) platform.TextureID
}

// LoadStaticStage loads a self-contained static scene for a stage directly from
// the read-only VFS (.gri, .stg/scenarioN.res, .por, .day, common/special .lgt/.sca,
// .cm, sky + static .SMO props, and textures).
func LoadStaticStage(dev platform.RenderDevice, fsys *vfs.FS, opts StaticStageOptions) (*StaticStage, error) {
	if fsys == nil {
		return nil, fmt.Errorf("rendering: nil VFS")
	}
	if strings.TrimSpace(opts.Stage) == "" {
		return nil, fmt.Errorf("rendering: empty stage name")
	}
	prefix, ok := resources.FindStagePrefix(fsys, opts.Stage)
	if !ok {
		return nil, fmt.Errorf("rendering: stage %q (.gri) not found in VFS", opts.Stage)
	}

	gri, err := resources.LoadGRI(fsys, prefix+".gri")
	if err != nil {
		return nil, fmt.Errorf("rendering: load terrain %s.gri: %w", prefix, err)
	}

	scene := NewScene(dev)
	scene.ForcedLightStage = opts.LightStage
	scene.Water.Level = opts.WaterLevel
	scene.Water.BumpEMBM = opts.WaterEMBM
	scene.Shadows.Level = opts.ShadowLevel

	quality := resources.QualityHigh
	if opts.SetTextureQuality {
		quality = opts.TextureQuality
	}
	texLoader := resources.NewTextureLoader(fsys, quality)
	stageDir := path.Dir(prefix)
	gpuTexCache := make(map[string]platform.TextureID)
	gpuTexMiss := make(map[string]struct{})

	resolveTex := func(name string, extraDirs ...string) platform.TextureID {
		name = strings.TrimSpace(name)
		if name == "" {
			return 0
		}
		key := strings.ToLower(name)
		if id, ok := gpuTexCache[key]; ok {
			return id
		}
		// A miss is cached per directory list: another caller may search
		// other directories (texture/particle) for the same name.
		missKey := key + "|" + strings.ToLower(strings.Join(extraDirs, ","))
		if _, miss := gpuTexMiss[missKey]; miss {
			return 0
		}
		decoded, _, err := texLoader.Load(name, extraDirs...)
		if err != nil {
			gpuTexMiss[missKey] = struct{}{}
			return 0
		}
		id := UploadTexture(dev, decoded, false, false)
		scene.TrackTexture(id)
		gpuTexCache[key] = id
		return id
	}

	// 1. Lighting & atmospheric scattering (.day, common.lgt/.sca, special.lgt/.sca).
	if opts.Day != nil {
		scene.Lights.Schedule = opts.Day
	} else if day, err := resources.LoadDay(fsys, prefix+".day"); err == nil {
		scene.Lights.Schedule = day
	}
	scene.Lights.BlendWeather = true // 0x4C02B0 blend over 60 game minutes
	if cl, err := resources.LoadLGT(fsys, "map/common.lgt"); err == nil {
		scene.Lights.CommonLights = cl
	}
	if cs, err := resources.LoadSCA(fsys, "map/common.sca"); err == nil {
		scene.Lights.CommonScatter = cs
	}
	if sl, err := resources.LoadLGT(fsys, "map/special.lgt"); err == nil {
		scene.Lights.SpecialLights = sl
	}
	if ss, err := resources.LoadSCA(fsys, "map/special.sca"); err == nil {
		scene.Lights.SpecialScatter = ss
	}

	// 2. Terrain meshes from .gri.
	// The sector colour map is <stage>_<sector name> (S1L1.PLN PMAT layer 3,
	// e.g. "S1L1_scene_sector_51" for .gri sector name "scene_sector_51"),
	// sampled with ADDRESSU/V = CLAMP (combine 0x12/0x13 stage 2, g7 Q5.4).
	stageName := path.Base(prefix)
	scene.Terrain = BuildTerrain(dev, gri, func(name string, isSectorMap bool) platform.TextureID {
		if isSectorMap {
			for _, n := range []string{stageName + "_" + name, name} {
				key := "clamp:" + strings.ToLower(n)
				if id, ok := gpuTexCache[key]; ok && id != 0 {
					return id
				}
				decoded, _, err := texLoader.Load(n, "TEXTURE/TERRAIN", stageDir)
				if err != nil {
					continue
				}
				id := UploadTexture(dev, decoded, true, false)
				scene.TrackTexture(id)
				gpuTexCache[key] = id
				return id
			}
			return 0
		}
		return resolveTex(name, "TEXTURE/TERRAIN", stageDir)
	})

	// 3. Dynamic grass from terrain planes.
	// No shipped texture is named "grass": without one the blades would draw
	// as white quads, so the placeholder is only built when it resolves.
	if opts.EnableGrass {
		if grassTex := resolveTex("grass", "TEXTURE/TERRAIN", "TEXTURE"); grassTex != 0 {
			scene.Grass = GenerateGrassFromGRI(dev, gri, grassTex, DefaultGrassConfig())
		}
	}

	// Texture effects (texteff.res, loader 0x4DEB70): the cloud layers' scroll
	// and the object models' effects. The original opens the file without an
	// absence check, so a load failure is reported.
	texEff, err := resources.LoadTexEffects(fsys)
	if err != nil {
		slog.Warn("rendering: texteff.res not loaded", "err", err)
	}
	scene.CloudFX = cloudEffects(texEff)

	// 4. Sky mesh + 2 scrolling cloud layers from .day.
	if sched := scene.Lights.Schedule; sched != nil {
		if sched.CloudTexture1 != "" {
			scene.CloudTex1 = resolveTex(sched.CloudTexture1, "TEXTURE", "TEXTURE/SKY", "TEXTURE/MISC")
		}
		if sched.CloudTexture2 != "" {
			scene.CloudTex2 = resolveTex(sched.CloudTexture2, "TEXTURE", "TEXTURE/SKY", "TEXTURE/MISC")
		}
		if sched.SkyMesh != "" {
			if smo, _, err := resources.LoadSMO(fsys, sched.SkyMesh); err == nil {
				planes := uploadSMOPlanes(dev, scene, smo, mgl32.Ident4(), PlaneOther, resolveTex)
				scene.SkyMeshes = append(scene.SkyMeshes, planes...)
			}
		}
	}

	// 4b. Moon billboard and sun flare art (0x4A7980 "moon01"; 0x6628A0
	// LFLARE sprites of the "lflare" atlas).
	// RS 4 addresses stage 0 with CLAMP.
	if dec, _, err := texLoader.Load("moon01", "texture/misc", "TEXTURE"); err == nil {
		scene.Sky.MoonTex = UploadTexture(dev, dec, true, false)
		scene.TrackTexture(scene.Sky.MoonTex)
	}
	if set, err := resources.LoadInterfacSet(fsys); err == nil {
		sprites := map[string]FlareSprite{}
		atlas := ""
		for _, e := range SunFlareElements {
			if row, ok := set.Sprite("LFLARE", e.Sprite); ok {
				sprites[e.Sprite] = FlareSprite{SX1: row.SrcX1, SY1: row.SrcY1, SX2: row.SrcX2, SY2: row.SrcY2}
				atlas = row.Texture
			}
		}
		if atlas != "" {
			if dec, _, err := texLoader.Load(atlas, "texture/misc", "TEXTURE"); err == nil {
				id := UploadTexture(dev, dec, true, false)
				scene.TrackTexture(id)
				scene.Sky.FlareTex, scene.Sky.FlareW, scene.Sky.FlareH = id, dec.Width, dec.Height
				scene.Sky.FlareSprites = sprites
			}
		}
	}

	// 5. Anti-portals (.por).
	if por, err := resources.LoadPOR(fsys, prefix+".por"); err == nil {
		scene.AntiPortals = por
	}

	// 6. Camera tracks (.cm).
	var tracks []resources.CameraTrack
	if cm, err := resources.LoadCM(fsys, prefix+".cm"); err == nil {
		tracks = cm
	}

	// 7. Stage sectors and static .SMO props (.stg or scenarioN.res fallback).
	ss := &StaticStage{
		Prefix:         prefix,
		Scene:          scene,
		GRI:            gri,
		CameraTracks:   tracks,
		ResolveTexture: resolveTex,
	}

	stg, err := resources.LoadSTG(fsys, prefix)
	if err == nil && stg != nil {
		ss.Stage = stg
		for _, sec := range stg.Sectors {
			z1, z2 := sec.Z1, sec.Z2
			if z1 == 0 && z2 == 0 {
				z1, z2 = -1024, 4096
			}
			scene.Sectors = append(scene.Sectors, &Sector{
				Name:   sec.Name,
				IndexX: sec.IndexX,
				IndexY: sec.IndexY,
				Min:    [3]float32{sec.X1, sec.Y1, z1},
				Max:    [3]float32{sec.X2, sec.Y2, z2},
			})
		}

		// Ensure at least one fallback sector exists if .stg had no CreateSceneSector blocks.
		if len(scene.Sectors) == 0 {
			scene.Sectors = append(scene.Sectors, &Sector{
				Name: "default_sector",
				Min:  scene.Terrain.Min,
				Max:  scene.Terrain.Max,
			})
		}

		// Stage point lights: each CreateLight joins the list of the sector it
		// names and lights only that sector's draw (i70 Q3).
		for _, l := range resources.LoadStageLights(fsys, prefix) {
			if l.Type != stageLightPoint {
				continue
			}
			if sec := scene.SectorByName(l.Sector); sec != nil {
				sec.Lights = append(sec.Lights, SectorLight{
					PointLight: BMPointLight([3]float32{l.X, l.Y, l.Z}, l.Red, l.Green, l.Blue, 1.0, l.Att, l.Radius),
					Group:      l.Group,
				})
			}
		}

		// Texture effects (texEff above) of the object models: matched by
		// model file name in the model loader 0x4B0F40.

		// Cache uploaded SMO submeshes by normalized filename so repeated props share GPU VBOs.
		type cachedSMO struct {
			planes []RenderPlane
			radius float32
		}
		smoCache := make(map[string]*cachedSMO)

		for propIdx, prop := range stg.Props {
			fileRef := prop.ObjectFile
			if fileRef == "" {
				fileRef = prop.ObjectName
			}
			if fileRef == "" {
				continue
			}
			// The object models live under item\ (item\Object\...): the .stg
			// Path is relative to it.
			propDir := strings.ReplaceAll(prop.Path, "\\", "/")
			dirs := []string{path.Join("item", propDir), propDir, stageDir}
			if opts.PropModel != nil {
				if f, d := opts.PropModel(prop); f != "" {
					fileRef, dirs = f, []string{d}
				}
			}
			// Skip skeletal models (.am1/.am2/.am3) and scripts: the engine's
			// world object drawer shows the skinned ones.
			ext := strings.ToLower(path.Ext(fileRef))
			if ext != "" && ext != ".smo" {
				continue
			}

			cacheKey := strings.ToLower(dirs[0] + "|" + strings.TrimSpace(fileRef))
			entry, cached := smoCache[cacheKey]
			if !cached {
				smo, _, err := resources.LoadSMO(fsys, fileRef, dirs...)
				if err != nil {
					smoCache[cacheKey] = nil
					ss.PropsMissing++
					continue
				}
				// [PORT] the folder (Vegetation\Trees\...) classifies the
				// alpha-tested props as well as the file name (the original
				// draws stage meshes through the material pass key).
				pt := classifyPropType(prop.Kind, prop.Path+prop.ObjectFile)
				planes := uploadSMOPlanes(dev, scene, smo, mgl32.Ident4(), pt, resolveTex)
				if pt == PlaneBillboard {
					// [PORT] tree props are 3D meshes in the object frame: keep the
					// alpha test and two sides of the billboard class but not
					// the camera-facing rotation.
					for i := range planes {
						planes[i].Type = PlaneOther
					}
				}
				for i := range planes {
					planes[i].Cull[3] = smoObjectRadius(smo, i)
				}
				applyTexEffect(planes, smo, texEff, fileRef, resolveTex)
				entry = &cachedSMO{planes: planes, radius: smo.Sphere[3]}
				smoCache[cacheKey] = entry
			}
			if entry == nil || len(entry.planes) == 0 {
				continue
			}

			model := propModelMatrix(prop)
			sec := findSectorForPoint(scene.Sectors, prop.X, prop.Y)
			rad := entry.radius * maxF32(prop.Scale, 1.0)
			if rad <= 0 {
				rad = 64
			}
			cullScale := prop.Scale // propModelMatrix: T * Rz * Ry * S
			if cullScale <= 0 {
				cullScale = 1
			}
			decor := opts.PropDecor != nil && opts.PropDecor(prop)
			for _, tpl := range entry.planes {
				inst := tpl
				inst.Name = prop.ObjectName
				inst.Model = model
				inst.Prop = int32(propIdx + 1)
				inst.Decor = decor
				if inst.Cull[3] > 0 {
					inst.Cull = [4]float32{prop.X, prop.Y, prop.Z, inst.Cull[3]*cullScale*cullSlack + 1}
				}
				inst.HasBounds = true
				inst.Min = [3]float32{prop.X - rad, prop.Y - rad, prop.Z - rad}
				inst.Max = [3]float32{prop.X + rad, prop.Y + rad, prop.Z + rad}
				sec.Planes = append(sec.Planes, inst)
				expandAABB(&sec.Min, &sec.Max, inst.Min)
				expandAABB(&sec.Min, &sec.Max, inst.Max)
				if decor {
					sec.addDecor(inst.Min, inst.Max)
				}
			}
			ss.PropsLoaded++
		}
	}

	return ss, nil
}

// stageLightPoint is the CreateLight light_type of a point light (the
// only type the shipped stages use; 0x5C5C30 maps it to D3DLIGHT_POINT).
const stageLightPoint = 3

// DefaultPose returns a sensible starting camera pose for the stage: the first
// keyframe of the first .cm camera track if present, otherwise an elevated
// overview centered on the terrain grid.
func (ss *StaticStage) DefaultPose() Pose {
	for _, tr := range ss.CameraTracks {
		if len(tr.Keyframes) > 0 {
			return PoseFromKeyframe(tr.Keyframes[0])
		}
	}
	cx := float32(ss.GRI.W) * resources.GridCellSize * 0.5
	cy := float32(ss.GRI.H) * resources.GridCellSize * 0.5
	cz := float32(ss.GRI.Height(ss.GRI.W/2, ss.GRI.H/2))
	return Pose{
		PivotX:   cx,
		PivotY:   cy,
		PivotZ:   cz + 40,
		HDirDeg:  45,
		VDirDeg:  30,
		RollDeg:  0,
		Distance: 700,
	}
}

// KeyframePose selects a specific camera track and keyframe index from the
// stage's .cm file. If trackName is empty, the first track is used.
func (ss *StaticStage) KeyframePose(trackName string, keyIndex int) (Pose, error) {
	if len(ss.CameraTracks) == 0 {
		return Pose{}, fmt.Errorf("rendering: stage %s has no .cm camera tracks", ss.Prefix)
	}
	var track *resources.CameraTrack
	if trackName == "" {
		track = &ss.CameraTracks[0]
	} else {
		for i := range ss.CameraTracks {
			if strings.EqualFold(ss.CameraTracks[i].TrackName, trackName) {
				track = &ss.CameraTracks[i]
				break
			}
		}
	}
	if track == nil {
		return Pose{}, fmt.Errorf("rendering: camera track %q not found", trackName)
	}
	if keyIndex < 0 || keyIndex >= len(track.Keyframes) {
		return Pose{}, fmt.Errorf("rendering: keyframe %d out of range [0,%d) in track %q", keyIndex, len(track.Keyframes), track.TrackName)
	}
	return PoseFromKeyframe(track.Keyframes[keyIndex]), nil
}

// Close releases GPU resources associated with the static stage.
func (ss *StaticStage) Close() {
	if ss != nil && ss.Scene != nil {
		ss.Scene.Close()
	}
}

// EncodePNG encodes top-down RGBA8 bytes into a PNG byte slice.
func EncodePNG(width, height int, rgba []byte) ([]byte, error) {
	if len(rgba) < width*height*4 {
		return nil, fmt.Errorf("rendering: RGBA buffer too small (%d < %d)", len(rgba), width*height*4)
	}
	img := &image.NRGBA{
		Pix:    rgba[:width*height*4],
		Stride: width * 4,
		Rect:   image.Rect(0, 0, width, height),
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// WriteCaptureFile writes top-down RGBA8 pixels to outPath as PNG or 24-bit BMP
// (selected by file extension, defaulting to PNG).
func WriteCaptureFile(outPath string, width, height int, rgba []byte) error {
	if dir := filepath.Dir(outPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	var data []byte
	var err error
	if strings.EqualFold(filepath.Ext(outPath), ".bmp") {
		data, err = resources.MarshalBMP24(width, height, rgba)
	} else {
		data, err = EncodePNG(width, height, rgba)
	}
	if err != nil {
		return err
	}
	return os.WriteFile(outPath, data, 0o644)
}

func uploadSMOPlanes(
	dev platform.RenderDevice,
	scene *Scene,
	smo *resources.SMO,
	model mgl32.Mat4,
	planeType PlaneType,
	resolveTex func(name string, extraDirs ...string) platform.TextureID,
) []RenderPlane {
	// Resolve SMO texture table (preferring embedded images when present).
	texIDs := make([]platform.TextureID, len(smo.Textures))
	for i, t := range smo.Textures {
		if len(t.Embedded) > 0 {
			if dec, err := resources.DecodeImageBytes(t.Embedded); err == nil {
				id := UploadTexture(dev, dec, false, false)
				scene.TrackTexture(id)
				texIDs[i] = id
				continue
			}
		}
		if t.Name != "" && resolveTex != nil {
			texIDs[i] = resolveTex(t.Name, "TEXTURE", "TEXTURE/OBJECT", "model", "Object", "TEXTURE/ITEM", "TEXTURE/UNIT")
		}
	}

	planes := make([]RenderPlane, 0, len(smo.Objects))
	for _, obj := range smo.Objects {
		if len(obj.Vertices) == 0 || len(obj.Triangles) == 0 {
			continue
		}
		verts := make([]float32, 0, len(obj.Vertices)*12)
		for _, v := range obj.Vertices {
			verts = append(verts,
				v.Position[0], v.Position[1], v.Position[2],
				v.Normal[0], v.Normal[1], v.Normal[2],
				v.UV[0], v.UV[1],
				1, 1, 1, 1,
			)
		}
		indices := make([]uint32, len(obj.Triangles))
		for i, idx := range obj.Triangles {
			indices[i] = uint32(idx)
		}
		meshID := dev.CreateMesh(floatsToBytes(verts), StandardVertexLayout, indices, false)
		scene.TrackMesh(meshID)

		var tex0 platform.TextureID
		if obj.TextureIndex >= 0 && int(obj.TextureIndex) < len(texIDs) {
			tex0 = texIDs[obj.TextureIndex]
		}
		diff := MaterialDiffuse(obj.Colors[1]) // blocks are ARGB: ambient, diffuse, specular, emissive
		planes = append(planes, RenderPlane{
			Type:        planeType,
			Mesh:        meshID,
			Model:       model,
			Diffuse:     diff,
			Tex0:        tex0,
			Transparent: diff[3] < 0.99 || planeType == PlaneWater,
			AlphaTest:   planeType == PlaneBillboard || planeType == PlaneParticles,
			DoubleSided: planeType == PlaneWall || planeType == PlaneBillboard || planeType == PlaneWater,
			Fog:         FogLinear,
		})
	}
	return planes
}

// applyTexEffect is the texture-effect pass of the model loader 0x4B0F40
// for one .SMO: the model table name (the file name without directory and
// extension; 0x5AFDD0 appends ".SMO") is looked up in texteff.res
// (0x4DFF70, _stricmp on ModelName); for every model material k (1-based,
// one per .SMO object) the first of the effect's six blocks with MaterialID
// k replaces the material: its stage textures are loaded from the block's
// first LayerTextureName (+0x3C1 + 0x84*block, the same name for every
// layer), flags |= 0x100 (alpha reference 4) and combine = id | 0x01000000
// | block << 16. Stage 0 of the block then drives the plane's texture
// matrix, its colour / alpha operations and the TEXTUREFACTOR alpha
// (0x5FA360). planes are uploadSMOPlanes' planes of smo.
func applyTexEffect(planes []RenderPlane, smo *resources.SMO, te *resources.TexEffects, file string,
	resolveTex func(name string, extraDirs ...string) platform.TextureID) {
	base := path.Base(strings.ReplaceAll(file, "\\", "/"))
	base = strings.TrimSuffix(base, path.Ext(base))
	id := te.Lookup(base)
	if id == 0 {
		return
	}
	eff := te.ByID(id)
	pi := 0
	for oi := range smo.Objects {
		obj := &smo.Objects[oi]
		if len(obj.Vertices) == 0 || len(obj.Triangles) == 0 {
			continue // uploadSMOPlanes made no plane for it
		}
		p := &planes[pi]
		pi++
		j, ok := eff.Material(oi + 1)
		if !ok || len(eff.Materials[j].Layers) == 0 {
			continue
		}
		blk := &eff.Materials[j]
		if resolveTex != nil {
			if t := resolveTex(blk.Layers[0].Texture, "TEXTURE", "TEXTURE/OBJECT", "TEXTURE/ITEM", "model", "Object"); t != 0 {
				p.Tex0 = t
			}
		}
		p.AlphaRef = AlphaRef(FlagSoftAlpha)
		p.Combine = CombineTexEffectBase | uint32(id) | uint32(j)<<16
		p.TexLayer = &blk.Layers[0]
		p.TexFactor = float32(uint8(blk.AlphaValue)) / 255
	}
}

func classifyPropType(kind, file string) PlaneType {
	l := strings.ToLower(kind + " " + file)
	switch {
	case strings.Contains(l, "water") || strings.Contains(l, "lake") || strings.Contains(l, "river"):
		return PlaneWater
	case strings.Contains(l, "wall") || strings.Contains(l, "gate") || strings.Contains(l, "tower") || strings.Contains(l, "castle"):
		return PlaneWall
	case strings.Contains(l, "road") || strings.Contains(l, "bridge"):
		return PlaneRoad
	case strings.Contains(l, "billboard") || strings.Contains(l, "tree") || strings.Contains(l, "bush"):
		return PlaneBillboard
	default:
		return PlaneOther
	}
}

func propModelMatrix(p resources.StageProp) mgl32.Mat4 {
	scale := p.Scale
	if scale <= 0 {
		scale = 1
	}
	t := mgl32.Translate3D(p.X, p.Y, p.Z)
	rz := mgl32.HomogRotate3DZ(float32(float64(p.HD) * math.Pi / 180.0))
	ry := mgl32.HomogRotate3DY(float32(float64(p.VD) * math.Pi / 180.0))
	s := mgl32.Scale3D(scale, scale, scale)
	return t.Mul4(rz).Mul4(ry).Mul4(s)
}

func findSectorForPoint(sectors []*Sector, x, y float32) *Sector {
	for _, sec := range sectors {
		if x >= sec.Min[0] && x <= sec.Max[0] && y >= sec.Min[1] && y <= sec.Max[1] {
			return sec
		}
	}
	// Fallback to nearest sector center.
	best := sectors[0]
	bestDist := float32(math.MaxFloat32)
	for _, sec := range sectors {
		cx := (sec.Min[0] + sec.Max[0]) * 0.5
		cy := (sec.Min[1] + sec.Max[1]) * 0.5
		d := (x-cx)*(x-cx) + (y-cy)*(y-cy)
		if d < bestDist {
			bestDist = d
			best = sec
		}
	}
	return best
}

func maxF32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

// cullSlack widens the cull spheres against float rounding.
const cullSlack = 1.01

// smoObjectRadius is the vertex radius (from the model origin) of the i-th
// non-empty object of smo, i.e. of uploadSMOPlanes' plane i.
func smoObjectRadius(smo *resources.SMO, i int) float32 {
	for oi := range smo.Objects {
		obj := &smo.Objects[oi]
		if len(obj.Vertices) == 0 || len(obj.Triangles) == 0 {
			continue
		}
		if i == 0 {
			var r float32
			for _, v := range obj.Vertices {
				r = max(r, vec3Len(v.Position))
			}
			return r
		}
		i--
	}
	return 0
}
