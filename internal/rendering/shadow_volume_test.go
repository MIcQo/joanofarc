package rendering

import (
	"testing"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

// cube returns the 8 corners of a unit cube and 12 triangles whose
// (b - a) x (c - b) normals point outward.
func cube() ([]mgl32.Vec3, []uint32) {
	pos := []mgl32.Vec3{
		{0, 0, 0}, {1, 0, 0}, {1, 1, 0}, {0, 1, 0},
		{0, 0, 1}, {1, 0, 1}, {1, 1, 1}, {0, 1, 1},
	}
	tris := []uint32{
		0, 2, 1, 0, 3, 2, // bottom (-z)
		4, 5, 6, 4, 6, 7, // top (+z)
		0, 1, 5, 0, 5, 4, // -y
		2, 3, 7, 2, 7, 6, // +y
		1, 2, 6, 1, 6, 5, // +x
		3, 0, 4, 3, 4, 7, // -x
	}
	return pos, tris
}

// A light straight down: the top and the four sides (N.dir = 0 < 1e-7) face
// the light, the bottom square is the silhouette, extruded by 300.
func TestBuildShadowVolumeCube(t *testing.T) {
	pos, tris := cube()
	for i := 0; i+2 < len(tris); i += 3 {
		a, b, c := pos[tris[i]], pos[tris[i+1]], pos[tris[i+2]]
		n := b.Sub(a).Cross(c.Sub(b))
		ctr := a.Add(b).Add(c).Mul(1.0 / 3).Sub(mgl32.Vec3{0.5, 0.5, 0.5})
		if n.Dot(ctr) <= 0 {
			t.Fatalf("triangle %d not outward", i/3)
		}
	}
	var v ShadowVolume
	BuildShadowVolume(pos, tris, mgl32.Vec3{0, 0, -1}, ShadowExtrude, &v)
	if len(v.Positions) != 16 {
		t.Fatalf("positions %d, want 16", len(v.Positions))
	}
	if v.Positions[8+3] != (mgl32.Vec3{0, 1, -300}) {
		t.Fatalf("extruded vertex %v", v.Positions[11])
	}
	if got, want := len(v.Indices)/3, 10+2*4; got != want {
		t.Fatalf("triangles %d, want %d (10 cap + 8 side)", got, want)
	}
	// The side triangles use the extruded copies of the bottom corners only.
	for _, ix := range v.Indices[30:] {
		if ix >= 4 && ix < 8 || ix >= 12 {
			t.Fatalf("side index %d off the bottom silhouette", ix)
		}
	}
	// Spot or degenerate input: an empty list builds nothing.
	BuildShadowVolume(nil, nil, mgl32.Vec3{0, 0, -1}, ShadowExtrude, &v)
	if len(v.Indices) != 0 || len(v.Positions) != 0 {
		t.Fatalf("empty build %d %d", len(v.Indices), len(v.Positions))
	}
}

// Welded seams: a split vertex with the same skin inputs maps to the first.
func TestSilhouetteWeldAndSkin(t *testing.T) {
	in := func(x, y, z float32) []resources.AM1Influence {
		return []resources.AM1Influence{{Bone: 0, Weight: 1, Position: [3]float32{x, y, z}}}
	}
	m := &resources.AM1{Bones: 1, Objects: []resources.AM1Object{{
		Vertices: []resources.AM1Vertex{
			{Influences: in(0, 0, 0)}, {Influences: in(1, 0, 0)}, {Influences: in(0, 1, 0)},
			{UV: [2]float32{0.5, 0.5}, Influences: in(1, 0, 0)}, // seam copy of vertex 1
		},
		Triangles: []uint16{0, 1, 2, 3, 2, 0},
	}}}
	sm := NewSilhouetteMesh(m)
	if sm == nil || sm.tris[3] != 1 {
		t.Fatalf("weld %v", sm)
	}
	bones := [][16]float32{mgl32.Translate3D(10, 0, 0)}
	p := sm.skin(bones)
	if p[1] != (mgl32.Vec3{11, 0, 0}) {
		t.Fatalf("skinned %v", p[1])
	}
}

func TestSelectShadowMode(t *testing.T) {
	sil := &SilhouetteMesh{}
	vol := []platform.MeshID{1}
	pivot := mgl32.Vec3{0, 0, 0}
	at := func(d float32) mgl32.Vec3 { return mgl32.Vec3{d, 0, 0} }
	both := &ShadowCaster{Silhouette: sil, Volume: vol, HeightGate: ShadowHeightGate}
	hero := &ShadowCaster{Silhouette: sil, Volume: vol, HeightGate: ShadowHeightGate, Hero: true}
	cases := []struct {
		c     *ShadowCaster
		level int
		f     ShadowFrame
		pos   mgl32.Vec3
		want  shadowCasterMode
	}{
		{both, 3, ShadowFrame{}, at(999), shadowDynamic},
		{both, 3, ShadowFrame{}, at(1001), shadowStatic},
		{both, 3, ShadowFrame{}, at(2001), shadowNone},
		{both, 2, ShadowFrame{}, at(10), shadowStatic},
		{hero, 2, ShadowFrame{}, at(10), shadowDynamic},
		{both, 2, ShadowFrame{CutOverride: true}, at(1500), shadowDynamic},
		{&ShadowCaster{Volume: vol, HeightGate: ShadowHeightGate}, 3, ShadowFrame{}, at(10), shadowStatic},
		{both, 3, ShadowFrame{}, mgl32.Vec3{0, 0, 101}, shadowNone},
		{both, 3, ShadowFrame{RTS: true}, mgl32.Vec3{0, 0, 101}, shadowDynamic},
		{&ShadowCaster{Silhouette: sil, HeightGate: ShadowHeightGateOpen}, 3, ShadowFrame{}, mgl32.Vec3{0, 0, 250}, shadowDynamic},
	}
	for i, c := range cases {
		if got := selectShadowMode(c.c, c.level, c.f, c.pos, pivot); got != c.want {
			t.Errorf("case %d: mode %d, want %d", i, got, c.want)
		}
	}
}

// Only a directional weather light casts; the direction is the light travel.
func TestShadowLightDir(t *testing.T) {
	st := ActiveLightState{SunDirection: [3]float32{0, 0, 1}}
	if _, ok := shadowLightDir(st); ok {
		t.Fatal("no directional light: no shadow")
	}
	st.ShadowLight = true
	d, ok := shadowLightDir(st)
	if !ok || d != (mgl32.Vec3{0, 0, -1}) {
		t.Fatalf("dir %v ok %v", d, ok)
	}
	// In the actor frame a 90 degree turn rotates the direction back.
	m := mgl32.Translate3D(5, 5, 0).Mul4(mgl32.HomogRotate3DZ(mgl32.DegToRad(90)))
	l := lightDirLocal(m, mgl32.Vec3{1, 0, 0})
	if l.Sub(mgl32.Vec3{0, -1, 0}).Len() > 1e-5 {
		t.Fatalf("local dir %v", l)
	}
}

// The scene pass: a dynamic caster builds and uploads one volume, draws it
// twice and the quad once.
func TestRenderStencilShadowsDynamic(t *testing.T) {
	dev := platform.NewNullRenderDevice()
	scene := NewScene(dev)
	defer scene.Close()
	pos, tris := cube()
	verts := make([]resources.AM1Vertex, len(pos))
	for i, p := range pos {
		verts[i] = resources.AM1Vertex{Influences: []resources.AM1Influence{{Bone: 0, Weight: 1, Position: [3]float32(p.Mul(20))}}}
	}
	tri16 := make([]uint16, len(tris))
	for i, x := range tris {
		tri16[i] = uint16(x)
	}
	sil := NewSilhouetteMesh(&resources.AM1{Bones: 1, Objects: []resources.AM1Object{{Vertices: verts, Triangles: tri16}}})
	scene.Shadows.Level = 3
	cam := NewCamera(Pose{PivotX: 0, PivotY: 0, PivotZ: 0, VDirDeg: 30, Distance: 300}, 640, 480)
	caster := &ShadowCaster{Silhouette: sil, Sphere: [4]float32{0, 0, 0, 40}, HeightGate: ShadowHeightGate}
	planes := []RenderPlane{{Model: mgl32.Ident4(), Bones: [][16]float32{mgl32.Ident4()}, Shadow: caster}}
	light := ActiveLightState{SunDirection: [3]float32{0.3, 0, 0.9}, ShadowLight: true}
	n, err := scene.renderStencilShadows(planes, cam, cam.ViewProj(), light)
	if err != nil || n != 3 {
		t.Fatalf("draws %d err %v, want 3", n, err)
	}
	if len(scene.shadowDyn) != 1 {
		t.Fatalf("dynamic meshes %d", len(scene.shadowDyn))
	}
	// Without the weather light nothing casts.
	light.ShadowLight = false
	if n, _ := scene.renderStencilShadows(planes, cam, cam.ViewProj(), light); n != 0 {
		t.Fatalf("draws %d without light", n)
	}
}
