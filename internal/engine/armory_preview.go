package engine

import (
	"strings"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/animation"
	"joanofarc/internal/rendering"
	"joanofarc/internal/ui"
)

// Armory 3-D item preview (ctor 0x6B9870, open 0x6BA4B0 -> 0x6BA8B0, update
// 0x6BB750, draw 0x6BBC50 from the render 0x4D48F0) [C: dq + dis].
//
// The ctor builds scene +0x1C and camera +0x18: viewport 0x613BF0(.., 0x200,
// 0xC0, 0x3DF, 0x29F), clear 0x613D30(0, 1, black) (depth only), clip
// 0x613CA0(1.0, 8193.0, 8193.0), and the scene's one light, a type 0 ambient
// (0x5C58A0(0): intensity +0x30 = 1.0) of colour DAT_00A69CD0 = 0xFFF0F0F0
// (written by the static init 0x60BAF0). The camera pose stays 0x616D50's
// default (0x613730: pivot 0, heading, pitch and roll 0, distance 100).
//
// 0x6BA8B0 puts one actor (+0x24, 0x5AAB20) at the origin, scale +0x28 =
// 1.0, heading 0x5AC6A0(0): the item type's base Model (0x4A3F20(0) = type
// +6, loaded by 0x4A39F0(0, 0); an animated model gets the clip library
// <model dir>\ANIM\<name>, type +0xAF), and when it has one plays "default"
// looped from the real clock DAT_00A500B2 (0x5ABE30(.., "default", now, 1,
// 0, 0)). Then it reads the camera pose (0x6140A0), sets pivot z (pose +0xC)
// and distance (pose +0x1C) by item class / type (dis 0x6BAE24-0x6BAE7B) and
// writes it back (0x614040).
//
// 0x6BA4B0 makes the actor translucent (0x5AE590(1)) with body colour
// 0x00FFFFFF (0x5D5E80); 0x6BB750, in states 1 and 3, sets the body alpha to
// __ftol(255.0 * widget alpha +0x483) (dis 0x6BB873-0x6BB897), the shared
// fade of the eight armory widgets (all 0x61F1B0(1 / 0, 6.0)). 0x6BBC50
// renders camera +0x18 after the 2-D batch that holds the armory widgets
// (0x6BBAC0 queues them at 0x4D5FE3, the flush at 0x4D615D precedes the
// camera at 0x4D6241), so the preview lies over the armory and under later
// 2-D (Batch2D.MarkUnderlay).

// Camera +0x18 viewport and the light of scene +0x1C.
const (
	armoryViewX1, armoryViewY1 = 0x200, 0xC0
	armoryViewX2, armoryViewY2 = 0x3DF, 0x29F
	armoryAmbient              = float32(0xF0) / 255 // DAT_00A69CD0 = 0xFFF0F0F0
	armoryAlphaScale           = 255.0               // _DAT_009CFB68
)

// Item class / type ids the camera fit tests: *(short*)T == 6 (WEAPON),
// T[1] == 10 ("Normal Two Hand Weapon").
const (
	armoryClassWeapon = 6
	armoryTypeTwoHand = ui.ItemTypeTwoHand
)

// armoryCamera is the pose 0x6BA8B0 writes: pivot z and distance by item
// class and type, everything else 0x616D50's default.
func armoryCamera(class, typ int) rendering.Pose {
	switch {
	case class == armoryClassWeapon && typ == armoryTypeTwoHand:
		return rendering.Pose{PivotZ: 60, Distance: 150} // 0x42700000, 0x43160000
	case class == armoryClassWeapon:
		return rendering.Pose{PivotZ: 40, Distance: 100} // 0x42200000, 0x42C80000
	}
	return rendering.Pose{PivotZ: 30, Distance: 85} // 0x41F00000, 0x42AA0000
}

// armoryPreview is actor +0x24 and camera +0x18 of the open armory.
type armoryPreview struct {
	model   *weaponModel
	anim    *animation.Animator // nil: no clip library or no "default" clip
	pose    rendering.Pose
	palette [][16]float32
}

// armoryPreviewOf is the model part of 0x6BA8B0 for item type typeID; nil
// when the type has no loadable base Model or no stage is up.
func (h *hudRuntime) armoryPreviewOf(sc *missionScript, typeID int) *armoryPreview {
	if h.e == nil || h.e.preview == nil || h.e.preview.objs == nil || sc == nil || sc.items == nil {
		return nil
	}
	d, ok := sc.items.ByID(typeID)
	if !ok {
		return nil
	}
	wo := h.e.preview.objs
	m := wo.model(strings.TrimSpace(d.Raw["model"]), "item")
	if m == nil {
		return nil
	}
	p := &armoryPreview{model: m, pose: armoryCamera(ui.ItemClassID(d.ItemClass), ui.ItemTypeID(d.ItemType))}
	if a := wo.anims[m]; a != nil {
		if clip, ok := a.lib.Clip("default"); ok {
			p.anim = animation.NewAnimator(a.rig)
			p.anim.Play(a.lib, clip, animation.PlayOptions{Loop: true})
		}
	}
	return p
}

// advance runs the "default" clip on the real clock.
func (p *armoryPreview) advance(realDtMs int64) {
	if p != nil && p.anim != nil {
		p.anim.Advance(int(realDtMs))
	}
}

// armoryAlpha is the body alpha 0x6BB750 writes for a widget alpha.
func armoryAlpha(a float32) float32 {
	return float32(int32(float32(armoryAlphaScale)*a)) / 255
}

// subView is camera +0x18's frame: the translucent actor at the origin with
// body alpha alpha (0..1), lit by the ambient light only.
func (p *armoryPreview) subView(alpha float32) rendering.SubView {
	var planes []rendering.RenderPlane
	if p.anim != nil && p.model.skinned != nil {
		p.palette = animation.Palette(p.anim.Pose(), p.palette)
		planes = p.model.skinned.Planes("item", mgl32.Ident4(), p.palette)
	} else {
		planes = p.model.planes("item", mgl32.Ident4())
	}
	translucent(planes, armoryAlpha(alpha))
	return rendering.SubView{
		X1: armoryViewX1, Y1: armoryViewY1, X2: armoryViewX2, Y2: armoryViewY2,
		Pose: p.pose, Near: rendering.SubViewNear, Far: rendering.SubViewFar,
		Light: rendering.ActiveLightState{
			AmbientColor: [3]float32{armoryAmbient, armoryAmbient, armoryAmbient},
			FogStart:     rendering.SubViewFar, FogEnd: rendering.SubViewFar,
		},
		Planes: planes,
	}
}

// translucent is the 0x5AE590(1) draw state of an actor's body planes with
// body alpha a: transparent pass, soft alpha reference, diffuse alpha * a.
func translucent(planes []rendering.RenderPlane, a float32) {
	soft := rendering.AlphaRef(rendering.FlagSoftAlpha)
	for i := range planes {
		d := planes[i].Diffuse
		if d == ([4]float32{}) {
			d = [4]float32{1, 1, 1, 1}
		}
		d[3] *= a
		planes[i].Diffuse, planes[i].Transparent, planes[i].AlphaRef = d, true, soft
	}
}

// armoryAdvance steps the preview clip on the real clock (econAdvance runs
// it while the armory is open).
func (h *hudRuntime) armoryAdvance(realDtMs int64) { h.sc.econ.arView.advance(realDtMs) }

// armoryDraw queues the preview between the two 2-D passes.
func (h *hudRuntime) armoryDraw() {
	e := &h.sc.econ
	if e.ar == nil || e.arView == nil {
		return
	}
	alpha := float32(1)
	if e.ar.Slide != nil {
		alpha = e.ar.Slide.Left.Alpha
	}
	h.renderer.MarkUnderlay()
	h.addSubView(e.arView.subView(alpha))
}
