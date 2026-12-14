package rendering

import (
	"testing"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/rules"
)

func TestFlareStrength(t *testing.T) {
	for _, c := range []struct {
		sx, sy int
		want   float32
	}{
		{512, 384, 1}, {0, 0, 1}, {1024, 768, 1}, // on screen: full strength
		{-50, 384, 0.5}, {1074, 384, 0.5}, {512, 818, 0.5}, // 50 px off: half
		{-30, 868, 0}, {-100, 0, 0}, {-400, -400, 0}, // max(ox, oy) >= 100: gone
	} {
		if got := FlareStrength(c.sx, c.sy, 1024, 768); got != c.want {
			t.Errorf("FlareStrength(%d,%d) = %v, want %v", c.sx, c.sy, got, c.want)
		}
	}
}

func TestFlareQuads(t *testing.T) {
	q := FlareQuads(612, 284, 1024, 768, 1, nil)
	if len(q) != 5 {
		t.Fatalf("%d quads", len(q))
	}
	// sun01a at p 1.0: centred on the sun, 220 px, alpha 0x55.
	if q[0] != (FlareQuad{Element: 0, X1: 502, Y1: 174, X2: 721, Y2: 393, Alpha: 0x55}) {
		t.Fatalf("sun01a %+v", q[0])
	}
	// len01a at p -0.2: centre 512 + trunc(100 * -0.2) = 492, 384 + trunc(-100 * -0.2) = 404.
	if q[4].X1 != 492-165 || q[4].Y1 != 404-165 || q[4].X2 != 492-165+329 {
		t.Fatalf("len01a %+v", q[4])
	}
	// 50 px off the right edge: alpha trunc(0x55 * 0.5) = 42; the sun sprite
	// (centred at 1074) still reaches the screen.
	q = FlareQuads(1074, 384, 1024, 768, 1, q[:0])
	if q[0].Alpha != 42 || q[0].X1 != 1074-110 {
		t.Fatalf("faded %+v", q[0])
	}
	// Far off screen every element of positive p is culled.
	q = FlareQuads(5000, 384, 1024, 768, 1, q[:0])
	for _, e := range q {
		if SunFlareElements[e.Element].Pos > 0.5 {
			t.Fatalf("element %d not culled", e.Element)
		}
	}
}

func TestSkyBodiesMoonAndSun(t *testing.T) {
	s, _ := NewHeadlessScene()
	cam := NewCamera(Pose{PivotX: 0, PivotY: 0, PivotZ: 0, VDirDeg: -30, Distance: 0}, 1024, 768)
	fwd := cam.Forward()
	night := ActiveLightState{LightDir: [3]float32{0, 0, 2}, scHave: true}
	s.updateSkyBodies(cam, night, 1024, 768)
	if !s.Sky.moonOn || s.Sky.moonPos != [3]float32{0, 0, MoonDistance} {
		t.Fatalf("moon %v %v", s.Sky.moonOn, s.Sky.moonPos)
	}
	// Day: the sun lies against the light direction; looking at it with a
	// clear line of sight gives the flare at the canvas centre.
	day := ActiveLightState{LightDir: [3]float32{-fwd[0], -fwd[1], -fwd[2]}, scHave: true}
	var got [2][3]float32
	s.Sky.SunClear = func(eye, sun [3]float32) bool { got = [2][3]float32{eye, sun}; return true }
	s.updateSkyBodies(cam, day, 1024, 768)
	if s.Sky.moonOn {
		t.Fatal("moon must be removed by day (0x4A7BA0)")
	}
	if len(s.Sky.flare) != 5 || s.Sky.flare[0].X1 != 512-110 || s.Sky.flare[0].Y1 != 384-110 {
		t.Fatalf("flare %+v", s.Sky.flare)
	}
	want := mgl32.Vec3(got[0]).Add(fwd.Mul(cam.Far / 2))
	if d := mgl32.Vec3(got[1]).Sub(want).Len(); d > 1e-2 {
		t.Fatalf("sun point %v, want %v", got[1], want)
	}
	// Rain / blocked sight: no flare.
	s.Sky.SunClear = func(_, _ [3]float32) bool { return false }
	s.updateSkyBodies(cam, day, 1024, 768)
	if len(s.Sky.flare) != 0 {
		t.Fatal("blocked sun drew a flare")
	}
	// Looking away from the sun: depth test fails.
	s.Sky.SunClear = func(_, _ [3]float32) bool { return true }
	away := ActiveLightState{LightDir: [3]float32{fwd[0], fwd[1], -0.5}, scHave: true}
	s.updateSkyBodies(cam, away, 1024, 768)
	if len(s.Sky.flare) != 0 {
		t.Fatal("sun behind the camera drew a flare")
	}
	// No scatter sky (0x614630 false): a created moon stays.
	s.updateSkyBodies(cam, night, 1024, 768)
	s.updateSkyBodies(cam, ActiveLightState{LightDir: day.LightDir}, 1024, 768)
	if !s.Sky.moonOn {
		t.Fatal("moon removed without 0x4A7BA0")
	}
	// RTS: frozen.
	s.Sky.Frozen = true
	s.updateSkyBodies(cam, day, 1024, 768)
	if !s.Sky.moonOn {
		t.Fatal("frozen sky changed")
	}
}

func TestRenderFrameDrawsFlare(t *testing.T) {
	s, _ := NewHeadlessScene()
	s.Sky.FlareTex, s.Sky.FlareW, s.Sky.FlareH = s.whiteTex, 1024, 1024
	s.Sky.FlareSprites = map[string]FlareSprite{"sun01a": {512, 512, 1023, 1023}, "len01a": {0, 0, 511, 511},
		"len02a": {512, 0, 1023, 511}, "len03a": {0, 512, 511, 1023}}
	s.Sky.flare = FlareQuads(512, 384, 1024, 768, 1, nil)
	n, err := s.renderFlare(1024, 768, 1024, 768)
	if err != nil || n != 1 {
		t.Fatalf("flare draws %d err %v", n, err)
	}
	if w, h := flareCanvas(1920, 1080); w != 1365 || h != 768 {
		t.Fatalf("canvas %dx%d", w, h)
	}
	st, err := s.RenderFrame(NewCamera(Pose{VDirDeg: -30}, 1024, 768), 1024, 768, 0.016, 720, WeatherNone, rules.Parity())
	if err != nil {
		t.Fatal(err)
	}
	_ = st
}
