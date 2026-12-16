package engine

import (
	"math"
	"path"
	"strings"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
)

// Stage objects (.stg CreateObject) are drawn with the model of their object
// type: the .pro Model in the .pro's directory (item\<dir of the type code>),
// as the item factory loads it (0x49EA90 / 0x4A0160). The static bake shows
// the rigid (.SMO) ones; the skinned (.AM1) ones that are not structures
// (tents, flags) are drawn here every frame.

// propModelOf is the model file and directory of a stage object's type
// ("" when the type or its Model is unknown).
func propModelOf(types *resources.ObjectTypes, p resources.StageProp) (file, dir string) {
	if types == nil {
		return "", ""
	}
	ty, ok := types.Lookup(p.Path, p.ObjectFile)
	if !ok {
		return "", ""
	}
	m := strings.TrimSpace(ty.Proto.Model)
	if m == "" || strings.EqualFold(m, "none") {
		return "", ""
	}
	return m, path.Join("item", path.Dir(strings.ReplaceAll(ty.Code, "\\", "/")))
}

// stagePropModel is the static bake's PropModel hook (nil without types).
func (e *Engine) stagePropModel() func(resources.StageProp) (string, string) {
	if e == nil || e.FS == nil {
		return nil
	}
	types, err := loadObjectTypes(e.FS)
	if err != nil {
		return nil
	}
	return func(p resources.StageProp) (string, string) { return propModelOf(types, p) }
}

// stagePropDecor is the static bake's PropDecor hook: the stage objects
// whose type is class 6 ("Grass Terrain Object", type+0x02 == 6), merged per
// sector and faded by distance (i39 2.7) (nil without types).
func (e *Engine) stagePropDecor() func(resources.StageProp) bool {
	if e == nil || e.FS == nil {
		return nil
	}
	types, err := loadObjectTypes(e.FS)
	if err != nil {
		return nil
	}
	return func(p resources.StageProp) bool {
		ty, ok := types.Lookup(p.Path, p.ObjectFile)
		return ok && strings.EqualFold(strings.TrimSpace(ty.ItemType), "Grass Terrain Object")
	}
}

// stagePropTransparent reports stage objects whose type has CanTransparent.
func stagePropTransparent(types *resources.ObjectTypes, p resources.StageProp) bool {
	if types == nil {
		return false
	}
	ty, ok := types.Lookup(p.Path, p.ObjectFile)
	return ok && ty.CanTransparent
}

// propDraw is one skinned stage object drawn live.
type propDraw struct {
	node *nodeScene
	prop resources.StageProp
	m    *weaponModel
	mat  mgl32.Mat4
	// cell is the object's scene sector link (render_actor_fx.go
	// objectSector).
	cell int
}

// propMatrix is the stage bake's prop transform: position, yaw HD and pitch
// VD in degrees, uniform Scale.
func propMatrix(p resources.StageProp) mgl32.Mat4 {
	sc := p.Scale
	if sc <= 0 {
		sc = 1
	}
	return mgl32.Translate3D(p.X, p.Y, p.Z).
		Mul4(mgl32.HomogRotate3DZ(float32(float64(p.HD) * math.Pi / 180))).
		Mul4(mgl32.HomogRotate3DY(float32(float64(p.VD) * math.Pi / 180))).
		Mul4(mgl32.Scale3D(sc, sc, sc))
}

// matchProps collects (once) the skinned stage objects of the shown stage
// that no structure draws, loading their models.
func (wo *worldObjects) matchProps() {
	if wo.propsReady || wo.pv == nil || wo.pv.stage == nil || wo.pv.stage.Stage == nil || wo.e == nil || wo.e.FS == nil {
		return
	}
	if set, _ := wo.structureSet(); set != nil && !wo.structsReady {
		return // structures first, so a structure is not drawn twice
	}
	wo.propsReady = true
	types, err := loadObjectTypes(wo.e.FS)
	if err != nil {
		return
	}
	for i, p := range wo.pv.stage.Stage.Props {
		if wo.structProps[i] {
			continue
		}
		f, d := propModelOf(types, p)
		if !strings.EqualFold(path.Ext(f), ".am1") {
			continue
		}
		if m := wo.model(f, d); m != nil {
			wo.props = append(wo.props, propDraw{prop: p, m: m, mat: propMatrix(p)})
		}
	}
}

// propPlanes draws the skinned stage objects: the model's "default" clip
// (else its first clip) at the combat clock, held on its last frame
// [H: the original's idle clip choice and looping for plain objects are not
// read].
func (wo *worldObjects) propPlanes(out []rendering.RenderPlane) []rendering.RenderPlane {
	wo.matchProps()
	var clock uint32
	if set, _ := wo.structureSet(); set != nil {
		clock = set.Clock
	}
	cull := &wo.pv.cull
	for i := range wo.props {
		d := &wo.props[i]
		a := wo.anims[d.m]
		if !cull.model(d.m, a, d.mat, &cull.props) {
			continue
		}
		first := len(out)
		if a != nil && d.m.skinned != nil {
			pal := wo.framePalette(a.palette(structure.View{Clip: "default"}, clock, nil))
			out = d.m.skinned.AppendPlanes(out, "prop", d.mat, pal)
		} else {
			out = d.m.appendPlanes(out, "prop", d.mat)
		}
		if ps := wo.pv.play; ps != nil {
			setPlaneSector(out[first:], ps.objectSector(&d.cell, [3]float32{d.prop.X, d.prop.Y, d.prop.Z}))
		}
	}
	return out
}
