package engine

import (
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
			ps.pv.stage.Scene.SetLightGroupAtt1(ls[i].src.ID, ls[i].f.Value)
		}
	}
}
