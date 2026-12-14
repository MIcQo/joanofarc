package rendering

import (
	"testing"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

func TestApplyTexEffectMaterials(t *testing.T) {
	obj := resources.SMOObject{Vertices: make([]resources.SMOVertex, 3), Triangles: []uint16{0, 1, 2}}
	smo := &resources.SMO{Objects: []resources.SMOObject{obj, {}, obj, obj}} // object 2 is empty: no plane
	planes := make([]RenderPlane, 3)                                         // objects 1, 3, 4
	te := &resources.TexEffects{List: []resources.TexEffect{
		{ID: 1, Model: "other"},
		{ID: 2, Model: "Waterfall01", Materials: []resources.TexEffectMaterial{
			{MaterialID: 3, Layers: []resources.TexEffectLayer{{Texture: "WaterFal01_01", VShiftPerSecond: -0.6, InitialUScale: 1, InitialVScale: 1}}},
			{MaterialID: 4, Layers: []resources.TexEffectLayer{{Texture: "WaterFal01_02", InitialUScale: 1, InitialVScale: 1}}},
		}},
	}}
	var asked []string
	applyTexEffect(planes, smo, te, `Object\Waterfall01\WATERFALL01.SMO`, func(name string, _ ...string) platform.TextureID {
		asked = append(asked, name)
		return platform.TextureID(len(asked) + 10)
	})
	if planes[0].TexLayer != nil || planes[0].Combine != 0 {
		t.Fatalf("material 1 has no block: %+v", planes[0])
	}
	if planes[1].TexLayer == nil || planes[1].Combine != CombineTexEffectBase|2 || planes[1].Tex0 != 11 || planes[1].AlphaRef != AlphaRef(FlagSoftAlpha) {
		t.Fatalf("material 3: %+v", planes[1])
	}
	if planes[2].Combine != CombineTexEffectBase|2|1<<16 || planes[2].Tex0 != 12 {
		t.Fatalf("material 4: %+v", planes[2])
	}
	if len(asked) != 2 || asked[0] != "WaterFal01_01" {
		t.Fatalf("textures %v", asked)
	}
	// The matrix follows the game clock only (no dt): 2 ms and 33 ms frame
	// sequences reaching the same clock give the same shift.
	var a, b [4]float32
	for c := uint32(0); c <= 990; c += 2 {
		a, _ = resources.TexEffectUV(planes[1].TexLayer, c)
	}
	for c := uint32(0); c <= 990; c += 33 {
		b, _ = resources.TexEffectUV(planes[1].TexLayer, c)
	}
	if a != b {
		t.Fatalf("2 ms %v vs 33 ms %v", a, b)
	}
}
