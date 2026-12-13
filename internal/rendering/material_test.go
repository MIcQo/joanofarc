package rendering

import (
	"testing"

	"joanofarc/internal/platform"
)

func TestRSTable(t *testing.T) {
	st, _ := DecodeRS(RSOpaqueLit)
	if !st.Lighting || !st.ZWrite || st.Blend || st.AlphaTest {
		t.Fatalf("RS0 %+v", st)
	}
	st, _ = DecodeRS(RSAlphaLit)
	if !st.Blend || !st.AlphaTest || st.SrcBlend != D3DBlendSrcAlpha || st.DstBlend != D3DBlendInvSrcAlpha {
		t.Fatalf("RS1 %+v", st)
	}
	st, _ = DecodeRS(RSShadowVolume)
	if st.ZWrite || st.SrcBlend != D3DBlendZero || st.DstBlend != D3DBlendOne {
		t.Fatalf("RSD %+v", st)
	}
	st, _ = DecodeRS(RSSpecular)
	if !st.Specular {
		t.Fatal("RS 0x14 specular")
	}
	st, ok := DecodeRS(0x10000 | 0x25) // src=5 SRCALPHA, dst=2 ONE
	if !ok || st.SrcBlend != 5 || st.DstBlend != 2 || st.ZWrite {
		t.Fatalf("custom %+v", st)
	}
	st, _ = DecodeRS(0x10000 | 0x05)
	if st.DstBlend != D3DBlendZero {
		t.Fatal("custom dst index 0 -> ZERO")
	}
	if _, ok := DecodeRS(0x15); ok {
		t.Fatal("0x15 unknown")
	}
}

func TestFlags(t *testing.T) {
	if AlphaRefByte(0) != 0x80 || AlphaRefByte(0x100) != 4 {
		t.Fatal("alpha ref")
	}
	if ZBias(0x11) != 1 || CullFromFlags(0x11, false) != D3DCullCCW {
		t.Fatal("0x11")
	}
	if CullFromFlags(0, false) != D3DCullCW || CullFromFlags(0, true) != D3DCullCCW || CullFromFlags(2, true) != D3DCullNone {
		t.Fatal("cull")
	}
}

func TestCombineAndFilter(t *testing.T) {
	if k, id, v := ClassifyCombine(0x01030007); k != CombineClassTexEffect || id != 7 || v != 3 {
		t.Fatal("texeffect")
	}
	if k, _, _ := ClassifyCombine(CombineTerrain3); k != CombineClassStandard {
		t.Fatal("terrain")
	}
	c, a, ok := SimpleCombine(CombineFade) // 0x20010: colour MOD, alpha SEL2(diffuse)
	if !ok || c.Op != D3DTopModulate || a.Op != D3DTopSelectArg2 {
		t.Fatal(c, a)
	}
	c, a, _ = SimpleCombine(CombineMinimapMarker) // 0x20022: tex colour, tex alpha
	if c.Op != D3DTopSelectArg1 || a.Op != D3DTopSelectArg1 {
		t.Fatal("0x20022")
	}
	if f := StageFilter(1, 0, true); f.MagMinLinear || f.Mip != "point" {
		t.Fatal("f1 s0")
	}
	if f := StageFilter(2, 1, true); f.Mip != "none" {
		t.Fatal("f2 s1")
	}
	if f := StageFilter(0, 0, false); !f.MagMinLinear || f.Mip != "point" {
		t.Fatal("f0 no trilinear")
	}
}

func TestMaterialFromTags(t *testing.T) {
	m := MaterialFromTags(ModelMaterialTags{A: NoTag, B: NoTag, C: NoTag}, ModelCaps{})
	if m != DefaultMaterial() {
		t.Fatal(m)
	}
	m = MaterialFromTags(ModelMaterialTags{A: 3, B: NoTag, C: NoTag}, ModelCaps{})
	if m.RS != 1 || m.Combine != 0x20000 || m.Layer != 2 {
		t.Fatal(m)
	}
	m = MaterialFromTags(ModelMaterialTags{A: NoTag, B: 2, C: NoTag}, ModelCaps{Dot3: true})
	if m.RS != 8 || m.Combine != 9 {
		t.Fatal(m)
	}
	m = MaterialFromTags(ModelMaterialTags{A: 1, B: 2, C: NoTag}, ModelCaps{Dot3: true})
	if m.RS != 9 {
		t.Fatal(m)
	}
	m = MaterialFromTags(ModelMaterialTags{A: NoTag, B: 2, C: NoTag}, ModelCaps{Bump: true})
	if m.RS != 10 || m.Combine != 0xB {
		t.Fatal(m)
	}
	m = MaterialFromTags(ModelMaterialTags{A: NoTag, B: NoTag, C: 0, E: true}, ModelCaps{})
	if m.RS != 0x14 || m.SpecPower != 50 || m.Flags&FlagCullMask != FlagCullNone {
		t.Fatal(m)
	}
}

func TestSpecialMaterials(t *testing.T) {
	if m := TerrainMaterial(3); m.Combine != 0x13 || m.RS != 0 {
		t.Fatal(m)
	}
	if m := TerrainMaterial(2); m.Combine != 0x12 {
		t.Fatal(m)
	}
	if m := WaterMaterial(1, 0); m.Combine != 0xC || m.RS != 1 || m.Flags&0x100 == 0 {
		t.Fatal(m)
	}
	if m := WaterMaterial(2, 0); m.Combine != 0x20010 {
		t.Fatal(m)
	}
	if m := WaterMaterial(0, 5); m.Combine != 0x01000005 {
		t.Fatal(m)
	}
	if m := FadeMaterial(DefaultMaterial()); m.Combine != 0x20010 || m.RS != 1 || AlphaRefByte(m.Flags) != 4 {
		t.Fatal(m)
	}
	if m := FadeMaterial(Material{RS: 8, Combine: 9}); m.RS != 9 {
		t.Fatal(m)
	}
	q := ShadowQuadMaterial()
	if q.RS != 0xE || q.Combine != 0x20011 || q.Flags != 0x10 || ShadowQuadAlpha != 0x80 {
		t.Fatal(q)
	}
	if s := ShadowVolumeMaterial(0x10); s.RS != 0xD || s.Combine != 1 {
		t.Fatal(s)
	}
}

func TestVariantNames(t *testing.T) {
	v := VariantNames("alencon_armorA", ".AM1")
	if v.Morph[0] != "alencon_armorA#2.AM1" || v.Morph[3] != "alencon_armorA#5.AM1" || v.Shadow != "alencon_armorA#S.AM1" || v.Volume != "alencon_armorA#V.SMO" {
		t.Fatalf("%+v", v)
	}
	if PortraitName("joan_of_arc") != "joan_of_arc_P.AM1" {
		t.Fatal("portrait")
	}
	if MinimapModelName(MinimapPrefix("Joan_of_Arc"), 0, 4) != "!joan_H" || MinimapModelName("!metz", 3, 4) != "!metz_M" {
		t.Fatal("minimap")
	}
}

func TestApplyRSCache(t *testing.T) {
	sc := NewStateCache(platform.NewNullRenderDevice())
	got := sc.ApplyRS(Material{RS: RSAlphaLit}, false)
	if !got.Blend || !got.AlphaTest {
		t.Fatal(got)
	}
	if GLBlendFactor(D3DBlendInvSrcAlpha) != platform.BlendOneMinusSrcAlpha || CullToPlatform(D3DCullCW) != platform.CullBack {
		t.Fatal("mapping")
	}
}

func TestPassMaterialTables(t *testing.T) {
	for i, want := range []uint32{0x10025, 0x10065, 0x10075} {
		pr := ParticleBlendPairs[i]
		m := ParticleMaterial(pr[0], pr[1])
		if m.RS != want || m.Layer != PassTransparent || m.Combine != 0x20000 {
			t.Fatalf("particle %v: %+v", pr, m)
		}
		st, _ := DecodeRS(m.RS)
		if st.ZWrite || !st.ZEnable || !st.Blend {
			t.Fatalf("particle state %+v", st)
		}
	}
	if st, _ := DecodeRS(ParticleDestAlpha().RS); st.DstBlend != D3DBlendDestAlpha {
		t.Fatal("dest alpha")
	}
	if UIDefaultMaterial().Combine != 0x10002 || UIDefaultMaterial().Filter != 1 {
		t.Fatalf("ui default %+v", UIDefaultMaterial())
	}
	if UIImageMaterial(3, 0, 0, 1).Combine != 0x10022 || UIImageMaterial(4, 3, 3, 1).Combine != 0x10033 {
		t.Fatal("ui combine")
	}
	if !SunMoonMaterial().InPass(PassOpaque) || SunMoonMaterial().InPass(PassTransparent) || !CloudMaterial(5).InPass(2) {
		t.Fatal("pass keys")
	}
	if HealthBarMaterial(true).Flags != 0x10 || SlashTrailMaterial().Flags != 0x102 || CloudMaterial(1).Combine != 0x01000001 {
		t.Fatal("flags")
	}
	if _, ok := DecodeRS(0xF); ok {
		t.Fatal("RS 0xF is dead")
	}
}

func TestFogDistance(t *testing.T) {
	f := NewFogDistance(20*768 + 1025)
	for i := 0; i < 400; i++ {
		f.Update(3000, 720, false, 33)
	}
	// Dead band: End stops within 100 of the target (h7 1.3 step 2).
	if f.End < 3000 || f.End > 3100 || f.Start != 900 || f.Far != f.End+200 || f.LOD != f.End/4 {
		t.Fatalf("day %+v", f)
	}
	f.Update(3000, 1200, true, 33)
	if f.Start != 900*0.8*0.8 {
		t.Fatalf("start %v", f.Start)
	}
	g := NewFogDistance(1025)
	g.Update(4096, 720, false, 33)
	if g.End > 825 || g.Far > 1025 {
		t.Fatalf("clamp %+v", g)
	}
}

// TestFogDistanceFrameLength: the fog end ease covers the same distance for
// 2 ms and 33 ms frames over the same real time.
func TestFogDistanceFrameLength(t *testing.T) {
	a, b := NewFogDistance(16385), NewFogDistance(16385)
	for i := 0; i < 495; i++ {
		a.Update(2000, 720, false, 2)
	}
	for i := 0; i < 30; i++ {
		b.Update(2000, 720, false, 33)
	}
	if d := a.End - b.End; d > 0.01 || d < -0.01 || a.End < 4096-495.1 || a.End > 4096-494.9 {
		t.Fatalf("2ms %v 33ms %v", a.End, b.End)
	}
	for i := 0; i < 2000; i++ {
		a.Update(2000, 720, false, 2)
	}
	if a.End != 2100 {
		t.Fatalf("dead band edge %v", a.End)
	}
}

func TestShadowZBiasAndClear(t *testing.T) {
	dev := platform.NewNullRenderDevice()
	st := NewStateCache(dev)
	st.SetZBias(ShadowZBias)
	if !dev.PolygonOffsetOn || dev.PolygonOffsetFactor != -1 || dev.PolygonOffsetUnits != -1 {
		t.Fatalf("%+v", dev)
	}
	st.SetZBias(0)
	if dev.PolygonOffsetOn {
		t.Fatal("offset not cleared")
	}
	dev.SetClearDepthStencil(ClearDepth, ShadowLightClearStencil)
	dev.Clear(false, true, true, [4]float32{})
	if dev.LastClearDepth != 1 || dev.LastClearStencil != 1 {
		t.Fatal("clear values")
	}
}
