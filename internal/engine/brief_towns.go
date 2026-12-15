package engine

import (
	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/rendering"
	"joanofarc/internal/ui"
)

// Objective menu page 3, the townships: camera +0x109 over the map scene
// +0x1C8 (brief_map.go). The widget ctor 0x7369C0 makes it with viewport
// 0x613BF0(.., 0x30, 0, 0x3FF, 0x2FF), depth clear only and clip
// 0x613CA0(1.0, 8097.0, 8097.0); the menu list 0x720BC0 draws it on page 3.
// Every menu open (0x71EFC0) fits it with 0x736F30 right after the map
// scene load 0x72D6F0; the menu update 0x721270 pans it with 0x738340 while
// page 3 shows.

const (
	townViewX1, townViewY1 = 0x30, 0
	townViewX2, townViewY2 = 0x3FF, 0x2FF
	townViewNear           = 1.0
	townViewFar            = 8097.0 // 0x45FD0800
)

// 0x736F30's pose: the centre of the scene bounds at z 0, heading (90 - 90
// * DAT_00A4F3AC) degrees, pitch pi/2 (0x3FC90FDB, straight down), distance
// 600.0 (0x44160000). Pose dword 9 is set to 0.5; the camera build 0x6141A0
// does not read it, so the port has no field for it.
const (
	townPitch = 1.5707964
	townDist  = 600.0
)

// 0x738340's pan: a hovered row's territory +0x30 / +0x34 scaled by
// 200 / 16384 (_DAT_009CFCA0 / _DAT_009DF4FC), else the bounds centre; each
// axis steps 15.0 (_DAT_009CFC54) per original frame while its truncated
// value is more than 15 from the truncated target, then snaps to it.
const (
	townPanStep  = 15.0
	townMapScale = 200.0 / 16384.0
)

// townCam is camera +0x109's pose and the pan's frame clock.
type townCam struct {
	pose rendering.Pose
	acc  int64 // real ms not yet run as pan frames
}

// townCameraFit is 0x736F30 for the scene bounds b and the minimap rotation.
func townCameraFit(b [4]float32, rot int) rendering.Pose {
	return rendering.Pose{
		PivotX:   (b[0] + b[2]) / 2,
		PivotY:   (b[1] + b[3]) / 2,
		HDirDeg:  mgl32.RadToDeg((90 - float32(rot)*90) * 0.017453292),
		VDirDeg:  mgl32.RadToDeg(townPitch),
		Distance: townDist,
	}
}

// townPanAxis is one axis of 0x738340 (__ftol truncation on both sides).
func townPanAxis(cur, tgt float32) float32 {
	c, t := int32(cur), int32(tgt)
	switch {
	case c < t:
		if c < t-townPanStep {
			return cur + townPanStep
		}
		return tgt
	case c > t:
		if c > t+townPanStep {
			return cur - townPanStep
		}
		return tgt
	}
	return cur
}

// townTarget is the pan target of 0x738340 for the page state.
func (m *briefMap) townTarget(towns *ui.TownshipsModel) (x, y float32) {
	if towns != nil {
		if i := towns.HoveredTown(); i >= 0 && i < len(towns.Towns) {
			c := towns.Towns[i].Coord
			return float32(c[0]) * townMapScale, float32(c[1]) * townMapScale
		}
	}
	return (m.bounds[0] + m.bounds[2]) / 2, (m.bounds[1] + m.bounds[3]) / 2
}

// townPan runs the pan for realDtMs of menu time. The original runs it
// once per rendered frame; the port runs it once per ui.XPFrameMs (the
// frame length the XP odometer uses for the same kind of per-frame step)
// and carries the remainder, so the camera path is the same for any frame
// length.
func (m *briefMap) townPan(towns *ui.TownshipsModel, realDtMs int64) {
	m.town.acc += realDtMs
	for m.town.acc >= ui.XPFrameMs {
		m.town.acc -= ui.XPFrameMs
		x, y := m.townTarget(towns)
		m.town.pose.PivotX = townPanAxis(m.town.pose.PivotX, x)
		m.town.pose.PivotY = townPanAxis(m.town.pose.PivotY, y)
	}
}

// townOpen is the 0x736F30 call of the menu open.
func (h *hudRuntime) townOpen(sc *missionScript) {
	m := h.sc.mapScene
	if m == nil {
		return
	}
	rot := 0
	if sc != nil {
		rot = int(int16(sc.State().MinimapRotation))
	}
	m.town = townCam{pose: townCameraFit(m.bounds, rot)}
}

// townAdvance is the per-frame 0x738340 call of the menu update 0x721270:
// the hover frame widget +0xD7 steps on every page, its fade target and the
// camera pan follow the hover on page 3 only.
func (h *hudRuntime) townAdvance(realDtMs int64) {
	n, m := &h.sc.nav, h.sc.mapScene
	if h.pages.Current != ui.PageBrief {
		return
	}
	n.townFrame.Advance(realDtMs)
	if n.page != 3 {
		return
	}
	ui.TownFrameStep(&n.townFrame, n.towns)
	if m != nil {
		m.townPan(n.towns, realDtMs)
	}
}

// townView is camera +0x109's frame.
func (m *briefMap) townView() rendering.SubView {
	return m.viewFrom(rendering.SubView{X1: townViewX1, Y1: townViewY1, X2: townViewX2, Y2: townViewY2,
		Pose: m.town.pose, Near: townViewNear, Far: townViewFar})
}
