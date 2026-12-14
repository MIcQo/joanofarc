package engine

import (
	"strings"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
)

// Light group flicker (i47 section 6, i30b G10, i35 2.7): the CreateLight
// blocks of the stage form light groups (resources.LoadStageLightGroups);
// the world update walks them from the last to the first (0x4B0780, first
// call of the world block of 0x4E5FC0, before the units) and runs 0x4AFD60
// on each. Mode 1 (RANDOM_ATTENUATION) draws from the gameplay generator
// 0xA45FA8 once per update, plus once per phase change; a group without
// lights draws nothing. The value is the linear attenuation ATT1 (light
// +0x4C) of every light of the group: the sector point lights take it at
// their next draw (Scene.SetLightGroupAtt1, i70 Q3).

// lightGroup is one group record and its light count.
type lightGroup struct {
	f      rendering.LightFlicker
	lights int
	src    resources.StageLightGroup
	// item is the 1-based Scene.PointLights index of an item light's group
	// (0: a stage CreateLight group).
	item int
}

// loadLightGroups reads the light groups of the shown stage.
func (wo *worldObjects) loadLightGroups() {
	ss := wo.pv.stage
	if ss == nil || ss.Prefix == "" || wo.e == nil || wo.e.FS == nil {
		return
	}
	for _, g := range resources.LoadStageLightGroups(wo.e.FS, ss.Prefix) {
		wo.lights = append(wo.lights, lightGroup{
			f:      rendering.LightFlicker{Mode: g.Mode, Min: g.Min, Max: g.Max, Speed: g.Speed, Value: g.Att1},
			lights: g.Lights, src: g,
		})
	}
}

// stepLightFlicker is 0x4B0780 for one world update at game clock now.
func (ps *playSession) stepLightFlicker(now uint32, dtMs int) {
	if ps.pv == nil || ps.pv.objs == nil || ps.cb == nil || ps.cb.rng == nil {
		return
	}
	ls := ps.pv.objs.lights
	for i := len(ls) - 1; i >= 0; i-- {
		if ls[i].lights == 0 {
			continue // 0x4B01E0 == 0: no step, no draw
		}
		if ls[i].f.Step(now, int32(dtMs), ps.cb.rng) && ps.pv.stage != nil {
			sc := ps.pv.stage.Scene
			if k := ls[i].item; k > 0 {
				if k <= len(sc.PointLights) {
					sc.PointLights[k-1].Att[1] = ls[i].f.Value
				}
				continue
			}
			sc.SetLightGroupAtt1(ls[i].src.ID, ls[i].f.Value)
		}
	}
}

// Item lights (0x49B7A0, called by the item actor builder 0x42F210 for an
// item with an actor and no light yet, item +0x92 == 0): when the item type
// has HasLight (+0x186) a light of type +0x187 is created in the global
// scene list (0x5EB5D0), so it lights every draw, with colour +0x189,
// angles +0x199 / +0x19D, position +0x18D..+0x195, ATT0..2 +0x1A1..+0x1A9
// and range +0x1AD; a new light group (0x4B0640, id at item +0x92) gets
// mode +0x188 (0x4AFCF0) and the light (0x4B0250), with min, max and rate
// left 0 by the group ctor 0x4AFBC0; a spot or point light's frame is
// parented to the item actor frame +0x8C (0x60EC70), so 0x5C5C30 places it
// at the actor frame times the local position.
//
// The stage objects are the items here: 0x4F3DF0 makes an item of every
// CreateObject except grass decorations (type +0x02 == 6) and WAVE (class
// 12). Shipped data: only the object types torch01 and footstep have
// HasLight (light_type 3, red, ATT 0 / 0.003 / 0.000005, Radius 500,
// RANDOM_ATTENUATION) and no shipped stage places them. Only point lights
// (type 3) are drawn: the scene shader has no spot, extra directional or
// ambient-add term for types 0..2, which no shipped type uses.
//
// [PORT] the groups are appended after the stage CreateLight groups (the
// original's order follows the actor builds); with no shipped item light
// the order cannot be observed.

// itemLightPoint is the scene point light of an item light at the item
// actor frame frame.
func itemLightPoint(l resources.ItemLight, frame mgl32.Mat4) rendering.PointLight {
	p := frame.Mul4x1(mgl32.Vec4{l.X, l.Y, l.Z, 1})
	return rendering.BMPointLight([3]float32{p[0], p[1], p[2]}, l.Colour[0], l.Colour[1], l.Colour[2], 1.0, l.Att, l.Radius)
}

// loadItemLights adds the item lights of the shown stage's objects to the
// scene's global point lights, each with its light group.
func (wo *worldObjects) loadItemLights() {
	ss := wo.pv.stage
	if ss == nil || ss.Stage == nil || ss.Scene == nil || wo.e == nil || wo.e.FS == nil {
		return
	}
	types, err := loadObjectTypes(wo.e.FS)
	if err != nil {
		return
	}
	std, _ := resources.LoadSTDSet(wo.e.FS)
	for _, p := range ss.Stage.Props {
		ty, ok := types.Lookup(p.Path, p.ObjectFile)
		if !ok || !ty.Light.Has || ty.Light.Type != 3 {
			continue
		}
		if std != nil {
			wave := false
			for i, r := range std.ItemClas {
				if i+1 == itemClassWave && strings.EqualFold(r.Code, ty.ItemClass) {
					wave = true
				}
			}
			if wave || itemTypeRow(std, ty) == itemTypeGrass {
				continue
			}
		}
		wo.addItemLight(ty.Light, propMatrix(p))
	}
}

// addItemLight is 0x49B7A0 for one item light at the item actor frame.
func (wo *worldObjects) addItemLight(l resources.ItemLight, frame mgl32.Mat4) {
	sc := wo.pv.stage.Scene
	sc.PointLights = append(sc.PointLights, itemLightPoint(l, frame))
	wo.lights = append(wo.lights, lightGroup{
		f:      rendering.LightFlicker{Mode: int32(l.Mode), Value: l.Att[1]},
		lights: 1, item: len(sc.PointLights),
	})
}
