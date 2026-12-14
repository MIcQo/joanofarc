package rendering

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/rules"
)

func TestStateCacheDeduplicatesCalls(t *testing.T) {
	dev := platform.NewNullRenderDevice()
	sc := NewStateCache(dev)

	sc.UseProgram(1)
	sc.UseProgram(1)
	sc.BindTexture(0, 7)
	sc.BindTexture(0, 7)
	sc.SetCullState(platform.CullBack)
	sc.SetCullState(platform.CullBack)
	sc.SetDepthState(true, true, platform.CompareLessEqual)
	sc.SetDepthState(true, true, platform.CompareLessEqual)

	if sc.RedundantSkipped != 4 {
		t.Fatalf("RedundantSkipped = %d, want 4", sc.RedundantSkipped)
	}
	before := dev.StateChanges
	sc.Reset()
	sc.UseProgram(1)
	if dev.StateChanges <= before {
		t.Fatalf("expected UseProgram after Reset() to forward to device")
	}
}

func TestCameraPoseAndFrustum(t *testing.T) {
	pose, err := ParsePoseString("100,200,50,0,30,500")
	if err != nil {
		t.Fatalf("ParsePoseString(6): %v", err)
	}
	if pose.PivotX != 100 || pose.PivotY != 200 || pose.PivotZ != 50 || pose.Distance != 500 || pose.RollDeg != 0 {
		t.Fatalf("unexpected 6-field pose: %+v", pose)
	}
	pose7, err := ParsePoseString("10,20,30,90,45,5,250")
	if err != nil {
		t.Fatalf("ParsePoseString(7): %v", err)
	}
	if pose7.RollDeg != 5 || pose7.Distance != 250 {
		t.Fatalf("unexpected 7-field pose: %+v", pose7)
	}

	cam := NewCamera(pose, 1024, 768)
	fwd := cam.Forward()
	// Heading 0° -> +X horizontal, VDir 30° -> looking down (-Z).
	if fwd[0] <= 0.8 || math.Abs(float64(fwd[1])) > 1e-4 || fwd[2] >= -0.4 {
		t.Fatalf("unexpected forward for heading=0 vdir=30: %v", fwd)
	}
	eye := cam.EyePosition()
	// Eye should be behind pivot (-X) and above pivot (+Z).
	if eye[0] >= pose.PivotX || eye[2] <= pose.PivotZ {
		t.Fatalf("expected eye behind and above pivot: eye=%v pivot=(%v,%v,%v)", eye, pose.PivotX, pose.PivotY, pose.PivotZ)
	}

	refl := cam.ReflectAcrossZ(10)
	if math.Abs(float64(refl.EyePosition()[2]-(20-eye[2]))) > 1e-3 {
		t.Fatalf("reflected eye Z = %v, want %v", refl.EyePosition()[2], 20-eye[2])
	}

	fr := ExtractFrustum(cam.ViewProj())
	if !fr.IntersectsAABB([3]float32{90, 190, 40}, [3]float32{110, 210, 60}) {
		t.Fatalf("pivot AABB should be inside frustum")
	}
	if fr.IntersectsAABB([3]float32{-1500, 190, 40}, [3]float32{-1400, 210, 60}) {
		t.Fatalf("box far behind camera should be outside frustum")
	}
	if !fr.IntersectsSphere([3]float32{100, 200, 50}, 10) {
		t.Fatalf("pivot sphere should be inside frustum")
	}

	kfPose := PoseFromKeyframe(resources.CameraKeyframe{X: 1, Y: 2, Z: 3, HDir: 45, VDir: 25, RotA: 2, CamDist: 300})
	if kfPose.PivotX != 1 || kfPose.HDirDeg != 45 || kfPose.RollDeg != 2 || kfPose.Distance != 300 {
		t.Fatalf("PoseFromKeyframe mismatch: %+v", kfPose)
	}
}

func TestShaderPermutationsGLSL(t *testing.T) {
	cases := []struct {
		name     string
		key      ShaderKey
		wantVert string
		wantFrag string
	}{
		{
			name:     "skinned_height_fog_scatter_clip_alpha",
			key:      ShaderKey{Kind: ShaderStandard, Skinned: true, Fog: FogHeight, Scatter: true, ClipPlane: true, AlphaTest: true},
			wantVert: "layout(std140) uniform BoneBlock { mat4 uBones[140]; };",
			wantFrag: "uBeta1PlusBeta2",
		},
		{
			name:     "terrain_scatter",
			key:      ShaderKey{Kind: ShaderTerrain, Fog: FogLinear, Scatter: true},
			wantVert: "layout(location = 4) in vec2 aUV1;",
			wantFrag: "uHasSectorMap",
		},
		{
			name:     "sky_clip",
			key:      ShaderKey{Kind: ShaderSky, ClipPlane: true},
			wantVert: "uClipPlane",
			wantFrag: "uCloudOffset2",
		},
		{
			name:     "water_level2_embm",
			key:      ShaderKey{Kind: ShaderWater, Fog: FogLinear, WaterLevel: 2, WaterEMBM: true},
			wantVert: "vClipPos",
			wantFrag: "bumpOffset = embm",
		},
		{
			name:     "shadow_volume_skinned",
			key:      ShaderKey{Kind: ShaderShadowVolume, Skinned: true},
			wantVert: "aSkinPos3",
			wantFrag: "FragColor = vec4(0.0)",
		},
		{
			name:     "shadow_quad",
			key:      ShaderKey{Kind: ShaderShadowQuad},
			wantVert: "vec4(aPos, 0.0, 1.0)",
			wantFrag: "uShadowColor",
		},
		{
			name:     "ui2d",
			key:      ShaderKey{Kind: ShaderUI2D},
			wantVert: "uCanvasSize",
			wantFrag: "texture(uTex0, vUV) * vColor",
		},
	}

	dev := platform.NewNullRenderDevice()
	cache := NewShaderCache(dev)
	defer cache.Close()

	for _, tc := range cases {
		vs, fs := GenerateGLSL(tc.key)
		if !strings.Contains(vs, "#version 330 core") || !strings.Contains(fs, "#version 330 core") {
			t.Errorf("%s: missing #version 330 core header", tc.name)
		}
		if !strings.Contains(vs, tc.wantVert) {
			t.Errorf("%s: vert shader missing %q", tc.name, tc.wantVert)
		}
		if !strings.Contains(fs, tc.wantFrag) {
			t.Errorf("%s: frag shader missing %q", tc.name, tc.wantFrag)
		}
		id1, err := cache.Get(tc.key)
		if err != nil || id1 == 0 {
			t.Errorf("%s: cache.Get failed: id=%d err=%v", tc.name, id1, err)
		}
		id2, _ := cache.Get(tc.key)
		if id1 != id2 {
			t.Errorf("%s: cache did not return identical ProgramID (%d != %d)", tc.name, id1, id2)
		}
	}
	if cache.Count() != len(cases) {
		t.Fatalf("cache.Count() = %d, want %d", cache.Count(), len(cases))
	}
}

func TestLightControllerHardSwitchVsSmooth(t *testing.T) {
	lc := &LightController{
		Schedule: &resources.DaySchedule{
			Stages: []resources.DayStage{
				{Name: "Morning", StartTime: 360, Duration: 360},
				{Name: "Noon", StartTime: 720, Duration: 360},
			},
		},
		CommonLights: &resources.LightSet{
			ByStage: map[string][]resources.LightEntry{
				"Morning": {
					{IsOn: true, StageName: "Morning", Type: resources.LightAmbient, Red: 0.2, Green: 0.2, Blue: 0.3},
					{IsOn: true, StageName: "Morning", Type: resources.LightDirectional, Red: 0.8, Green: 0.6, Blue: 0.4, HDir: 0, VDir: 45},
				},
				"Noon": {
					{IsOn: true, StageName: "Noon", Type: resources.LightAmbient, Red: 0.6, Green: 0.6, Blue: 0.6},
					{IsOn: true, StageName: "Noon", Type: resources.LightDirectional, Red: 1.0, Green: 1.0, Blue: 1.0, HDir: 0, VDir: 90},
				},
			},
		},
		SpecialLights: &resources.LightSet{
			ByStage: map[string][]resources.LightEntry{
				"Rain": {
					{IsOn: true, StageName: "Rain", Type: resources.LightAmbient, Red: 0.15, Green: 0.18, Blue: 0.22},
					{IsOn: true, StageName: "Rain", Type: resources.LightDirectional, Red: 0.35, Green: 0.38, Blue: 0.42, HDir: 30, VDir: 60},
				},
			},
		},
	}

	// Runtime (0x4A7F70): at the start of Noon (720) the blend begins at
	// the previous stage (Morning, 0.2) and reaches Noon (0.6) after Duration.
	start := lc.Evaluate(720, WeatherNone, rules.Parity())
	if math.Abs(float64(start.AmbientColor[0]-0.2)) > 1e-4 {
		t.Fatalf("transition start ambient = %v, want 0.2", start.AmbientColor[0])
	}
	mid := lc.Evaluate(900, WeatherNone, rules.Parity())
	if math.Abs(float64(mid.AmbientColor[0]-0.4)) > 1e-3 {
		t.Fatalf("transition midpoint ambient = %v, want 0.4", mid.AmbientColor[0])
	}
	done := lc.Evaluate(1100, WeatherNone, rules.Parity())
	if done.StageName != "Noon" || math.Abs(float64(done.AmbientColor[0]-0.6)) > 1e-4 {
		t.Fatalf("transition end failed: %+v", done)
	}
	// Load path (0x4A5630): hard snap to the last started stage.
	snap := lc.EvaluateSnap(720, WeatherNone)
	if snap.StageName != "Noon" || math.Abs(float64(snap.AmbientColor[0]-0.6)) > 1e-4 {
		t.Fatalf("snap failed: %+v", snap)
	}
	snap = lc.EvaluateSnap(540, WeatherNone)
	if snap.StageName != "Morning" {
		t.Fatalf("snap at 540 = %s", snap.StageName)
	}

	// Weather override selects special.lgt Rain stage.
	rain := lc.Evaluate(720, WeatherRain, rules.Parity())
	if rain.StageName != "Rain" || math.Abs(float64(rain.AmbientColor[0]-0.15)) > 1e-4 {
		t.Fatalf("Rain weather override failed: %+v", rain)
	}
}

func makeSyntheticGRI(w, h int) *resources.GRI {
	n := (w + 1) * (h + 1)
	gri := &resources.GRI{
		W:           w,
		H:           h,
		Sectors:     1,
		SectorNames: []string{"test_sector_0"},
		Textures:    [][2]string{{"grass_base", ""}, {"dirt_blend", ""}},
	}
	for p := 0; p < 16; p++ {
		gri.Planes[p] = make([]byte, n)
	}
	for x := 0; x <= w; x++ {
		for y := 0; y <= h; y++ {
			i := gri.Index(x, y)
			if x < w && y < h {
				gri.Planes[0][i] = 1
			}
			// Put a terrain hole at cell (1, 1).
			if x == 1 && y == 1 {
				gri.Planes[0][i] = 0
			}
			gri.Planes[1][i] = 200
			gri.Planes[2][i] = 220
			gri.Planes[3][i] = 180
			gri.Planes[4][i] = 128
			// Encode height = int16(100 + x*10).
			z := uint16(int16(100 + x*10))
			gri.Planes[7][i] = byte(z & 0xFF)
			gri.Planes[8][i] = byte(z >> 8)
			gri.Planes[9][i] = 0
			gri.Planes[11][i] = 0
			if x >= w/2 {
				gri.Planes[13][i] = 1
			}
		}
	}
	return gri
}

func TestBuildTerrainAndDynamicGrass(t *testing.T) {
	dev := platform.NewNullRenderDevice()
	gri := makeSyntheticGRI(4, 4)

	terrain := BuildTerrain(dev, gri, nil)
	defer terrain.Destroy(dev)

	// 4x4 = 16 cells minus 1 hole = 15 cells -> 15 * 6 = 90 indices total.
	totalIndices := 0
	for _, b := range terrain.Batches {
		totalIndices += b.IndexCount
	}
	if totalIndices != 15*6 {
		t.Fatalf("terrain total indices = %d, want 90 (15 solid cells)", totalIndices)
	}
	if len(terrain.Batches) != 2 {
		t.Fatalf("terrain batches = %d, want 2 (split by secondTex 0 vs 1)", len(terrain.Batches))
	}

	cfg := DefaultGrassConfig()
	cfg.CellStep = 1
	cfg.FadeStart = 100
	cfg.FadeEnd = 300
	grass := GenerateGrassFromGRI(dev, gri, 0, cfg)
	defer grass.Destroy(dev)

	if len(grass.Patches) != 1 || grass.Patches[0].BladeCount != 15 {
		t.Fatalf("unexpected grass patches: %+v", grass.Patches)
	}
	center := mgl32.Vec3(grass.Patches[0].Center)
	grass.UpdateAlpha(center)
	if grass.Patches[0].Alpha != 1.0 {
		t.Fatalf("near grass alpha = %v, want 1.0", grass.Patches[0].Alpha)
	}
	grass.UpdateAlpha(center.Add(mgl32.Vec3{200, 0, 0}))
	if math.Abs(float64(grass.Patches[0].Alpha-0.5)) > 1e-3 {
		t.Fatalf("mid-distance grass alpha = %v, want 0.5", grass.Patches[0].Alpha)
	}
	grass.UpdateAlpha(center.Add(mgl32.Vec3{500, 0, 0}))
	if grass.Patches[0].Alpha != 0.0 {
		t.Fatalf("far grass alpha = %v, want 0.0", grass.Patches[0].Alpha)
	}
}

func TestAntiPortalCulling(t *testing.T) {
	// Vertical wall quad at X=100 spanning Y in [-50, 50], Z in [0, 100].
	ap := resources.AntiPortal{
		Corners: [4][3]float32{
			{100, -50, 0},
			{100, 50, 0},
			{100, 50, 100},
			{100, -50, 100},
		},
	}
	eye := mgl32.Vec3{0, 0, 50}

	// Small box strictly behind the wall at X in [150, 170], Y in [-10, 10], Z in [40, 60].
	if !IsOccludedByAntiPortal(ap, eye, [3]float32{150, -10, 40}, [3]float32{170, 10, 60}) {
		t.Fatalf("box directly behind anti-portal should be occluded")
	}
	// Box in front of the wall at X in [30, 50].
	if IsOccludedByAntiPortal(ap, eye, [3]float32{30, -10, 40}, [3]float32{50, 10, 60}) {
		t.Fatalf("box in front of anti-portal must not be occluded")
	}
	// Box protruding past the right edge of the wall (Y=200).
	if IsOccludedByAntiPortal(ap, eye, [3]float32{150, -10, 40}, [3]float32{170, 200, 60}) {
		t.Fatalf("box protruding outside anti-portal frustum must not be occluded")
	}
}

func TestScenePassOrderWaterStencilAndSavePreview(t *testing.T) {
	dev := platform.NewNullRenderDevice()
	scene := NewScene(dev)
	defer scene.Close()

	// Create a simple unit triangle mesh.
	triVerts := floatsToBytes([]float32{
		0, 0, 0, 0, 0, 1, 0, 0, 1, 1, 1, 1,
		50, 0, 0, 0, 0, 1, 1, 0, 1, 1, 1, 1,
		0, 50, 0, 0, 0, 1, 0, 1, 1, 1, 1, 1,
	})
	triMesh := dev.CreateMesh(triVerts, StandardVertexLayout, []uint32{0, 1, 2}, false)
	scene.TrackMesh(triMesh)

	scene.SkyMeshes = []RenderPlane{{Mesh: triMesh, Model: mgl32.Ident4()}}
	scene.Water = WaterOptions{Level: 2, WaterZ: 0}
	scene.Shadows = ShadowOptions{Level: 2}
	scene.Sectors = []*Sector{
		{
			Name: "sec0",
			Min:  [3]float32{0, 0, -50},
			Max:  [3]float32{200, 200, 150},
			Planes: []RenderPlane{
				{Name: "wall", Type: PlaneWall, Mesh: triMesh, Model: mgl32.Translate3D(100, 100, 0)},
				{Name: "water", Type: PlaneWater, Mesh: triMesh, Model: mgl32.Translate3D(100, 100, 0)},
				{Name: "smoke", Type: PlaneParticles, Mesh: triMesh, Transparent: true, Billboard: true, Model: mgl32.Translate3D(120, 100, 20)},
			},
		},
	}
	// One actor with a static #V volume under the stage's directional light.
	scene.Lights.CommonLights = &resources.LightSet{ByStage: map[string][]resources.LightEntry{"Noon": {
		{IsOn: true, StageName: "Noon", Type: resources.LightDirectional, Red: 1, Green: 1, Blue: 1, VDir: 60},
	}}}
	scene.ForcedLightStage = "Noon"
	scene.Actors = []RenderPlane{{Name: "unit", Type: PlaneActor, Mesh: triMesh, Model: mgl32.Translate3D(100, 100, 0),
		Shadow: &ShadowCaster{Volume: []platform.MeshID{triMesh}, HeightGate: ShadowHeightGate}}}
	scene.AddOrdered(RenderPlane{Name: "late", Type: PlaneOther, Mesh: triMesh, Transparent: true, OrderKey: 5, Model: mgl32.Translate3D(110, 100, 10)})
	scene.UI2D.DrawRect(10, 10, 200, 40, [4]float32{1, 1, 1, 0.8})

	cam := NewCamera(Pose{PivotX: 100, PivotY: 100, PivotZ: 10, HDirDeg: 0, VDirDeg: 25, Distance: 300}, 1280, 720)
	stats, err := scene.RenderFrame(cam, 1280, 720, 1.0/30.0, 720, WeatherNone, rules.Parity())
	if err != nil {
		t.Fatalf("RenderFrame failed: %v", err)
	}

	wantOrder := []string{
		"skybox",
		"lights",
		"sort_cull_sectors",
		"opaque_front_to_back",
		"actors",
		"stencil_shadows", // h7 5.2: shadows follow the opaque actors, before transparents
		"transparent_back_to_front",
		"render_order",
		"ui_2d",
	}
	if len(stats.PassOrder) != len(wantOrder) {
		t.Fatalf("PassOrder = %v, want %v", stats.PassOrder, wantOrder)
	}
	for i := range wantOrder {
		if stats.PassOrder[i] != wantOrder[i] {
			t.Fatalf("PassOrder[%d] = %q, want %q", i, stats.PassOrder[i], wantOrder[i])
		}
	}
	if !stats.WaterReflected {
		t.Fatalf("expected Water Level 2 reflection pass to run")
	}
	if stats.OpaqueDraws != 2 || stats.ActorDraws != 1 || stats.TransparentDraws != 1 || stats.OrderedDraws != 1 || stats.UI2DDraws != 1 {
		t.Fatalf("unexpected draw stats: %+v", stats)
	}
	// 1 shadow caster -> front + back + fullscreen shadow quad = 3 draws.
	if stats.ShadowVolumeDraws != 3 {
		t.Fatalf("ShadowVolumeDraws = %d, want 3", stats.ShadowVolumeDraws)
	}

	// Verify 1024x768 virtual canvas letterboxing on 1280x720 (pillarboxed to 960x720 at X=160).
	vpParity := VirtualViewport(1280, 720, false)
	if vpParity != (ViewportRect{X: 160, Y: 0, W: 960, H: 720}) {
		t.Fatalf("VirtualViewport parity 1280x720 = %+v, want {160 0 960 720}", vpParity)
	}
	vpWide := VirtualViewport(1280, 720, true)
	if vpWide != (ViewportRect{X: 0, Y: 0, W: 1280, H: 720}) {
		t.Fatalf("VirtualViewport widescreen 1280x720 = %+v", vpWide)
	}

	// Verify 512x256 save preview BMP exact size (54-byte header + 512*256*3 = 393,270 bytes).
	bmp, err := scene.RenderSavePreviewBMP(cam, 720, WeatherNone, rules.Parity())
	if err != nil {
		t.Fatalf("RenderSavePreviewBMP failed: %v", err)
	}
	if len(bmp) != 393270 || bmp[0] != 'B' || bmp[1] != 'M' {
		t.Fatalf("RenderSavePreviewBMP len=%d header=%q, want 393270 'BM'", len(bmp), bmp[:2])
	}
}

func TestLoadStaticStageAndCapture(t *testing.T) {
	root := t.TempDir()
	stageDir := filepath.Join(root, "map", "scenario1")
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "model"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Write minimal .gri (2x2 grid).
	if err := os.WriteFile(filepath.Join(stageDir, "S1L1.gri"), buildMinimalGRIBytes(2, 2), 0o644); err != nil {
		t.Fatal(err)
	}
	// Write minimal .stg with 1 sector and 1 prop.
	stg := `
CreateStage
{
	GridX : 2;
	GridY : 2;
}
CreateSceneSector
{
	Name : S1L1_sec0;
	IndexX : 0;
	IndexY : 0;
	X1 : 0;
	X2 : 256;
	Y1 : 0;
	Y2 : 256;
}
CreateProp
{
	ObjectName : barrel01;
	ObjectFile : prop.smo;
	X : 64;
	Y : 64;
	Z : 10;
	HD : 45;
	VD : 0;
	Scale : 1;
}
`
	if err := os.WriteFile(filepath.Join(stageDir, "S1L1.stg"), []byte(stg), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "model", "prop.smo"), buildMinimalSMOBytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	// Write minimal .cm camera track.
	cm := `
CreateCameraAnimatedTrack
{
	MAP_NAME : S1L1;
	TRACK_NAME : intro;
	FRAME_TIME : 0;
	X : 64;
	Y : 64;
	Z : 20;
	H_DIR : 30;
	V_DIR : 25;
	ROT_A : 0;
	CAM_DIST : 250;
}
`
	if err := os.WriteFile(filepath.Join(stageDir, "S1L1.cm"), []byte(cm), 0o644); err != nil {
		t.Fatal(err)
	}
	// Write .day + map/common.lgt.
	day := "StageCount : 1\nStageName : Normal_12\nStartTime : 720\nDuration : 120\n"
	if err := os.WriteFile(filepath.Join(stageDir, "S1L1.day"), []byte(day), 0o644); err != nil {
		t.Fatal(err)
	}
	lgt := "LightNum : 2\nStageNum : 1\nIsOn : 1\nStageName : Normal_12\nType : 0\nRed : 0.4\nGreen : 0.4\nBlue : 0.45\nAlpha : 1\nHDir : 0\nVDir : 0\nIsOn : 1\nStageName : Normal_12\nType : 1\nRed : 1.0\nGreen : 0.95\nBlue : 0.9\nAlpha : 1\nHDir : 45\nVDir : 90\n"
	if err := os.WriteFile(filepath.Join(root, "map", "common.lgt"), []byte(lgt), 0o644); err != nil {
		t.Fatal(err)
	}

	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatalf("vfs.OpenDir: %v", err)
	}
	dev := platform.NewNullRenderDevice()
	ss, err := LoadStaticStage(dev, fsys, StaticStageOptions{
		Stage:       "S1L1",
		EnableGrass: true,
		ShadowLevel: 2,
	})
	if err != nil {
		t.Fatalf("LoadStaticStage: %v", err)
	}
	defer ss.Close()

	if ss.PropsLoaded != 1 || ss.PropsMissing != 0 {
		t.Fatalf("PropsLoaded=%d PropsMissing=%d, want 1/0", ss.PropsLoaded, ss.PropsMissing)
	}
	pose, err := ss.KeyframePose("intro", 0)
	if err != nil || pose.HDirDeg != 30 || pose.Distance != 250 {
		t.Fatalf("KeyframePose failed: pose=%+v err=%v", pose, err)
	}

	cam := NewCamera(pose, 64, 48)
	rgba, stats, err := ss.Scene.CaptureRGBA(cam, 64, 48, 720, WeatherNone, rules.Parity())
	if err != nil {
		t.Fatalf("CaptureRGBA: %v", err)
	}
	if len(rgba) != 64*48*4 {
		t.Fatalf("RGBA len = %d, want %d", len(rgba), 64*48*4)
	}
	if stats.ActiveLightStage != "Normal_12" {
		t.Fatalf("ActiveLightStage = %q, want Normal_12", stats.ActiveLightStage)
	}

	outPNG := filepath.Join(t.TempDir(), "out.png")
	if err := WriteCaptureFile(outPNG, 64, 48, rgba); err != nil {
		t.Fatalf("WriteCaptureFile(png): %v", err)
	}
	pngBytes, err := os.ReadFile(outPNG)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil || img.Bounds().Dx() != 64 || img.Bounds().Dy() != 48 {
		t.Fatalf("decoded PNG invalid: bounds=%v err=%v", img, err)
	}
}

func buildMinimalGRIBytes(w, h int) []byte {
	var buf bytes.Buffer
	writeI32 := func(v int32) { _ = binary.Write(&buf, binary.LittleEndian, v) }
	writeI32(int32(w))
	writeI32(int32(h))
	writeI32(0) // reserved
	writeI32(0) // sectors
	writeI32(0) // textures

	n := (w + 1) * (h + 1)
	for p := 0; p < 16; p++ {
		for x := 0; x <= w; x++ {
			for y := 0; y <= h; y++ {
				var v byte
				if p == 0 && x < w && y < h {
					v = 1
				} else if p >= 1 && p <= 3 {
					v = 200
				}
				buf.WriteByte(v)
			}
		}
		buf.Write([]byte{0xFF, 0x00})
		_ = n
	}
	return buf.Bytes()
}

func buildMinimalSMOBytes() []byte {
	var buf bytes.Buffer
	writeI32 := func(v int32) { _ = binary.Write(&buf, binary.LittleEndian, v) }
	writeF32 := func(v float32) { _ = binary.Write(&buf, binary.LittleEndian, v) }
	writeU16 := func(v uint16) { _ = binary.Write(&buf, binary.LittleEndian, v) }

	writeI32(500) // version
	writeI32(1)   // 1 object
	writeI32(0)   // 0 textures
	writeI32(0)   // reserved
	// global sphere
	writeF32(0)
	writeF32(0)
	writeF32(0)
	writeF32(10)
	// object 0: 1 tri, 3 verts
	writeI32(1)
	writeI32(3)
	for i := 0; i < 16; i++ {
		writeF32(1)
	}
	writeF32(0)
	writeF32(0)
	writeF32(0)
	writeF32(10)
	writeI32(-1) // texIdx
	writeU16(0)
	writeU16(1)
	writeU16(2)
	verts := [3][8]float32{
		{0, 0, 1, 0, 0, 0, 0, 0},
		{0, 0, 1, 10, 0, 0, 1, 0},
		{0, 0, 1, 0, 10, 0, 0, 1},
	}
	for _, v := range verts {
		for _, f := range v {
			writeF32(f)
		}
	}
	return buf.Bytes()
}

func TestPerspectiveLHAndNear(t *testing.T) {
	if MissionNear != 4 || MissionFar != 4096 {
		t.Fatal("mission clip planes")
	}
	m := PerspectiveLH(float32(math.Pi/2), 2, 4, 4096)
	if math.Abs(float64(m[5])-1) > 1e-6 || math.Abs(float64(m[0])-0.5) > 1e-6 || m[11] != 1 ||
		math.Abs(float64(m[10])-4096.0/4092) > 1e-5 || math.Abs(float64(m[14])+4*4096.0/4092) > 1e-3 {
		t.Fatalf("LH proj = %v", m)
	}
	if math.Abs(float64(FOVFromPoseParam(1))-math.Pi/4) > 1e-6 {
		t.Fatal("fov param")
	}
}

func TestDefaultFOVMatchesPoseParam(t *testing.T) {
	if d := math.Abs(float64(FOVFromPoseParam(1.0)) - float64(DefaultFOVDeg)*math.Pi/180); d > 1e-6 {
		t.Fatalf("default fov mismatch %v", d)
	}
	if y := 1 / math.Tan(float64(FOVFromPoseParam(1.0))/2); math.Abs(y-2.4142136) > 1e-5 {
		t.Fatalf("yScale %v", y)
	}
}

// TestSkyboxBindsFallbackTexturesWithoutClouds: the sky shader samples
// uTex1/uTex2 even when no cloud layers exist; the units must hold a texture
// (macOS GL: "GLD_TEXTURE_INDEX_2D is unloadable" for empty units).
func TestSkyboxBindsFallbackTexturesWithoutClouds(t *testing.T) {
	dev := platform.NewNullRenderDevice()
	scene := NewScene(dev)
	defer scene.Close()
	tri := dev.CreateMesh(floatsToBytes([]float32{
		0, 0, 0, 0, 0, 1, 0, 0, 1, 1, 1, 1,
		50, 0, 0, 0, 0, 1, 1, 0, 1, 1, 1, 1,
		0, 50, 0, 0, 0, 1, 0, 1, 1, 1, 1, 1,
	}), StandardVertexLayout, []uint32{0, 1, 2}, false)
	scene.TrackMesh(tri)
	scene.SkyMeshes = []RenderPlane{{Mesh: tri, Model: mgl32.Ident4()}}
	cam := NewCamera(Pose{PivotX: 0, PivotY: 0, PivotZ: 10, VDirDeg: 25, Distance: 300}, 640, 480)
	if _, err := scene.RenderFrame(cam, 640, 480, 1.0/30.0, 480, WeatherNone, rules.Parity()); err != nil {
		t.Fatal(err)
	}
	for _, u := range []int{1, 2} {
		if dev.BoundTex[u] == 0 {
			t.Fatalf("sky leaves texture unit %d empty", u)
		}
	}
}

// h7 1.3: FOGVERTEXMODE is NONE while the planar reflection renders.
func TestReflectionDisablesFog(t *testing.T) {
	if reflFog(true, FogLinear) != FogNone || reflFog(false, FogLinear) != FogLinear {
		t.Fatal("reflection pass must drop linear fog, the main pass keep it")
	}
}

// h7 section 3: ambient lights add into RS AMBIENT (clamped) instead of overwriting.
func TestAmbientLightsSum(t *testing.T) {
	lc := &LightController{CommonLights: &resources.LightSet{ByStage: map[string][]resources.LightEntry{"Noon": {
		{IsOn: true, Type: resources.LightAmbient, Red: 0.25, Green: 0.5, Blue: 0.75},
		{IsOn: true, Type: resources.LightAmbient, Red: 0.25, Green: 0.25, Blue: 0.5},
	}}}}
	st, ok := lc.EvaluateNamedStage("Noon")
	if !ok || st.AmbientColor != [3]float32{0.5, 0.75, 1} {
		t.Fatalf("ambient %v ok %v, want [0.5 0.75 1]", st.AmbientColor, ok)
	}
}

// 0x615ED0: a sphere is occluded when n.c + d >= r for every plane of a volume.
func TestOccludersSphere(t *testing.T) {
	ap := resources.AntiPortal{Corners: [4][3]float32{{100, -1000, -1000}, {100, 1000, -1000}, {100, 1000, 1000}, {100, -1000, 1000}}}
	vol, ok := buildAntiPortalVolume(ap, mgl32.Vec3{0, 0, 0})
	if !ok {
		t.Fatal("volume")
	}
	occ := Occluders{vol}
	if !occ.SphereOccluded([3]float32{400, 0, 0}, 200) {
		t.Fatal("sphere well behind the quad must be occluded")
	}
	if occ.SphereOccluded([3]float32{250, 0, 0}, 200) {
		t.Fatal("a sphere reaching the quad plane is not occluded")
	}
	if occ.SphereOccluded([3]float32{400, 3000, 0}, 200) {
		t.Fatal("a sphere outside the side planes is not occluded")
	}
	if Occluders(nil).SphereOccluded([3]float32{400, 0, 0}, 200) {
		t.Fatal("no volumes, no occlusion")
	}
}
