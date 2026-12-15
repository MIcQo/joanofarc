package engine

import (
	"encoding/binary"
	"testing"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/physics"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
)

// i70 residue on mission 1: item lights join the global point lights with
// their light group, the shadow hero test covers the hero's mount, stage
// items take their sector's lights, and thrown shots carry a slash trail.
func TestRenderResidueLive(t *testing.T) {
	e, ps := bootPlay(t, 1, true)
	pv := e.preview
	sc := pv.stage.Scene
	wo := pv.objs
	if wo == nil {
		t.Fatal("no world objects")
	}

	// Item light (0x49B7A0): a torch01 stage object adds a point light at
	// its actor frame and a mode 1 group with zero range (ATT1 -> 0).
	n0, g0 := len(sc.PointLights), len(wo.lights)
	pv.stage.Stage.Props = append(pv.stage.Stage.Props, resources.StageProp{
		Path: `Object\Models_Items\Accessories\torch\`, ObjectFile: "torch01", X: 100, Y: 200, Z: 30, Scale: 1})
	wo.loadItemLights()
	if len(sc.PointLights) != n0+1 || len(wo.lights) != g0+1 {
		t.Fatalf("item light not added: %d lights, %d groups", len(sc.PointLights), len(wo.lights))
	}
	pl := sc.PointLights[n0]
	if pl.Position != [3]float32{100, 200, 30} || pl.Color != [3]float32{1, 0, 0} || pl.Range != 500 || pl.Att[1] != 0.003 {
		t.Fatalf("item light %+v", pl)
	}
	ps.stepLightFlicker(uint32(ps.mm.clock)+16, 16)
	if got := sc.PointLights[n0].Att[1]; got != 0 {
		t.Fatalf("item group ATT1 %v, want 0 (min = max = 0)", got)
	}

	// Shadow hero (0x5F1CC0 level 2): the hero, and a unit whose +0x1E6
	// dword is the hero recno.
	cb := ps.cb
	if !cb.shadowHero(ps.recno) {
		t.Fatal("hero is not the shadow hero")
	}
	var other int
	for rec, cu := range cb.units {
		if rec != int(ps.recno) && cb.record(cu) != nil {
			other = rec
			break
		}
	}
	if other == 0 {
		t.Fatal("no other unit")
	}
	raw := cb.record(cb.units[other]).Raw[:]
	if cb.shadowHero(int32(other)) {
		t.Fatal("plain unit is the shadow hero")
	}
	binary.LittleEndian.PutUint32(raw[unitOffRider:], uint32(ps.recno))
	if !cb.shadowHero(int32(other)) {
		t.Fatal("hero's mount is not the shadow hero")
	}
	binary.LittleEndian.PutUint32(raw[unitOffRider:], 0)

	// Stage items link to the sector of their position like units.
	runTicks(ps, 2)
	hp := cb.structLocal(cb.pos(cb.units[int(ps.recno)]))
	cell := 0
	if sec := ps.objectSector(&cell, hp); sec == nil || sec != ps.unitSector(ps.recno) {
		t.Fatalf("object sector %v, hero sector %v", sec, ps.unitSector(ps.recno))
	}
	if planes := wo.structurePlanes(nil); len(wo.structs) > 0 && len(planes) > 0 {
		linked := false
		for _, p := range planes {
			linked = linked || p.Sector != nil
		}
		if !linked {
			t.Fatal("no structure plane has a sector")
		}
	}

	// Thrown-shot trail (0x5133E0 -> 0x687500(TL)).
	it := resources.ItemDef{BlurVertices: [][3]float32{{0, 0, 0}, {40, 0, 0}}}
	sh := &shot{fam: physics.FamARW, pr: &physics.Projectile{Params: resources.ProjectileParams{TL: 900}}}
	cb.startShotTrail(sh, it)
	if !sh.trail.Active() || sh.trailTex != "" {
		t.Fatal("shot trail not started")
	}
	sh2 := &shot{fam: physics.FamSTM, pr: sh.pr}
	cb.startShotTrail(sh2, it)
	if sh2.trail != nil {
		t.Fatal("family 3 shot has a trail")
	}
}

// A shot trail ends the same way whatever the frame length: the swing is
// over at start + TL and the samples age out 150 ms later.
func TestShotTrailFrameLength(t *testing.T) {
	run := func(step uint32) (end uint32) {
		tr := rendering.NewSlashTrail([][3]float32{{0, 0, 0}, {40, 0, 0}})
		tr.Start(1000, 400)
		for now := uint32(1000); now < 3000; now += step {
			tr.Step(now, mgl32.Translate3D(float32(now-1000), 0, 0))
			if !tr.Active() {
				return now
			}
		}
		return 0
	}
	a, b := run(2), run(33)
	if a == 0 || b == 0 || a < 1400 || b < 1400 || a > 1700 || b > 1700 {
		t.Fatalf("trail end 2 ms %d, 33 ms %d", a, b)
	}
}

// 0x4D30F0 picks only actors whose bounding radius exceeds 200; 0x5C51B0
// is the box centre and the largest vertex distance.
func TestSunSightRadiusGate(t *testing.T) {
	smo := &resources.SMO{Objects: []resources.SMOObject{{Vertices: []resources.SMOVertex{
		{Position: [3]float32{0, 0, 0}}, {Position: [3]float32{300, 0, 0}}, {Position: [3]float32{0, 400, 0}}}}}}
	if r := rigidSphereRadius(smo); r != 250 {
		t.Fatalf("radius %v", r)
	}
	tri := boomTri{a: [3]float32{-10, -10, 50}, e1: [3]float32{40, 0, 0}, e2: [3]float32{0, 40, 0}, n: [3]float32{0, 0, 1}}
	ps := &playSession{mp: &missionPreview{}}
	cw := &cameraWorld{ps: ps, meshes: []boomMesh{{c: [3]float32{0, 0, 50}, r: 40, tris: []boomTri{tri}, ar: 150}}}
	a, b := [3]float32{0, 0, 0}, [3]float32{0, 0, 100}
	if cw.segmentBlocked(a, b) {
		t.Fatal("radius 150 actor hides the sun")
	}
	cw.meshes[0].ar = 250
	if !cw.segmentBlocked(a, b) {
		t.Fatal("radius 250 actor does not hide the sun")
	}
}

// 0x4D30F0 / 0x5D4A80: the pick reports the last triangle hit in index
// order; a rigid actor does not block when that triangle's material has RS
// mode 1.
func TestSunSightRSMode1(t *testing.T) {
	opaque := boomTri{a: [3]float32{-10, -10, 50}, e1: [3]float32{40, 0, 0}, e2: [3]float32{0, 40, 0}, n: [3]float32{0, 0, 1}}
	blend := opaque
	blend.a[2], blend.rs1 = 70, true
	ps := &playSession{mp: &missionPreview{}}
	cw := &cameraWorld{ps: ps, meshes: []boomMesh{{c: [3]float32{0, 0, 60}, r: 40, tris: []boomTri{opaque, blend}, ar: 250}}}
	a, b := [3]float32{0, 0, 0}, [3]float32{0, 0, 100}
	if cw.segmentBlocked(a, b) {
		t.Fatal("last hit RS 1: the sun stays visible")
	}
	cw.meshes[0].tris = []boomTri{blend, opaque}
	if !cw.segmentBlocked(a, b) {
		t.Fatal("last hit opaque: blocked")
	}
	cw.meshes[0].tris = []boomTri{blend}
	if cw.segmentBlocked(a, b) {
		t.Fatal("only an RS 1 hit: visible")
	}
}

// 0x4D30F0 skinned branch: a structure with an .AM1 model blocks by its
// collision shape once its world radius exceeds 200 and the segment meets
// its sphere; kind 0 (no shape, disabled collision) always blocks.
func TestSunSightSkinnedShape(t *testing.T) {
	proto := structure.NewProto(resources.ObjectType{}, 0)
	proto.Dir, proto.Model = "item/x", "tower.am1"
	s := structure.New(5, proto, [3]float32{0, 0, 0}, 0, 0)
	s.HitShape = physics.Shape{Kind: physics.ShapeSphere, Center: [3]float32{0, 0, 50}, Radius: 20}
	set := structure.NewSet()
	set.Add(s)
	ps := &playSession{mp: &missionPreview{}, cb: &combatSim{structs: set}}
	ps.cb.ps = ps
	cw := &cameraWorld{ps: ps, e: &Engine{FS: &vfs.FS{}}, am1Spheres: map[string][4]float32{"item/x/tower.am1": {0, 0, 50, 250}}}
	through := func(x float32) bool { return cw.segmentBlocked([3]float32{x, 0, 0}, [3]float32{x, 0, 100}) }
	if !through(0) {
		t.Fatal("segment through the shape sphere: blocked")
	}
	if through(100) {
		t.Fatal("segment inside the model sphere but off the shape: visible")
	}
	s.HitShape.Kind = physics.ShapeNone
	if !through(100) {
		t.Fatal("kind 0 blocks")
	}
	cw.am1Spheres["item/x/tower.am1"] = [4]float32{0, 0, 50, 150}
	if through(0) {
		t.Fatal("radius 150: not picked")
	}
}

// 0x4D30F0 skips an actor in the translucent mode (actor dword 0x3E set by
// 0x5AE590): a camera-ghosted rigid prop or structure never hides the sun.
func TestSunSightTranslucentSkipped(t *testing.T) {
	tri := boomTri{a: [3]float32{-10, -10, 50}, e1: [3]float32{40, 0, 0}, e2: [3]float32{0, 40, 0}, n: [3]float32{0, 0, 1}}
	ps := &playSession{mp: &missionPreview{}}
	cw := &cameraWorld{ps: ps, translucent: make([]bool, 3),
		meshes: []boomMesh{{c: [3]float32{0, 0, 50}, r: 40, tris: []boomTri{tri}, ar: 250, prop: 2}}}
	a, b := [3]float32{0, 0, 0}, [3]float32{0, 0, 100}
	if !cw.segmentBlocked(a, b) {
		t.Fatal("opaque prop does not hide the sun")
	}
	cw.markTranslucent(2)
	if cw.segmentBlocked(a, b) {
		t.Fatal("translucent prop hides the sun")
	}

	proto := structure.NewProto(resources.ObjectType{}, 0)
	proto.Dir, proto.Model = "item/x", "tower.am1"
	s := structure.New(5, proto, [3]float32{0, 0, 0}, 0, 0)
	s.HitShape = physics.Shape{Kind: physics.ShapeNone}
	set := structure.NewSet()
	set.Add(s)
	ps = &playSession{mp: &missionPreview{}, cb: &combatSim{structs: set}, pv: &stagePreview{objs: &worldObjects{structs: []*structDraw{{s: s, pi: 1}}}}}
	ps.cb.ps = ps
	cw = &cameraWorld{ps: ps, e: &Engine{FS: &vfs.FS{}}, translucent: make([]bool, 3),
		am1Spheres: map[string][4]float32{"item/x/tower.am1": {0, 0, 50, 250}}}
	if !cw.segmentBlocked(a, b) {
		t.Fatal("opaque structure does not hide the sun")
	}
	cw.markTranslucent(1)
	if cw.segmentBlocked(a, b) {
		t.Fatal("translucent structure hides the sun")
	}
}
