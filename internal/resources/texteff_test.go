package resources

import (
	"os"
	"path/filepath"
	"testing"

	"joanofarc/internal/format/res"
	"joanofarc/internal/resources/vfs"
)

const texEffSample = "Version\t\t\t: 1.00\r\nNumMaterial\t\t: 2\r\nModelName               : river_sector1\r\n\r\n" +
	"MaterialID              : 1     \r\nNumLayers\t\t: 1\r\nAlphaValue\t\t: 200\r\nAlphaValuePerSecond\t: 0\r\n" +
	"AlphaArg1\t\t: texture\r\nAlphaArg2\t\t: diffuse\r\nAlphaOp\t\t\t: arg1\r\nColorArg1\t\t: texture\r\nColorArg2\t\t: diffuse\r\nColorOp\t\t\t: modulate\r\n" +
	"LayerNumFrames\t\t: 1\r\nLayerSecondsPerFrame\t: 0.0\r\nLayerNumTexture\t\t: 0\r\nLayerTextureName        : river\r\n" +
	"UShiftPerSecond\t\t: 0.0\r\nUWrap\t\t\t: true\r\nVShiftPerSecond\t\t: -0.3\r\nVWrap\t\t\t: true\r\n" +
	"IsBump\t\t\t: false\r\nIsCubeMap\t\t: false\r\nIsReflective\t: false\r\n" +
	"InitialUShift\t\t: 0.0\r\nInitialVShift\t\t: 0.0\r\nInitialUScale\t\t: 1.0\r\nInitialVScale\t\t: 1.0\r\nTextureCoordinate\t: NORMAL\r\n\r\n" +
	"MaterialID              : 2      \r\nNumLayers\t\t: 1\r\nAlphaValue\t\t: 80\r\nAlphaValuePerSecond\t: 0\r\n" +
	"AlphaArg1\t\t: tfactor\r\nAlphaArg2\t\t: tfactor\r\nAlphaOp\t\t\t: blendfactoralpha\r\nColorArg1\t\t: texture\r\nColorArg2\t\t: diffuse\r\nColorOp\t\t\t: bumpenvmap\r\n" +
	"LayerNumFrames\t\t: 1\r\nLayerSecondsPerFrame\t: 100\r\nLayerNumTexture\t\t: 65\r\nLayerTextureName        : lake\r\n" +
	"UShiftPerSecond\t\t: 0.5\r\nUWrap\t\t\t: false\r\nVShiftPerSecond\t\t: 0\r\nVWrap\t\t\t: true\r\n" +
	"IsBump\t\t\t: true\r\nBumpEnvMat00\t\t: 1.0\r\nBumpEnvMat01\t\t: 0\r\nBumpEnvMat10\t\t: 2.0\r\nBumpEnvMat11\t\t: 0\r\nBumpEnvLScale\t\t: 1\r\nBumpEnvLOffset\t\t: 0\r\n" +
	"IsCubeMap\t\t: false\r\nIsReflective\t: true\r\n" +
	"InitialUShift\t\t: 0.25\r\nInitialVShift\t\t: 0.0\r\nInitialUScale\t\t: 2.0\r\nInitialVScale\t\t: 1.0\r\nTextureCoordinate\t: OBJECT\r\n"

func TestParseTexEffectsPositional(t *testing.T) {
	b, err := res.Marshal(res.RES38, []res.RawEntry{{Name: "BIGRED", Payload: []byte(texEffSample)}, {Name: "ICE", Payload: []byte("Version : 1\r\nNumMaterial : 0\r\nModelName : ice\r\n")}})
	if err != nil {
		t.Fatal(err)
	}
	te, err := ParseTexEffects(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(te.List) != 2 || te.List[0].ID != 1 || te.List[1].ID != 2 {
		t.Fatalf("records %+v", te.List)
	}
	if got := te.Lookup("RIVER_SECTOR1"); got != 1 {
		t.Fatalf("Lookup = %d, want 1 (stricmp on ModelName, not the index name)", got)
	}
	if te.Lookup("BIGRED") != 0 || te.Lookup("Ice") != 2 {
		t.Fatal("lookup must use ModelName")
	}
	e := te.ByID(1)
	if len(e.Materials) != 2 {
		t.Fatalf("materials %d", len(e.Materials))
	}
	m0 := e.Materials[0]
	if m0.MaterialID != 1 || m0.AlphaValue != 200 || len(m0.Layers) != 1 {
		t.Fatalf("m0 %+v", m0)
	}
	l0 := m0.Layers[0]
	if l0.Texture != "river" || l0.VShiftPerSecond != -0.3 || l0.UWrap != 1 || l0.AlphaOp != 2 || l0.ColorOp != 4 || l0.AlphaArg1 != 2 || l0.AlphaArg2 != 0 {
		t.Fatalf("l0 %+v", l0)
	}
	l1 := e.Materials[1].Layers[0]
	if l1.AlphaOp != 0xE || l1.AlphaArg1 != 3 || l1.ColorOp != 0x16 || l1.UWrap != 3 || !l1.IsBump || l1.BumpEnvMat[2] != 2 ||
		!l1.IsReflective || l1.InitialUShift != 0.25 || l1.InitialUScale != 2 || l1.TexCoord != 1 || l1.NumTexture != 65 {
		t.Fatalf("l1 %+v", l1)
	}
	if j, ok := e.Material(2); !ok || j != 1 {
		t.Fatalf("Material(2) = %d %v", j, ok)
	}
	if _, ok := e.Material(3); ok {
		t.Fatal("Material(3) must miss")
	}
}

func TestTexEffectUV(t *testing.T) {
	l := &TexEffectLayer{VShiftPerSecond: -0.3, InitialUScale: 1, InitialVScale: 1}
	// fmod(t, 1000/s) * s / 1000: the shift wraps every 1000/|s| ms.
	for _, c := range []struct {
		ms   uint32
		want float32
	}{{0, 0}, {1000, -0.3}, {3000, -0.9}, {3333, -0.9999}, {3334, -0.0002}} {
		m, ok := TexEffectUV(l, c.ms)
		if !ok || m[0] != 1 || m[1] != 1 || m[2] != 0 {
			t.Fatalf("%d: %v %v", c.ms, m, ok)
		}
		if d := m[3] - c.want; d > 1e-4 || d < -1e-4 {
			t.Fatalf("%d ms: v shift %v, want %v", c.ms, m[3], c.want)
		}
	}
	if _, ok := TexEffectUV(&TexEffectLayer{InitialUScale: 1, InitialVScale: 1}, 500); ok {
		t.Fatal("identity layer sets no matrix")
	}
	if _, ok := TexEffectUV(&TexEffectLayer{VShiftPerSecond: 1, InitialUScale: 1, InitialVScale: 1, TexCoord: 1}, 500); ok {
		t.Fatal("OBJECT layer sets no matrix")
	}
	m, _ := TexEffectUV(&TexEffectLayer{UShiftPerSecond: 0.5, InitialUShift: 0.1, InitialUScale: 2, InitialVScale: 3}, 1500)
	if m != [4]float32{2, 3, 0.85, 0} {
		t.Fatalf("matrix %v", m)
	}
}

func TestShippedTexEffects(t *testing.T) {
	dir := os.Getenv("JOA_DATA_DIR")
	if dir == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	if _, err := os.Stat(filepath.Join(dir, "Resource", "texteff.res")); err != nil {
		t.Skip("no texteff.res")
	}
	fs, err := vfs.OpenDir(dir)
	if err != nil {
		t.Skip(err)
	}
	te, err := LoadTexEffects(fs)
	if err != nil {
		t.Fatal(err)
	}
	if len(te.List) != 51 {
		t.Fatalf("%d records", len(te.List))
	}
	id := te.Lookup("cloud_layer_1")
	if id == 0 {
		t.Fatal("cloud_layer_1 missing")
	}
	l := te.ByID(id).Materials[0].Layers[0]
	if l.Texture != "sky01" || l.VShiftPerSecond != -0.018 {
		t.Fatalf("cloud_layer_1 %+v", l)
	}
	w := te.ByID(te.Lookup("Waterfall01"))
	if w == nil || w.Materials[0].MaterialID != 3 || w.Materials[0].Layers[0].Texture != "WaterFal01_01" {
		t.Fatalf("Waterfall01 %+v", w)
	}
}
