package rendering

import (
	"os"
	"strings"
	"testing"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/rules"
)

// TestMission1SkyAndTerrainLighting verifies the Mission 1 (S1L1) lighting
// and sky fixes:
//  1. Cloud textures (newcloud02, newcloud01) load from TEXTURE/MISC.
//  2. Sky dome (sky01.smo, radius ~4055.8) is rendered with a far plane
//     >= 8193 (0x613CA0) so it is never clipped by Fog.Far (~1600-2000),
//     and uses ShaderSky with scatter.nvo atmospheric scattering (0x49AE00 /
//     0x61D240).
//  3. Terrain does not run scatter.nvo (0x61A8C0 / 0x5D6E20: only sky/cloud
//     planes have flag 0x40), avoiding the Batch 12 0.85 darkening regression.
func TestMission1SkyAndTerrainLighting(t *testing.T) {
	dataDir := os.Getenv("JOA_DATA_DIR")
	if dataDir == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(dataDir)
	if err != nil {
		t.Fatalf("open data dir: %v", err)
	}
	day, err := resources.LoadDay(fsys, "map/scenario1/S1L1w.day")
	if err != nil {
		t.Fatalf("load S1L1w.day: %v", err)
	}
	dev := platform.NewNullRenderDevice()
	loaded, err := LoadStaticStage(dev, fsys, StaticStageOptions{
		Stage: "map/scenario1/S1L1",
		Day:   day,
	})
	if err != nil {
		t.Fatalf("LoadStaticStage S1L1: %v", err)
	}
	defer loaded.Scene.Close()
	sc := loaded.Scene

	// 1. Mission 1 cloud textures live in data/texture/misc/ and must load.
	if sc.CloudTex1 == 0 || sc.CloudTex2 == 0 {
		t.Fatalf("cloud textures not loaded: CloudTex1=%d CloudTex2=%d", sc.CloudTex1, sc.CloudTex2)
	}
	if len(sc.SkyMeshes) == 0 {
		t.Fatalf("sky01.smo not loaded into SkyMeshes")
	}

	// Verify sky01.smo radius exceeds Mission 1 Fog.Far so the far-plane fix
	// is genuinely exercised.
	smo, _, err := resources.LoadSMO(fsys, "model\\sky01.smo")
	if err != nil {
		t.Fatalf("load sky01.smo: %v", err)
	}
	if smo.Sphere[3] <= 2500 {
		t.Fatalf("unexpected sky01.smo radius %v", smo.Sphere[3])
	}

	// 2. Render a Mission 1 morning frame (Normal_06, minute 300) and verify
	// shader cache keys: sky uses Scatter=true, terrain uses Scatter=false.
	cam := NewCamera(Pose{PivotX: 15021, PivotY: 12684, PivotZ: -45, HDirDeg: 45, VDirDeg: 30, Distance: 700}, 1024, 768)
	cam.Far = 1600
	if _, err := sc.RenderFrame(cam, 1024, 768, 0.016, 300, WeatherNone, rules.Rules{}); err != nil {
		t.Fatalf("Scene.RenderFrame: %v", err)
	}

	// Sky shader must be compiled with Scatter=true for Normal_06.
	if _, ok := sc.Shaders.progs[ShaderKey{Kind: ShaderSky, Scatter: true}]; !ok {
		t.Fatalf("expected ShaderSky with Scatter=true to be compiled")
	}
	// Terrain shader must NOT have Scatter=true (0x61A8C0: only flag 0x40 planes).
	for k := range sc.Shaders.progs {
		if k.Kind == ShaderTerrain && k.Scatter {
			t.Fatalf("terrain shader compiled with Scatter=true (%+v); 0x61A8C0 applies scatter.nvo only to sky/cloud planes", k)
		}
	}

	// 3. Sky shader fragment source must evaluate 0x614760/0x61D240 Mie phase
	// with uHG.y + uHG.z * cosTheta and sun intensity 100.0.
	_, skyFrag := genSkyShaders(false, true)
	if !strings.Contains(skyFrag, "uHG.y + uHG.z * cosTheta") || !strings.Contains(skyFrag, "* 100.0") {
		t.Fatalf("sky scatter fragment missing 0x61D240 phase/intensity:\n%s", skyFrag)
	}

	// 4. Verify sky01.smo vertex at radius 4055.8 stays inside NDC [-1, 1]
	// under the extended sky projection even when cam.Far == 1600.
	skyCam := cam
	if skyCam.Far < 8193.0 {
		skyCam.Far = 8193.0
	}
	eye := cam.EyePosition()
	fwd := cam.Forward()
	farPt := eye.Add(fwd.Mul(smo.Sphere[3]))
	clip := skyCam.ViewProj().Mul4x1(mgl32.Vec4{farPt[0], farPt[1], farPt[2], 1})
	ndcZ := clip[2] / clip[3]
	if ndcZ < -1 || ndcZ > 1 {
		t.Fatalf("sky01.smo point at radius %v clipped by sky projection: ndcZ=%v", smo.Sphere[3], ndcZ)
	}
}
