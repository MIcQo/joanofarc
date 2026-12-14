package rendering

import (
	"sort"

	"joanofarc/internal/platform"
	"joanofarc/internal/rules"
)

// SubView is an extra camera with its own scene list drawn into a part of
// the screen, as the objective menu's preview views are (siege page camera
// +0x179 over scene +0x175, ctor 0x738E30; map page camera +0x1CC over scene
// +0x1C8, ctor 0x72D380). Such a view is made by 0x613650 / 0x613730 and set
// up by the menu: viewport 0x613BF0(x1, y1, x2, y2) in screen (canvas)
// pixels, clear flags 0x613D30(0, 1, ..) = no colour clear, depth clear
// (0x614760: +0xCE TARGET, +0xCF ZBUFFER), near 1.0 / far 8193.0 (0x613CA0),
// and fog off: the fog enable +0x5C stays 0 (0x613730), so 0x616B80 turns
// fog off (0x5C09A0) for it [C].
type SubView struct {
	// X1, Y1, X2, Y2 is the inclusive viewport on the 1024x768 canvas.
	X1, Y1, X2, Y2 int
	Pose           Pose
	Near, Far      float32
	// Light holds the view's ambient (AmbientColor) and directional
	// (SunColor, SunDirection) light; Points its point lights.
	Light  ActiveLightState
	Points []PointLight
	Planes []RenderPlane
}

// SubViewNear and SubViewFar are 0x613730's defaults kept by the menu views
// (0x613CA0(1.0, 8193.0, 8193.0)).
const (
	SubViewNear float32 = 1.0
	SubViewFar  float32 = 8193.0
)

// renderSubViews draws the extra views after the world (and before the 2D
// UI): each clears depth only, then draws its opaque planes and its
// transparent planes far to near, without fog.
func (s *Scene) renderSubViews(winW, winH int, r rules.Rules, stats *FrameStats) error {
	if len(s.SubViews) == 0 {
		return nil
	}
	dev := s.State.Device()
	vp := VirtualViewport(winW, winH, r.WidescreenUI)
	fog, points := s.FogMode, s.PointLights
	defer func() { s.FogMode, s.PointLights = fog, points }()
	s.FogMode = FogNone
	clipOff := [4]float32{0, 0, 0, 1}
	for i := range s.SubViews {
		v := &s.SubViews[i]
		sx := float32(vp.W) / float32(VirtualWidth)
		sy := float32(vp.H) / float32(VirtualHeight)
		x := vp.X + int(float32(v.X1)*sx+0.5)
		yTop := vp.Y + int(float32(v.Y1)*sy+0.5)
		w := int(float32(v.X2-v.X1+1)*sx + 0.5)
		h := int(float32(v.Y2-v.Y1+1)*sy + 0.5)
		if w <= 0 || h <= 0 {
			continue
		}
		s.State.SetViewport(x, winH-yTop-h, w, h)
		s.State.SetDepthState(true, true, platform.CompareLessEqual)
		dev.Clear(false, true, true, [4]float32{})
		cam := Camera{Pose: v.Pose, FOVDeg: DefaultFOVDeg, Aspect: float32(w) / float32(h), Near: v.Near, Far: v.Far}
		vpm := cam.ViewProj()
		eye := cam.EyePosition()
		s.PointLights = v.Points
		var trans []RenderPlane
		for _, p := range v.Planes {
			if p.Transparent {
				trans = append(trans, p)
				continue
			}
			if err := s.renderStandardPlane(p, cam, vpm, eye, v.Light, false, clipOff); err != nil {
				return err
			}
			stats.SubViewDraws++
		}
		sort.SliceStable(trans, func(a, b int) bool {
			return planeCenter(trans[a]).Sub(eye).LenSqr() > planeCenter(trans[b]).Sub(eye).LenSqr()
		})
		for _, p := range trans {
			if err := s.renderStandardPlane(p, cam, vpm, eye, v.Light, false, clipOff); err != nil {
				return err
			}
			stats.SubViewDraws++
		}
	}
	s.State.SetViewport(0, 0, winW, winH)
	return nil
}
