package engine

import (
	"math"
	"path"
	"strings"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/input"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
)

// Camera boom collision FUN_00424010 and the pitch floor of FUN_00431790
// (docs/ghidra/i45-camera-aim.md sec 1-2). The follow camera's wanted pose is
// shortened along the pivot-to-eye ray against the world (terrain and the
// static stage meshes) and the ModifyCamera structures, then re-pitched and
// lifted with the slot-0 smoothing block of 0x5615C0.

// Slot-0 collision smoothing block (0x5615C0 +0xA8..+0xBC) [C].
const (
	boomPad          float32 = 5      // _DAT_009CF878: ray length dist + 5
	boomNear         float32 = 4      // local_c: the mission near plane
	boomWorldPitch           = 0.4373 // +0xA8 = 0x3EDF66F3 rad
	boomWorldR       float32 = 100    // +0xB0
	boomWorldLift    float32 = 30     // +0xAC
	boomObjectPitch          = math.Pi / 4
	boomObjectR      float32 = 10 // +0xBC
	boomObjectLift   float32 = 25 // +0xB8
	boomTerrainStep  float32 = 4  // [H] (i57 r58) march step of the terrain ray (the original tests the sector polygons)
	boomBisectSteps          = 12
	structCameraBand float32 = 300 // [H] (i57 r59) height of a structure footprint for the ray (as the arrows' band)
)

type boomTri struct {
	a, e1, e2, n [3]float32
	// rs1 marks a triangle whose material has RS mode 1 (alpha blended:
	// the model loader gives it to an object with a trailer tag 1 alpha
	// texture, FACTS "Model materials"); the sun sight 0x4D30F0 does not
	// stop on such a hit.
	rs1 bool
}

// boomMesh is one static stage prop's triangles in stage coordinates with a
// bounding sphere.
type boomMesh struct {
	c    [3]float32
	r    float32
	tris []boomTri
	// prop is the .stg prop index; transp marks a CanTransparent object
	// type: the ray does not stop on it, it turns translucent instead.
	prop   int
	transp bool
	// hc / hr are the RTS translucency sphere of 0x452D20: the model's
	// bounding centre (model +0x34..+0x3C) plus the object position, and
	// the radius trunc(model +0x40 * scale) (__ftol at 0x453254).
	hc [3]float32
	hr float32
	// ar is the actor bounding radius 0x5ACC80 gives the sun sight test
	// 0x4D30F0: the model sphere radius (0x5C51B0 over the model's
	// vertices) times the object scale.
	ar float32
}

// cameraWorld is the CPU-side collision geometry of the shown stage.
type cameraWorld struct {
	ps     *playSession
	e      *Engine
	meshes []boomMesh
	built  bool
	// translucent is the stage scene's TranslucentProps (by .stg index).
	translucent []bool
	// am1Spheres caches the .AM1 model spheres of skinnedSphere by file
	// (radius -1: no such model).
	am1Spheres map[string][4]float32
}

// markTranslucent lists prop i as translucent for the scene.
func (cw *cameraWorld) markTranslucent(i int) {
	if i >= 0 && i < len(cw.translucent) {
		cw.translucent[i] = true
	}
}

// installCameraLimits wires the follow camera's boom collision and terrain
// pitch floor to the play session.
func (ps *playSession) installCameraLimits(e *Engine) {
	cw := &cameraWorld{ps: ps, e: e}
	ps.camWorld = cw
	ps.cam.Ground = cw.ground
	ps.cam.Valid = ps.rtsProbe // 0x453930: RTS pan / zoom / rotate, entry distance, minimap jump
	ps.cam.Boom = func(p input.Pose) input.Pose {
		if !cw.built {
			cw.build(e)
		}
		return cw.resolve(p)
	}
}

func (cw *cameraWorld) ground(x, y float32) (float32, bool) {
	return cw.ps.mp.gridHeightAt(x, y)
}

// vegetationProp reports props that do not block the camera [H: the original
// tests sector polygons with a collision block (+0x38); trees and bushes are
// assumed to have none].
func vegetationProp(p resources.StageProp) bool {
	l := strings.ToLower(p.Kind + " " + p.Path + " " + p.ObjectFile + " " + p.ObjectName)
	for _, k := range []string{"vegetation", "tree", "bush", "grass", "billboard", "flower", "plant"} {
		if strings.Contains(l, k) {
			return true
		}
	}
	return false
}

// build loads the static .SMO props of the stage as triangles (once).
func (cw *cameraWorld) build(e *Engine) {
	cw.built = true
	pv := cw.ps.pv
	if pv == nil || pv.stage == nil || pv.stage.Stage == nil || e == nil || e.FS == nil {
		return
	}
	if sc := pv.stage.Scene; sc != nil {
		cw.translucent = make([]bool, len(pv.stage.Stage.Props))
		sc.TranslucentProps = cw.translucent
	}
	model := e.stagePropModel()
	types, _ := loadObjectTypes(e.FS)
	stageDir := path.Dir(strings.ReplaceAll(pv.stage.Prefix, "\\", "/"))
	type smoTris struct {
		v      [][3]float32
		rs1    []bool // per triangle (tag 1 alpha texture: RS mode 1)
		sphere [4]float32
		rad    float32 // rigidSphereRadius
	}
	cache := map[string]*smoTris{}
	for pi, prop := range pv.stage.Stage.Props {
		transp := stagePropTransparent(types, prop)
		if vegetationProp(prop) && !transp {
			continue
		}
		file := prop.ObjectFile
		if file == "" {
			file = prop.ObjectName
		}
		dirs := []string{path.Join("item", strings.ReplaceAll(prop.Path, "\\", "/")), strings.ReplaceAll(prop.Path, "\\", "/"), stageDir}
		if model != nil {
			if f, d := model(prop); f != "" {
				file, dirs = f, []string{d}
			}
		}
		if file == "" {
			continue
		}
		if ext := strings.ToLower(path.Ext(file)); ext != "" && ext != ".smo" {
			continue
		}
		key := strings.ToLower(dirs[0] + "|" + strings.TrimSpace(file))
		st, ok := cache[key]
		if !ok {
			st = &smoTris{}
			if smo, _, err := resources.LoadSMO(e.FS, file, dirs...); err == nil {
				st.sphere = smo.Sphere
				st.rad = rigidSphereRadius(smo)
				for _, o := range smo.Objects {
					// RS mode of the object's material per the loader 0x5DB710: tag A
					// alone gives RS 1; a normal map B moves it to RS 8/9 (dot3), so
					// only A without B is the RS-mode-1 exception. A GL device always
					// has the dot3 path (DAT_00A52627 set).
					rs1 := rendering.MaterialFromTags(rendering.ModelMaterialTags{A: o.ExtraTex[0], B: o.ExtraTex[1], C: rendering.NoTag},
						rendering.ModelCaps{Dot3: true}).RS == rendering.RSAlphaLit
				tri:
					for i := 0; i+2 < len(o.Triangles); i += 3 {
						for _, ix := range o.Triangles[i : i+3] {
							if int(ix) >= len(o.Vertices) {
								continue tri // malformed index: drop the whole triangle
							}
						}
						st.rs1 = append(st.rs1, rs1)
						for _, ix := range o.Triangles[i : i+3] {
							st.v = append(st.v, o.Vertices[ix].Position)
						}
					}
				}
			}
			cache[key] = st
		}
		if len(st.v) == 0 {
			continue
		}
		m := propMatrix(prop)
		var lo, hi [3]float32
		w := make([][3]float32, len(st.v))
		for i, v := range st.v {
			p := m.Mul4x1([4]float32{v[0], v[1], v[2], 1})
			w[i] = [3]float32{p[0], p[1], p[2]}
			for k := 0; k < 3; k++ {
				if i == 0 || w[i][k] < lo[k] {
					lo[k] = w[i][k]
				}
				if i == 0 || w[i][k] > hi[k] {
					hi[k] = w[i][k]
				}
			}
		}
		bm := boomMesh{c: [3]float32{(lo[0] + hi[0]) / 2, (lo[1] + hi[1]) / 2, (lo[2] + hi[2]) / 2}, prop: pi, transp: transp}
		sc := prop.Scale
		if sc <= 0 {
			sc = 1
		}
		bm.hc = [3]float32{prop.X + st.sphere[0], prop.Y + st.sphere[1], prop.Z + st.sphere[2]}
		bm.hr = float32(int32(st.sphere[3] * sc))
		bm.ar = st.rad * sc
		bm.r = float32(math.Sqrt(float64(sq(hi[0]-lo[0])+sq(hi[1]-lo[1])+sq(hi[2]-lo[2])))) / 2
		for i := 0; i+2 < len(w); i += 3 {
			e1, e2 := sub3f(w[i+1], w[i]), sub3f(w[i+2], w[i])
			n := cross3f(e1, e2)
			if l := len3f(n); l > 0 {
				bm.tris = append(bm.tris, boomTri{a: w[i], e1: e1, e2: e2, n: [3]float32{n[0] / l, n[1] / l, n[2] / l}, rs1: st.rs1[i/3]})
			}
		}
		if len(bm.tris) > 0 {
			cw.meshes = append(cw.meshes, bm)
		}
	}
}

// rigidSphereRadius is the radius 0x5C51B0 gives a rigid model (rigidSphere).
func rigidSphereRadius(smo *resources.SMO) float32 {
	_, r := rigidSphere(smo)
	return r
}

// rigidSphere is the geometry sphere 0x5C51B0 gives a rigid model (the model
// loader 0x5C0EF0 with no skin; the .SMO loader 0x5E0530 puts the vertices
// of every object in the one mesh): the centre of the box of all its
// vertices (0x60D430 / 0x60D490 / 0x60D3A0), then the square root of the
// largest squared distance from it, in float. No vertices: (0,0,0), 0.
func rigidSphere(smo *resources.SMO) ([3]float32, float32) {
	var lo, hi [3]float32
	first := true
	for oi := range smo.Objects {
		for _, v := range smo.Objects[oi].Vertices {
			for k := 0; k < 3; k++ {
				if first || v.Position[k] < lo[k] {
					lo[k] = v.Position[k]
				}
				if first || v.Position[k] > hi[k] {
					hi[k] = v.Position[k]
				}
			}
			first = false
		}
	}
	if first {
		return [3]float32{}, 0
	}
	c := [3]float32{(lo[0] + hi[0]) * 0.5, (lo[1] + hi[1]) * 0.5, (lo[2] + hi[2]) * 0.5}
	var m float32
	for oi := range smo.Objects {
		for _, v := range smo.Objects[oi].Vertices {
			p := v.Position
			d := (p[2]-c[2])*(p[2]-c[2]) + (p[1]-c[1])*(p[1]-c[1]) + (p[0]-c[0])*(p[0]-c[0])
			if m < d {
				m = d
			}
		}
	}
	return c, float32(math.Sqrt(float64(m)))
}

func sq(f float32) float32 { return f * f }

func sub3f(a, b [3]float32) [3]float32 { return [3]float32{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func cross3f(a, b [3]float32) [3]float32 {
	return [3]float32{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func dot3f(a, b [3]float32) float32 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func len3f(a [3]float32) float32 { return float32(math.Sqrt(float64(dot3f(a, a)))) }

// boomHit is the nearest hit along the boom ray.
type boomHit struct {
	frac  float32    // fraction of the ray, 0..1
	n     [3]float32 // unit normal of the hit surface
	world bool       // world polygon (terrain, stage mesh), else a ModifyCamera object
}

// cast tests the segment a-b against terrain, stage meshes and ModifyCamera
// structures and returns the nearest hit.
func (cw *cameraWorld) cast(a, b [3]float32) (boomHit, bool) {
	best := boomHit{frac: 2}
	d := sub3f(b, a)
	// Terrain: march, then bisect the first step that ends below the ground.
	if _, ok := cw.ground(a[0], a[1]); ok {
		l := len3f(d)
		below := func(t float32) bool {
			g, _ := cw.ground(a[0]+d[0]*t, a[1]+d[1]*t)
			return a[2]+d[2]*t < g
		}
		if l > 0 && !below(0) {
			n := int(l/boomTerrainStep) + 1
			prev := float32(0)
			for i := 1; i <= n; i++ {
				t := float32(i) / float32(n)
				if below(t) {
					lo, hi := prev, t
					for k := 0; k < boomBisectSteps; k++ {
						mid := (lo + hi) / 2
						if below(mid) {
							hi = mid
						} else {
							lo = mid
						}
					}
					best = boomHit{frac: lo, n: cw.terrainNormal(a[0]+d[0]*lo, a[1]+d[1]*lo), world: true}
					break
				}
				prev = t
			}
		}
	}
	// Static stage meshes (Moller-Trumbore, both faces). A CanTransparent
	// object crossed by the ray is listed translucent (0x5AE590 on, alpha
	// 0x60) and does not shorten the boom; the refresh 0x4258F0 turns the
	// mode off for objects no longer crossed, so the list is rebuilt per cast.
	for i := range cw.translucent {
		cw.translucent[i] = false
	}
	for i := range cw.meshes {
		m := &cw.meshes[i]
		if !segSphere(a, d, m.c, m.r) {
			continue
		}
		for j := range m.tris {
			tr := &m.tris[j]
			t, ok := segTri(a, d, tr)
			if !ok {
				continue
			}
			if m.transp {
				cw.markTranslucent(m.prop)
				break
			}
			if t < best.frac {
				best = boomHit{frac: t, n: tr.n, world: true}
			}
		}
	}
	// ModifyCamera structures (loop 2): footprint box [H: the original
	// collides the object model].
	if cb := cw.ps.cb; cb != nil && cb.structs != nil {
		for _, s := range cb.structs.All() {
			if s.Removed || s.CollisionOff || !s.Proto.ModifyCamera {
				continue
			}
			if t, ok := structure.SegmentHits(s, cb.structLocal(s.Pos), a, b, structCameraBand); ok && t < best.frac {
				hd := [3]float32{-d[0], -d[1], 0} // [H] (i57 r60) the footprint face normal: against the ray in the plane
				if l := len3f(hd); l > 0 {
					hd = [3]float32{hd[0] / l, hd[1] / l, 0}
				}
				best = boomHit{frac: t, n: hd, world: false}
			}
		}
	}
	return best, best.frac <= 1
}

func (cw *cameraWorld) terrainNormal(x, y float32) [3]float32 {
	const e = 8
	h := func(x, y float32) float32 { g, _ := cw.ground(x, y); return g }
	n := [3]float32{h(x-e, y) - h(x+e, y), h(x, y-e) - h(x, y+e), 2 * e}
	l := len3f(n)
	return [3]float32{n[0] / l, n[1] / l, n[2] / l}
}

func segSphere(a, d, c [3]float32, r float32) bool {
	ac := sub3f(c, a)
	dd := dot3f(d, d)
	t := float32(0)
	if dd > 0 {
		t = min(max(dot3f(ac, d)/dd, 0), 1)
	}
	p := [3]float32{a[0] + d[0]*t - c[0], a[1] + d[1]*t - c[1], a[2] + d[2]*t - c[2]}
	return dot3f(p, p) <= r*r
}

func segTri(a, d [3]float32, tr *boomTri) (float32, bool) {
	p := cross3f(d, tr.e2)
	det := dot3f(tr.e1, p)
	if det > -1e-7 && det < 1e-7 {
		return 0, false
	}
	inv := 1 / det
	s := sub3f(a, tr.a)
	u := dot3f(s, p) * inv
	if u < 0 || u > 1 {
		return 0, false
	}
	q := cross3f(s, tr.e1)
	v := dot3f(d, q) * inv
	if v < 0 || u+v > 1 {
		return 0, false
	}
	t := dot3f(tr.e2, q) * inv
	return t, t >= 0 && t <= 1
}

// resolve is FUN_00424010 on the wanted follow pose (i45 sec 1).
func (cw *cameraWorld) resolve(p input.Pose) input.Pose {
	hr, vr := float64(p.HDir)*math.Pi/180, float64(p.VDir)*math.Pi/180
	fwd := [3]float32{float32(math.Cos(vr) * math.Cos(hr)), float32(math.Cos(vr) * math.Sin(hr)), float32(-math.Sin(vr))}
	l := p.Dist + boomPad
	pivot := [3]float32{p.X, p.Y, p.Z}
	eye := [3]float32{p.X - fwd[0]*l, p.Y - fwd[1]*l, p.Z - fwd[2]*l}
	hit, ok := cw.cast(pivot, eye)
	if !ok {
		return p
	}
	return boomAdjust(p, fwd, l*hit.frac, hit.n, hit.world)
}

// boomAdjust is the post-hit block of FUN_00424010 (0x424A7D): with the
// shortened ray length l, pitch eases toward pitchT and the pivot rises by
// lift by the factor t of how short the horizontal boom became. The world
// formula is used for objects too [H: the object branch splits on the hit
// normal z (-0.95 / -0.005) and re-casts; see i45].
func boomAdjust(p input.Pose, fwd [3]float32, l float32, n [3]float32, world bool) input.Pose {
	pitchT, r, lift := boomObjectPitch, boomObjectR, boomObjectLift
	if world {
		pitchT, r, lift = boomWorldPitch, boomWorldR, boomWorldLift
	}
	v := float64(p.VDir) * math.Pi / 180
	h2 := float64((fwd[0]*fwd[0] + fwd[1]*fwd[1]) * l * l)
	rr := math.Cos(pitchT) * float64(r)
	t := 1.0
	if rr*rr < h2 {
		c := math.Cos(v) * float64(p.Dist)
		c2 := c * c
		if c2 != rr*rr {
			t = min(max((c2-h2)/(c2-rr*rr), 0), 1)
		}
	}
	m := float64(boomNear)
	if d := float64(dot3f(n, fwd)); d != 0 && math.Abs(float64(boomNear)/d) >= m {
		m = math.Abs(float64(boomNear) / d)
	}
	m = min(m, float64(p.Dist)*0.5)
	nv := v + (pitchT-v)*t
	nd := math.Sqrt(h2)/math.Cos(nv) - m
	p.VDir = float32(nv * 180 / math.Pi)
	p.Dist = float32(max(nd, 0)) // [H] (i57 r61) the original does not clamp
	p.Z += lift * float32(t)
	return p
}

// RTS camera translucency 0x452D20 (i50 2(a)): while the camera slot is the
// RTS one (0x563DC0() == 4) every CanTransparent object whose sphere touches
// the central half of the view frustum turns translucent (0x5AE590(1),
// alpha 0x60); the objects no longer touched turn opaque again (0x4258F0).
// The volume: hx = P._34/P._11 * 0.5, hy = P._34/P._22 * 0.5, near = the
// camera near (4.0), far = the active far clip +0x48, which 0x6141A0 copies
// from +0x4C; the RTS entry 0x43F940 sets the view distance to 8000.0 and the
// fog clamp off (0x6169D0(0)), so 0x5634E0 sets +0x4C = 8000.
// [PORT] The sector-cell pre-cull (0x5EF610 cells against the six planes) is
// left out: a body is tested by its own sphere only. Only the static stage
// objects are tested (the port's TranslucentProps); script-created world
// items with CanTransparent are not.
const (
	rtsTranslucentNear float32 = 4    // cam +0x44 in a mission
	rtsTranslucentFar  float32 = 8000 // 0x43F940: DAT_00A48CD4 = 8000.0 (0x45FA0000)
)

// rtsFrustumPlanes is the six planes of 0x452D20's volume for cam (inside
// when n.p + d >= 0, unit normals).
func rtsFrustumPlanes(cam rendering.Camera) [6][4]float32 {
	fov := cam.FOVDeg
	if fov <= 1 || fov >= 179 {
		fov = rendering.DefaultFOVDeg
	}
	aspect := cam.Aspect
	if aspect <= 0 {
		aspect = 4.0 / 3.0
	}
	t := float32(math.Tan(float64(fov) * math.Pi / 360))
	hx, hy := 0.5*t*aspect, 0.5*t // 0.5/P11, 0.5/P22 with P34 = 1
	e, f, u := cam.EyePosition(), cam.Forward(), cam.Up()
	r := f.Cross(u).Normalize()
	plane := func(n, p mgl32.Vec3) [4]float32 {
		n = n.Normalize()
		return [4]float32{n[0], n[1], n[2], -n.Dot(p)}
	}
	return [6][4]float32{
		plane(f, e.Add(f.Mul(rtsTranslucentNear))),
		plane(f.Mul(-1), e.Add(f.Mul(rtsTranslucentFar))),
		plane(f.Mul(hx).Sub(r), e),
		plane(f.Mul(hx).Add(r), e),
		plane(f.Mul(hy).Sub(u), e),
		plane(f.Mul(hy).Add(u), e),
	}
}

// stepRTSTranslucency runs 0x452D20 when the camera is the RTS camera (the
// RTS controller update 0x442EF0 calls it each frame).
func (ps *playSession) stepRTSTranslucency() {
	cw := ps.camWorld
	if cw == nil || ps.cam.Mode != input.CameraRTS || ps.pv == nil {
		return
	}
	if !cw.built {
		cw.build(cw.e)
	}
	w, h := ps.fbW, ps.fbH
	if w <= 0 || h <= 0 {
		w, h = 1024, 768
	}
	cw.rtsTranslucency(rendering.NewCamera(ps.pv.pose, w, h))
}

// rtsTranslucency is the 0x452D20 pass for the camera cam.
func (cw *cameraWorld) rtsTranslucency(cam rendering.Camera) {
	if len(cw.translucent) == 0 {
		return
	}
	for i := range cw.translucent {
		cw.translucent[i] = false
	}
	pl := rtsFrustumPlanes(cam)
	for i := range cw.meshes {
		m := &cw.meshes[i]
		if !m.transp {
			continue
		}
		in := true
		for _, p := range pl {
			if p[0]*m.hc[0]+p[1]*m.hc[1]+p[2]*m.hc[2]+p[3] < -m.hr {
				in = false
				break
			}
		}
		if in {
			cw.markTranslucent(m.prop)
		}
	}
}
