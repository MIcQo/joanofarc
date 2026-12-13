package engine

import (
	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/rendering"
)

// RTS selection indicators (i39 2.2, i35 2.8): every unit actor carries a
// hidden model\select*.SMO child of its root node, chosen by the body shape
// (rendering.SelectionModel), shown by 0x519250 only while the RTS
// selection shows it, never for body shapes 2 and 7, hidden during a cut
// scene. The model keeps the SMO loader's default material.

// selectionPlanes appends the indicator of every selected unit drawn this
// frame. [H] (i57 r50) the indicator is drawn with the actor's root matrix (position,
// heading and unit scale); the node's own transform is the identity.
func (wo *worldObjects) selectionPlanes(out []rendering.RenderPlane) []rendering.RenderPlane {
	pv := wo.pv
	ps := pv.play
	if ps == nil || ps.rts == nil || !ps.rts.Active || len(ps.rts.Selected) == 0 || ps.cb == nil || ps.cutActive() {
		return out
	}
	for rec, on := range ps.rts.Selected {
		if !on {
			continue
		}
		cu := ps.cb.get(int(rec))
		if cu == nil {
			continue
		}
		var model mgl32.Mat4
		switch {
		case rec == ps.recno && pv.actor != nil:
			model = pv.actor.model
		case pv.mission != nil:
			a := pv.mission.actorByRecno(rec)
			if a == nil || pv.mission.modelHidden != nil && pv.mission.modelHidden(int(rec)) {
				continue // no unit actor drawn: no indicator
			}
			model = a.model
		default:
			continue
		}
		shape := specialKind(cu.special)
		if !rendering.SelectionVisible(shape, true, true) {
			continue
		}
		m := wo.model(rendering.SelectionModel(shape)+".SMO", "model")
		if m == nil || !pv.cull.sphere(matPos(model), cullRadius(m.reach(1)*matScale(model))) {
			continue
		}
		out = m.appendPlanes(out, "select", model)
	}
	return out
}
