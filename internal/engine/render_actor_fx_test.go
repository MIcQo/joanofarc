package engine

import (
	"testing"

	"joanofarc/internal/rendering"
)

// i70 live wiring on mission 1: the hero's #S / #V shadow is loaded and set
// on its first plane, a light attack starts the slash trail, which draws a
// ribbon plane once the swing has samples, the shadow pass draws, and the
// stage sector lights exist with the unit sector link.
func TestActorFXLive(t *testing.T) {
	e, ps := bootPlay(t, 1, true)
	pv := e.preview
	ap := pv.actor
	if ap == nil || ap.shadow == nil || ap.shadow.sil == nil || len(ap.shadow.vol) == 0 {
		t.Fatalf("hero shadow assets %+v", ap.shadow)
	}
	if ap.trail == nil {
		t.Fatal("hero weapon has no slash trail")
	}
	sc := pv.stage.Scene
	sc.Shadows.Level = 3
	cam := rendering.NewCamera(pv.pose, 640, 480)
	started := false
	drawn := false
	for i := 0; i < 90 && !drawn; i++ {
		if i%15 == 0 {
			ps.feed(attackFrame(t, ps))
		} else {
			ps.feed(keys())
		}
		ps.mp.advanceUnits(33)
		ps.tick(33)
		started = started || ap.trail.Active()
		cam = rendering.NewCamera(pv.pose, 640, 480)
		pv.refreshActorsFor(cam, 640, 480)
		for _, p := range sc.Actors {
			if p.Name == "slash_trail" {
				drawn = true
			}
		}
	}
	if !started || !drawn {
		t.Fatalf("trail started %v drawn %v", started, drawn)
	}
	var caster *rendering.ShadowCaster
	for _, p := range sc.Actors {
		if p.Shadow != nil && p.Shadow.Hero {
			caster = p.Shadow
		}
	}
	if caster == nil || caster.Silhouette == nil {
		t.Fatal("hero plane carries no shadow caster")
	}
	st, err := sc.RenderFrame(cam, 640, 480, 0.033, 720, rendering.WeatherNone, e.Rules)
	if err != nil {
		t.Fatal(err)
	}
	if st.ShadowVolumeDraws == 0 {
		t.Fatalf("no shadow volume draws: %+v", st)
	}
	n := 0
	for _, sec := range sc.Sectors {
		n += len(sec.Lights)
	}
	if n == 0 {
		t.Fatal("no stage sector lights loaded")
	}
	if ps.unitSector(ps.recno) == nil {
		t.Fatal("hero has no sector link")
	}
}
