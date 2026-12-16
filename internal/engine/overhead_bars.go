package engine

import (
	"encoding/binary"
	"math"
	"strconv"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/entities"
	"joanofarc/internal/physics"
	"joanofarc/internal/platform"
	"joanofarc/internal/rendering"
)

// Overhead HP bars (driver 0x43B890, bar 0x4FB320, creation 0x520270)
// [C i58 Q3, i30b G4, FACTS 656/657]. Flags +0x23/+0x27/+0x2B of the camera
// object 0xA48CC0 default to 1 at every mission start (0x5615C0) and F11
// toggles all three (0x562F40, no cheat gate). A bar exists for units that
// are AI-driven or the main character and whose type TriggerType mask has a
// bit of 0x6443 (ATTACK, ARROW_ATTACK, STONE_ATTACK, DOWN_ATTACK,
// EXPLOSIVE_ARROW_ATTACK, EXPLOSIVE_KEG_ATTACK). It is drawn when the actor
// is visible, no cut scene runs, the bar flag is on, the unit is not the
// controlled one (unless RTS), and outside RTS mode within 1000 units of the
// camera. The quad is a camera-facing billboard of constant screen size
// (overheadSize, RS 6) at the feet plus
// a BodyShape height (+30 mounted): frame texture LifeBarre, fill bar_english
// (hostile to the hero) or bar_french, coloured by hostility and rank with
// alpha 0x80 and drawn twice like the original's two fill quads.
//
// The LOD gate unit+0x22 < 3 is overheadLOD. The name label (0x520E80 /
// 0x5215F0) is drawn as projected HUD text by overhead_names.go.
// citizenBarHidden applies the class-0 hide flag.

// overheadFlags are +0x23 / +0x27 (bars) / +0x2B (names) of 0xA48CC0.
type overheadFlags struct {
	set                bool // false until the mission start reset ran
	flag23, bars, name bool
}

// reset is 0x5615C0 l.77-79: all three on at mission start.
func (f *overheadFlags) reset() { *f = overheadFlags{set: true, flag23: true, bars: true, name: true} }

// toggle is the F11 branch of 0x562F40.
func (f *overheadFlags) toggle() {
	if !f.set {
		f.reset()
	}
	f.flag23, f.bars, f.name = !f.flag23, !f.bars, !f.name
}

// barsOn reports the bar flag (on until the first toggle).
func (f *overheadFlags) barsOn() bool { return !f.set || f.bars }

// overheadTriggerMask is the creation filter of 0x520270 (type +0x11C).
const overheadTriggerMask = 0x6443

// overheadBarSize is the creation size of the 0x635260 billboard (16.0, 2.0,
// full extents). 0x4FB320 overwrites it every frame with overheadSize, so it
// only serves as the culling radius here [C i59].
var overheadBarSize = [2]float32{16, 2}

// Per-frame bar size of 0x4FB320 [C i59: doubles at 0x9D0A60 / 0x9D0A70]:
// width 0.24 * k and height 0.06 * k world units with k = view depth / near
// plane (4.0 in missions), so the bar keeps its size on screen (4:1, like
// LifeBarre).
const (
	overheadWidthK  = 0.24
	overheadHeightK = 0.06
	overheadNear    = 4.0
)

// overheadSize is the bar's full width and height at view depth.
func overheadSize(depth float32) (w, h float32) {
	k := depth / overheadNear
	return overheadWidthK * k, overheadHeightK * k
}

const (
	overheadMaxDist  = 1000 // hidden beyond this camera distance outside RTS
	overheadMountZ   = 30
	overheadFillStep = 64 // [PORT] fill width quantised to 1/64 (cached meshes)
	overheadFillU    = 0.78125
)

// overheadLOD is the driver gate unit+0x22 < 3 of 0x43B890: the distance class
// of 0x508880 (d^2 <= 4e6 class 1, <= 1.6e7 class 2, else 3 or 4), measured in
// the ground plane like the AI's distClass [C i58 Q3, FACTS i36].
func overheadLOD(ref, p [3]float32, heroPresent bool) bool {
	dx, dy := p[0]-ref[0], p[1]-ref[1]
	return physics.DistanceClass(dx*dx+dy*dy, false, heroPresent) < 3
}

// overheadBodyZ is the anchor height by BodyShape (specialKind index).
func overheadBodyZ(shape int) float32 {
	switch shape {
	case 4:
		return 95
	case 5:
		return 85
	case 6:
		return 77
	case 8:
		return 825
	case 10:
		return 625
	case 11:
		return 360
	}
	return 95
}

// overheadColour is the fill colour by hostility and rank (+0x120 0..3,
// clamped) with alpha 0x80 [C i30b G4; S: +0x120 is the rank].
func overheadColour(hostile bool, rank int) [4]float32 {
	friendly := [4][3]float32{{0, 0, 255}, {170, 170, 255}, {177, 221, 255}, {198, 255, 255}}
	enemy := [4][3]float32{{255, 0, 0}, {255, 150, 150}, {255, 215, 179}, {255, 255, 88}}
	t := &friendly
	if hostile {
		t = &enemy
	}
	c := t[min(max(rank, 0), 3)]
	return [4]float32{c[0] / 255, c[1] / 255, c[2] / 255, 128.0 / 255}
}

// overheadArt is the bar art: frame quad and textures, plus the fill meshes
// built on first use per quantised width.
type overheadArt struct {
	ready          bool
	frame          platform.MeshID
	fill           [overheadFillStep + 1]platform.MeshID
	life, eng, fra platform.TextureID
}

// fillMesh is the fill quad of 0x520270 in unit-quad space: x from
// -0.453125 to -0.453125 + k/64 * 0.78125, y from -0.03125 to 0.3125, u from
// 0 to k/64 * 0.78125, v from 0 (top) to 0.625.
func (wo *worldObjects) overheadFill(art *overheadArt, k int) platform.MeshID {
	if art.fill[k] != 0 {
		return art.fill[k]
	}
	f := float32(k) / overheadFillStep
	x0, x1 := float32(-0.453125), float32(-0.453125)+f*overheadFillU
	y0, y1 := float32(-0.03125), float32(0.3125)
	u1 := f * overheadFillU
	v := []float32{
		x0, y0, 0, 0, 0, 1, 0, 0.625, 1, 1, 1, 1,
		x1, y0, 0, 0, 0, 1, u1, 0.625, 1, 1, 1, 1,
		x1, y1, 0, 0, 0, 1, u1, 0, 1, 1, 1, 1,
		x0, y1, 0, 0, 0, 1, 0, 0, 1, 1, 1, 1,
	}
	b := make([]byte, 4*len(v))
	for i, x := range v {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(x))
	}
	sc := wo.pv.stage.Scene
	id := sc.State.Device().CreateMesh(b, rendering.StandardVertexLayout, []uint32{0, 1, 2, 0, 2, 3}, false)
	sc.TrackMesh(id)
	art.fill[k] = id
	return id
}

func (wo *worldObjects) overheadArt() *overheadArt {
	art := &wo.overhead
	if art.ready {
		return art
	}
	art.ready = true
	art.frame = unitQuad(wo.pv.stage.Scene)
	if r := wo.pv.stage.ResolveTexture; r != nil {
		art.life = r("LifeBarre", "INT8X6")
		art.eng = r("bar_english", "INT8X6")
		art.fra = r("bar_french", "INT8X6")
	}
	return art
}

// unitOffLabel is unit +0x31D, the overhead label object (0x53 bytes, ctor
// 0x520170 = memset 0) that carries the bar and the name. The port stores 1
// for "exists"; its byte +0x52 is the script side state "hpbarhide:<recno>".
const unitOffLabel = 0x31D

// showLabels is the label half of the unit show. The position commit
// 0x4FEE60 (l.101-151) calls the show 0x442820 for a unit that has a world
// node (+0x339) whose stream state +0x43 is set and is not shown yet (+0x2ED
// == 0); the show calls 0x52B970, which (l.292-305) creates the label object
// when the unit has none and either its +0x102 is set or it is the main
// character (recno == DAT_00A47C36). The port keeps every node loaded, so
// the show happens once, at the first commit inside a node box; cb.shown is
// that latch. The object is deleted by the death routine (0x7C6240 l.570,
// onDeath), set_unit_dead (0x656410, setUnitDead) and the unit delete.
func (cb *combatSim) showLabels() {
	if cb.scene == nil || len(cb.scene.stages) == 0 || cb.ps == nil || cb.ps.mp == nil ||
		cb.ps.mp.script == nil || cb.ps.mp.script.unitsHost == nil {
		return
	}
	h := cb.ps.mp.script.unitsHost
	var org [2]float32
	if cb.ps.mp.stage != nil {
		org = cb.ps.mp.stage.Origin
	}
	if cb.shown == nil {
		cb.shown = map[int]bool{}
	}
	main := h.MainUnit()
	for _, rec := range cb.order {
		u := cb.units[rec]
		if u == nil || cb.shown[rec] || !u.hero && u.act == nil {
			continue
		}
		p := cb.pos(u)
		if !cb.scene.inWorld([3]float32{p[0] + org[0], p[1] + org[1], p[2]}) {
			continue
		}
		cb.shown[rec] = true
		r := cb.record(u)
		if r == nil || binary.LittleEndian.Uint32(r.Raw[unitOffLabel:]) != 0 {
			continue
		}
		if rdI16(r.Raw[:], 0x102) != 0 || rec == main {
			putU32(r.Raw[:], unitOffLabel, 1)
			h.Side().Set(labelHideKey(rec), 0)
		}
	}
	for rec := range cb.shown {
		if cb.units[rec] == nil {
			delete(cb.shown, rec)
		}
	}
}

func labelHideKey(rec int) string { return "hpbarhide:" + strconv.Itoa(rec) }

// dropLabel deletes the label object of a unit (+0x31D = 0).
func dropLabel(r *entities.Unit) {
	if r != nil {
		putU32(r.Raw[:], unitOffLabel, 0)
	}
}

// citizenBarHidden is the tail of the bar update 0x4FB320 (dis 0x4FBC0F-
// 0x4FBC5E): for a unit whose type class (+2) is 0 and whose label byte
// +0x52 is 1 the bar quad's width and height are set to 0.01 (0x3C23D70A),
// the size it also gets beyond 1000 units from the camera. The byte is
// written by set_unit_hide_hit_point_bar_flag (0x652DE0) and by the kill
// interface (0x6DFE10, 0x6DFF10, 0x6E00B0, 0x6E01D0); for any other class it
// is never read.
func (cb *combatSim) citizenBarHidden(cu *cunit) bool {
	if cb.ps == nil || cb.ps.mp == nil || cb.ps.mp.script == nil || cb.ps.mp.script.unitsHost == nil {
		return false
	}
	h := cb.ps.mp.script.unitsHost
	r := cb.record(cu)
	if r == nil || binary.LittleEndian.Uint32(r.Raw[unitOffLabel:]) == 0 {
		return false
	}
	return h.UnitTypeInfo(rdI16(r.Raw[:], entities.UnitOffType)).Class == 0 && h.Side().Get(labelHideKey(cu.rec)) == 1
}

// overheadBarPlanes appends the bars of 0x43B890 / 0x4FB320.
func (wo *worldObjects) overheadBarPlanes(out []rendering.RenderPlane) []rendering.RenderPlane {
	pv := wo.pv
	ps := pv.play
	if ps == nil || ps.cb == nil || pv.mission == nil || ps.cutActive() || !ps.overhead.barsOn() {
		return out
	}
	rts := ps.rts != nil && ps.rts.Active
	cam := pv.cull.camera(pv)
	eye := cam.EyePosition()
	fwd := mgl32.Vec3(cam.Forward())
	heroU := ps.cb.get(ps.cb.hero)
	// Reference of the distance class 0x508880: the hero, in RTS the camera
	// (0x6140A0) [C FACTS i36; H: the camera eye stands for 0x6140A0].
	refPos := [3]float32(eye)
	if heroU != nil && !rts {
		refPos = ps.cb.pos(heroU)
	}
	var art *overheadArt
	for _, rec := range ps.cb.order {
		cu := ps.cb.units[rec]
		if cu == nil || cu.trig&overheadTriggerMask == 0 || !ps.cb.alive(cu) || cu.maxH <= 0 {
			continue
		}
		main := rec == ps.cb.hero
		if main && !rts {
			continue // the controlled unit has no bar outside RTS mode
		}
		if !main && cu.act == nil {
			continue
		}
		// Once shown, the label object persists through control changes.
		// A pre-show preview can render before the first simulation tick.
		if ps.cb.shown[rec] {
			r := ps.cb.record(cu)
			if r == nil || binary.LittleEndian.Uint32(r.Raw[unitOffLabel:]) == 0 {
				continue
			}
		}
		if !main && pv.mission.modelHidden != nil && pv.mission.modelHidden(rec) {
			continue
		}
		if ps.cb.citizenBarHidden(cu) {
			continue // 0x4FB320: the quad is shrunk to 0.01 x 0.01
		}
		p := ps.cb.pos(cu)
		z := overheadBodyZ(specialKind(cu.special))
		if ps.cb.mounted(cu) {
			z += overheadMountZ
		}
		if !main && !overheadLOD(refPos, p, heroU != nil) {
			continue // unit+0x22 >= 3: farther than 4000 units from the reference
		}
		anchor := [3]float32{p[0], p[1], p[2] + z}
		if !rts && mgl32.Vec3(anchor).Sub(eye).Len() > overheadMaxDist {
			continue
		}
		if !pv.cull.sphere(anchor, overheadBarSize[0]) {
			continue // the actor is not drawn this frame [H: tested at the bar]
		}
		if art == nil {
			art = wo.overheadArt()
		}
		hostile := heroU != nil && ps.cb.hostile(cu, heroU)
		frac := float32(min(max(cu.hp, 0), cu.maxH)) / float32(cu.maxH)
		k := int(frac*overheadFillStep + 0.5)
		bw, bh := overheadSize(mgl32.Vec3(anchor).Sub(eye).Dot(fwd))
		if bw <= 0 {
			continue // behind the eye
		}
		model := mgl32.Translate3D(anchor[0], anchor[1], anchor[2]).Mul4(mgl32.Scale3D(bw, bh, 1))
		base := rendering.RenderPlane{
			Name: "lifebar", Type: rendering.PlaneParticles, Billboard: true, Model: model,
			Transparent: true, Unlit: true, AlphaTest: true, Fog: rendering.FogNone,
		}
		fr := base
		fr.Mesh, fr.Tex0, fr.Diffuse = art.frame, art.life, [4]float32{1, 1, 1, 1}
		out = append(out, fr)
		if k > 0 {
			fill := base
			fill.Mesh, fill.Diffuse = wo.overheadFill(art, k), overheadColour(hostile, cu.ranking)
			fill.Tex0 = art.fra
			if hostile {
				fill.Tex0 = art.eng
			}
			out = append(out, fill, fill) // two identical fill quads (vertices 4-7 and 8-11)
		}
	}
	return out
}
