package engine

import (
	"math"
	"strings"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/entities"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
)

// Objective menu page 5, the battle map: a 3-D scene +0x1C8 seen by the
// full-screen camera +0x1CC (ctor 0x72D380: viewport 0x613BF0(0, 0, W-1,
// H-1), depth clear only, near 1.0 / far 8193.0). The menu open 0x71EFC0
// loads the step's SCRIPT\SCENARIO\<ObjectiveMapFileName>.BM into it and
// fits the camera (0x72D6F0); the page switch 0x721A60 adds the marker
// models on entering page 5 (0x730BE0) and removes them on leaving it
// (0x731930); the menu camera list 0x720BC0 draws camera +0x1CC on page 5
// while +0x1E0 (3-D view) is set, which 0x72D380 sets [C].

// mapView is the camera +0x1CC viewport on the 1024x768 canvas.
const (
	mapViewW, mapViewH = 1024, 768
)

// mapPitch is the camera pitch 0x3F32B8C2 of 0x72D6F0 (0.6981317 rad, 40
// degrees); mapStartDist the distance +0xBC it is set with before the fit.
const (
	mapPitch     float32 = 0.6981317
	mapStartDist float32 = 1000
)

// mapFitW, mapFitH are the fit spans 680.0 (0x9DF3F4) and 424.0 (0x9DF3F0)
// of 0x72D6F0; the fitted distance is clamped to [250, 1000] (0x590B00 with
// the doubles 0x406F4000.. and 0x408F4000..).
const (
	mapFitW, mapFitH       = 680.0, 424.0
	mapMinDist, mapMaxDist = 250.0, 1000.0
)

// mapMarkerScale is 0x9DF420 (0.012207031): world to map scene units.
const mapMarkerScale float32 = 0.012207031

// mapRayHalf is the 1000.0 (0x9CF778) the marker ray starts above and ends
// below the scaled height.
const mapRayHalf float32 = 1000

// mapMarkerFlag is the material combine 0x730BE0 writes into every material
// of a marker model (both material lists).
const mapMarkerFlag = rendering.CombineMinimapMarker

// mapActor is a CreateMapActor actor of the scene: its world matrix, the
// uploaded model (nil without a render device) and the model-space
// triangles the marker ray tests (0x5D4A80 on actor +0x90).
type mapActor struct {
	model mgl32.Mat4
	mesh  *rendering.RigidMesh
	tris  [][3][3]float32
}

// briefMap is the scene +0x1C8 / camera +0x1CC pair of the map page.
type briefMap struct {
	actors []mapActor
	// bounds is +0x1D0, +0x1D4, +0x1D8, +0x1DC: x0, y0, x1, y1 of the actor
	// rectangles (0x731FF0).
	bounds  [4]float32
	lights  int // lights in the scene (0x5EEBA0 > 0)
	ambient [3]float32
	points  []rendering.PointLight
	pose    rendering.Pose
	// town is the townships page camera +0x109 over the same scene
	// (brief_towns.go).
	town townCam
	// markers are the marker planes of 0x730BE0 while page 5 is open.
	markers []rendering.RenderPlane
	models  map[string]*rendering.RigidMesh
}

// mapActorMatrix is the actor world matrix of 0x5AC310 / 0x5AC6A0: the
// position, the heading rotation (radians, 0x60BF40 about Z, the same
// rotation the stage props use) and the scale +0x28 on the 3x3 part.
func mapActorMatrix(x, y, z, heading, scale float32) mgl32.Mat4 {
	return mgl32.Translate3D(x, y, z).Mul4(mgl32.HomogRotate3DZ(heading)).Mul4(mgl32.Scale3D(scale, scale, scale))
}

// smoTriangles are the model-space triangles of every object of smo, in
// object and triangle order.
func smoTriangles(smo *resources.SMO) [][3][3]float32 {
	var out [][3][3]float32
	for _, o := range smo.Objects {
		for i := 0; i+2 < len(o.Triangles); i += 3 {
			var t [3][3]float32
			ok := true
			for k := 0; k < 3; k++ {
				ix := int(o.Triangles[i+k])
				if ix >= len(o.Vertices) {
					ok = false
					break
				}
				t[k] = o.Vertices[ix].Position
			}
			if ok {
				out = append(out, t)
			}
		}
	}
	return out
}

// bmApply adds a parsed .BM scene to m as 0x731A60 does, in record order.
// Lights: an ambient light adds its colour (RGB / 255 x intensity 1.0) to
// the ambient term (0x5C5C30 gives it a D3D light whose Ambient is that
// colour; D3D sums light ambients); a point light becomes BMPointLight.
// Directional and spot CreateLight types are not applied: no shipped .BM
// uses them (GAPS.md 3.1 ui). The interactive camera 0x730150 and the 2D
// VIEW toggle 0x72E480 are not ported either.
// Actors: the first actor of an empty scene sets the bounds, later ones
// widen them (0x731FF0; the caller zeroes the bounds before the load).
// actor returns the model and its triangles for a model name.
func (m *briefMap) bmApply(s *resources.BMScene, actor func(name string) (*rendering.RigidMesh, [][3][3]float32)) {
	for _, l := range s.Lights {
		m.lights++
		switch l.Type {
		case resources.BMLightAmbient:
			k := float32(1.0) / 255
			m.ambient[0] += float32(l.Red) * k
			m.ambient[1] += float32(l.Green) * k
			m.ambient[2] += float32(l.Blue) * k
		case resources.BMLightPoint:
			m.points = append(m.points, rendering.BMPointLight([3]float32{l.X, l.Y, l.Z}, l.Red, l.Green, l.Blue, 1.0, l.Att, l.Radius))
		}
	}
	for _, a := range s.Actors {
		if len(m.actors) == 0 {
			m.bounds = [4]float32{a.X1, a.Y1, a.X2, a.Y2}
		} else {
			m.bounds[0] = min(m.bounds[0], a.X1)
			m.bounds[1] = min(m.bounds[1], a.Y1)
			m.bounds[2] = max(m.bounds[2], a.X2)
			m.bounds[3] = max(m.bounds[3], a.Y2)
		}
		ma := mapActor{model: mapActorMatrix(a.X, a.Y, a.Z, a.HD*0.017453292, a.Scale)}
		if actor != nil {
			ma.mesh, ma.tris = actor(a.Model)
		}
		m.actors = append(m.actors, ma)
	}
}

// mapCameraFit is the camera part of 0x72D6F0: target the centre of the
// bounds at z 0, heading (90 - 90 * rot) degrees, pitch mapPitch, distance
// 1000; then the bounds corner picked by rot (0: x0,y0; 1: x0,y1; 2: x1,y1;
// 3: x1,y0) is projected (0x6153C0, truncated to pixels) and the distance
// becomes max(2|sx - W/2| d / 680, 2|sy - H/2| d / 424) + 1000 - d, d the
// view-space depth of the world origin (view matrix +0x38, 0x616EC0),
// clamped to [250, 1000]. Another rot leaves the corner unset in the
// original (the script sets only 0 or 1 in the shipped missions): the pose
// keeps distance 1000.
func mapCameraFit(b [4]float32, rot int) rendering.Pose {
	head := (90 - float32(rot)*90) * 0.017453292
	p := rendering.Pose{
		PivotX:   (b[0] + b[2]) / 2,
		PivotY:   (b[1] + b[3]) / 2,
		HDirDeg:  mgl32.RadToDeg(head),
		VDirDeg:  mgl32.RadToDeg(mapPitch),
		Distance: mapStartDist,
	}
	var cx, cy float32
	switch rot {
	case 0:
		cx, cy = b[0], b[1]
	case 1:
		cx, cy = b[0], b[3]
	case 2:
		cx, cy = b[2], b[3]
	case 3:
		cx, cy = b[2], b[1]
	default:
		return p
	}
	cam := rendering.Camera{Pose: p, FOVDeg: rendering.DefaultFOVDeg, Aspect: float32(mapViewW) / mapViewH,
		Near: rendering.SubViewNear, Far: rendering.SubViewFar}
	sx, sy := mapProject(cam, cx, cy, 0)
	d := float64(-cam.EyePosition().Dot(cam.Forward()))
	ax := math.Abs(float64(sx - mapViewW/2))
	ay := math.Abs(float64(sy - mapViewH/2))
	fx := float32((ax*d+ax*d)/mapFitW + float64(mapStartDist) - d)
	fy := float32((ay*d+ay*d)/mapFitH + float64(mapStartDist) - d)
	dist := fx
	if fx <= fy {
		dist = fy
	}
	p.Distance = float32(min(max(float64(dist), mapMinDist), mapMaxDist))
	return p
}

// mapProject is 0x6153C0 for the full-screen view: the point through the
// view-projection, then x * W/2 + W/2 and y * H/2 + H/2 (the screen matrix
// of 0x6141A0), each truncated (__ftol).
func mapProject(cam rendering.Camera, x, y, z float32) (sx, sy int) {
	c := cam.ViewProj().Mul4x1(mgl32.Vec4{x, y, z, 1})
	if c[3] == 0 {
		return 0, 0
	}
	nx, ny := c[0]/c[3], c[1]/c[3]
	return int(int32(nx*mapViewW/2 + mapViewW/2)), int(int32(ny*mapViewH/2 + mapViewH/2))
}

// mapSegTri is 0x60E810: the segment a -> b against the triangle t,
// single-sided (det = e1 . (dir x e2) must be >= 1e-4), giving the fraction
// along the segment.
func mapSegTri(a, b mgl32.Vec3, t [3][3]float32) (float32, bool) {
	v0, v1, v2 := mgl32.Vec3(t[0]), mgl32.Vec3(t[1]), mgl32.Vec3(t[2])
	dir := b.Sub(a)
	e1, e2 := v1.Sub(v0), v2.Sub(v0)
	p := dir.Cross(e2)
	det := e1.Dot(p)
	if det < 1e-4 {
		return 0, false
	}
	s := a.Sub(v0)
	u := s.Dot(p)
	if u < 0 || u > det {
		return 0, false
	}
	q := s.Cross(e1)
	v := dir.Dot(q)
	if v < 0 || u+v > det {
		return 0, false
	}
	return e2.Dot(q) * (1 / det), true
}

// mapDrop is the marker drop of 0x730BE0: the segment from (x, y, z+1000)
// to (x, y, z-1000) is tested against the map actors from the last to the
// first (0x5D4A80 in the actor's model space: the inverse world matrix
// takes the segment there); the first actor with a hit fraction t in [0, 1]
// (the smallest of its triangles) gives z = (end - start) * t + start; no
// hit keeps z.
func (m *briefMap) mapDrop(x, y, z float32) float32 {
	top, bot := z+mapRayHalf, z-mapRayHalf
	for i := len(m.actors) - 1; i >= 0; i-- {
		a := &m.actors[i]
		inv := a.model.Inv()
		s := inv.Mul4x1(mgl32.Vec4{x, y, top, 1}).Vec3()
		e := inv.Mul4x1(mgl32.Vec4{x, y, bot, 1}).Vec3()
		hit, best := false, float32(0)
		for _, t := range a.tris {
			if f, ok := mapSegTri(s, e, t); ok && f >= 0 && f <= 1 && (!hit || f < best) {
				hit, best = true, f
			}
		}
		if hit {
			return (bot-top)*best + top
		}
	}
	return z
}

// mapMarker is one marker of 0x730BE0 before the drop: the model name, the
// world position and the heading in radians.
type mapMarker struct {
	model   string
	x, y, z float32
	heading float32
}

// mapHeroMarkers is the hero loop of 0x730BE0: every unit from the highest
// recno down with the controlled hero's nation, tier +0x104 > 3, +0x30 == 0
// and not the controlled hero (no dead test) gets the named-hero model of
// its type name (stricmp chain: !joan, !metz, !alen, !lahi, !bast, !flav,
// !char, !rich, then _H when task +0x2A5 == 0 and +0x2AA != 0, else _M). A
// type outside the chain keeps the previous unit's name in the original's
// buffer; before any name the buffer is uninitialised, so such a unit is
// left out here.
func mapHeroMarkers(ents *entities.WorldEntities, types *entities.UnitTypeTable, ctl int32) []mapMarker {
	cu, ok := ents.Units.Get(ctl)
	if !ok || types == nil {
		return nil
	}
	var out []mapMarker
	name := ""
	for rec := int32(ents.Units.Slots()); rec > 0; rec-- {
		u, ok := ents.Units.Get(rec)
		if !ok || u.NationID != cu.NationID || rdI32(u.Raw[:], entities.UnitOffTier) <= 3 || u.Raw[unitOffStripGate] != 0 || rec == ctl {
			continue
		}
		if t, ok := types.ByID(unitTypeID(u)); ok {
			if pre := rendering.MinimapPrefix(t.Def.Code); pre != "" {
				name = rendering.MinimapModelName(pre, rdI32(u.Raw[:], entities.UnitOffTask), rdI32(u.Raw[:], entities.UnitOffTask+5))
			}
		}
		if name == "" {
			continue
		}
		out = append(out, mapMarker{model: name, x: u.X, y: u.Y, z: u.Z, heading: mgl32.DegToRad(u.Heading)})
	}
	return out
}

// mapRecordMarkers is the minimap record loop of 0x730BE0 over the records
// the port keeps (the stage's .MAP records, then the "Cursor" record,
// icon CURSOR, type 2, last as 0x71BF10 appends it): a record shown
// (+0x9F) and not pulsing (+0xA0 == 0) follows a unit: type 1 the unit
// named by its label (0x51FDD0: highest recno first, stricmp on +0x3D;
// skipped when none), type 2 the controlled hero. The model is the record's
// icon. Type 0 (fixed position) is not placed: see brief_map OPEN note in
// mapMarkersOpen.
func mapRecordMarkers(ents *entities.WorldEntities, recs []mapRecord, ctl int32) []mapMarker {
	var out []mapMarker
	for _, r := range recs {
		if !r.Enabled || r.Pulse {
			continue
		}
		var u *entities.Unit
		switch r.Type {
		case 1:
			u = mapUnitByName(ents, r.Label)
		case 2:
			u, _ = ents.Units.Get(ctl)
		}
		if u == nil {
			continue
		}
		out = append(out, mapMarker{model: r.Icon, x: u.X, y: u.Y, z: u.Z, heading: mgl32.DegToRad(u.Heading)})
	}
	return out
}

// mapUnitByName is 0x51FDD0: the highest recno whose name +0x3D matches
// (stricmp), nil when none.
func mapUnitByName(ents *entities.WorldEntities, name string) *entities.Unit {
	for rec := int32(ents.Units.Slots()); rec > 0; rec-- {
		if u, ok := ents.Units.Get(rec); ok && strings.EqualFold(cString(u.Raw[unitOffLongName:unitOffLongName+0x40]), name) {
			return u
		}
	}
	return nil
}

// place scales a marker into the map scene (x 0.012207031), drops it on
// the map actors and returns its world matrix (scale 1.0, the heading).
func (m *briefMap) place(k mapMarker) mgl32.Mat4 {
	x, y, z := k.x*mapMarkerScale, k.y*mapMarkerScale, k.z*mapMarkerScale
	z = m.mapDrop(x, y, z)
	return mapActorMatrix(x, y, z, k.heading, 1)
}

// subView is camera +0x1CC's frame: the map actors and the markers under
// the scene's ambient and point lights, full screen.
func (m *briefMap) subView() rendering.SubView {
	return m.viewFrom(rendering.SubView{X1: 0, Y1: 0, X2: mapViewW - 1, Y2: mapViewH - 1,
		Pose: m.pose, Near: rendering.SubViewNear, Far: rendering.SubViewFar})
}

// viewFrom fills the camera frame v (viewport, pose, clip) with the scene:
// the map actors and the markers under the ambient and point lights.
func (m *briefMap) viewFrom(v rendering.SubView) rendering.SubView {
	v.Light = rendering.ActiveLightState{AmbientColor: m.ambient, FogStart: v.Far, FogEnd: v.Far}
	v.Points = m.points
	for i := range m.actors {
		if a := &m.actors[i]; a.mesh != nil {
			v.Planes = a.mesh.AppendPlanes(v.Planes, "map", a.model)
		}
	}
	v.Planes = append(v.Planes, m.markers...)
	return v
}

// mapSceneLoad is 0x72D6F0's scene part, run on every menu open: when the
// scene has no actor or no light and a step is loaded, the step's
// SCRIPT\SCENARIO\<ObjectiveMapFileName>.BM, if it exists, is read into the
// scene (bounds zeroed first) and the camera is fitted with the minimap
// rotation (DAT_00A4F3AC, set_minimap_rotation).
func (h *hudRuntime) mapSceneLoad(sc *missionScript) {
	if h.e == nil || h.e.FS == nil || h.ps == nil || h.ps.mp == nil || h.ps.mp.world == nil || h.ps.mp.world.Step == nil {
		return
	}
	m := h.sc.mapScene
	if m == nil {
		m = &briefMap{models: map[string]*rendering.RigidMesh{}}
		h.sc.mapScene = m
	}
	if len(m.actors) != 0 && m.lights != 0 {
		return
	}
	b, err := h.e.FS.ReadFile("script/scenario/" + h.ps.mp.world.Step.ObjectiveMapFileName + ".bm")
	if err != nil {
		return
	}
	m.bounds = [4]float32{}
	m.bmApply(resources.ParseBM(b), h.mapModel)
	rot := 0
	if sc != nil {
		rot = int(int16(sc.State().MinimapRotation))
	}
	m.pose = mapCameraFit(m.bounds, rot)
}

// mapModel loads MODEL\<name> (0x5AF3D0("MODEL\\", name)): the uploaded
// mesh (nil without a render stage) and its triangles; cached by name.
func (h *hudRuntime) mapModel(name string) (*rendering.RigidMesh, [][3][3]float32) {
	smo, _, err := resources.LoadSMO(h.e.FS, "model/"+name)
	if err != nil {
		return nil, nil
	}
	return h.mapUpload(name, smo), smoTriangles(smo)
}

// mapUpload uploads smo once per name on the preview stage's scene.
func (h *hudRuntime) mapUpload(name string, smo *resources.SMO) *rendering.RigidMesh {
	m := h.sc.mapScene
	key := strings.ToLower(name)
	if rm, ok := m.models[key]; ok {
		return rm
	}
	var rm *rendering.RigidMesh
	if h.e.preview != nil && h.e.preview.stage != nil && h.e.preview.stage.Scene != nil {
		ss := h.e.preview.stage
		rm = rendering.UploadRigidModel(ss.Scene.State.Device(), ss.Scene, smo, ss.ResolveTexture)
	}
	m.models[key] = rm
	return rm
}

// mapMarkersOpen is 0x730BE0 on entering page 5: the hero markers, then the
// record markers, each dropped on the map and drawn with combine 0x20022.
// Open: type-0 records (a fixed .MAP position) need the zone origin
// (zone record +0x44 / +0x48 added by 0x71BF10) and every zone's .MAP; the
// port keeps the current stage's records without that origin, so they are
// not placed.
func (h *hudRuntime) mapMarkersOpen(sc *missionScript) {
	m := h.sc.mapScene
	if m == nil || h.ps == nil || h.ps.mp == nil || h.ps.mp.ents == nil {
		return
	}
	m.markers = m.markers[:0]
	var types *entities.UnitTypeTable
	if sc != nil {
		types = sc.utypes
	}
	ks := mapHeroMarkers(h.ps.mp.ents, types, h.ps.recno)
	ks = append(ks, mapRecordMarkers(h.ps.mp.ents, h.mapRecords(), h.ps.recno)...)
	for _, k := range ks {
		smo, _, err := resources.LoadSMO(h.e.FS, "model/"+k.model)
		if err != nil {
			continue
		}
		rm := h.mapUpload(k.model, smo)
		if rm == nil {
			continue
		}
		for _, p := range rm.Planes("mapmarker", m.place(k)) {
			p.Combine = mapMarkerFlag
			m.markers = append(m.markers, p)
		}
	}
}

// mapRecord is the part of a minimap record (0xAE bytes) 0x730BE0 reads:
// icon +0x40, type +0x49, label +0x4B, shown +0x9F, pulsing +0xA0.
type mapRecord struct {
	Icon, Label    string
	Type           int32
	Enabled, Pulse bool
}

// mapRecords are the minimap records the port keeps, with their script
// visibility, and the appended Cursor record.
func (h *hudRuntime) mapRecords() []mapRecord {
	var out []mapRecord
	for _, mk := range h.markers {
		out = append(out, mapRecord{Icon: mk.Icon, Label: mk.Label, Type: mk.Type, Pulse: mk.Pulsing(), Enabled: h.enabled.Get(mk.Name)})
	}
	return append(out, mapRecord{Icon: "CURSOR", Type: 2, Enabled: true})
}

// mapMarkersClose is 0x731930 on leaving page 5: the marker actors (+8 ==
// -1) leave the scene; the map actors and lights stay.
func (h *hudRuntime) mapMarkersClose() {
	if m := h.sc.mapScene; m != nil {
		m.markers = m.markers[:0]
	}
}
