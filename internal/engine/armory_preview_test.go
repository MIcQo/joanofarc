package engine

import (
	"testing"

	"joanofarc/internal/rendering"
	"joanofarc/internal/ui"
)

func TestArmoryCamera(t *testing.T) {
	t.Parallel()
	cases := []struct {
		class, typ int
		want       rendering.Pose
	}{
		{6, 10, rendering.Pose{PivotZ: 60, Distance: 150}},
		{6, 9, rendering.Pose{PivotZ: 40, Distance: 100}},
		{6, 12, rendering.Pose{PivotZ: 40, Distance: 100}},
		{9, 27, rendering.Pose{PivotZ: 30, Distance: 85}},
		{16, 10, rendering.Pose{PivotZ: 30, Distance: 85}},
	}
	for _, c := range cases {
		if got := armoryCamera(c.class, c.typ); got != c.want {
			t.Errorf("armoryCamera(%d, %d) = %+v, want %+v", c.class, c.typ, got, c.want)
		}
	}
	// __ftol(255.0 * a) truncates.
	if armoryAlpha(1) != 1 || armoryAlpha(0) != 0 || armoryAlpha(0.5) != float32(127)/255 {
		t.Fatalf("alpha %v %v %v", armoryAlpha(1), armoryAlpha(0), armoryAlpha(0.5))
	}
}

// TestArmoryPreviewLive: opening the armory builds the 0x6BA8B0 actor in
// camera +0x18's viewport, the draw queues it over the armory widgets
// (underlay marked) with the slide alpha, its "default" clip runs the same
// for 2 ms and 33 ms frames, and closing drops it.
func TestArmoryPreviewLive(t *testing.T) {
	t.Parallel()
	_, ps, h := bootHUD(t, 2)
	sc := ps.mp.script
	id := 0
	for i, d := range sc.items.Items {
		if d.ShowArmoryInterface && ui.ItemClassID(d.ItemClass) == armoryClassWeapon {
			id = i + 1
			break
		}
	}
	if id == 0 {
		t.Skip("no armory weapon")
	}
	sc.GiveItem(sc.MainUnit(), id, 2, 1, false)
	h.input(keys(), sc, ps)
	e := &h.sc.econ
	if e.ar == nil {
		t.Fatal("armory not open")
	}
	p := e.arView
	if p == nil {
		t.Skip("no preview model (no render stage)")
	}
	v := p.subView(0)
	if len(v.Planes) == 0 || v.X1 != 512 || v.Y1 != 192 || v.X2 != 991 || v.Y2 != 671 || v.Pose.Distance < 85 {
		t.Fatalf("view %+v", v)
	}
	for _, pl := range v.Planes {
		if !pl.Transparent || pl.Diffuse[3] != 0 {
			t.Fatalf("plane not translucent at alpha 0: %+v", pl.Diffuse)
		}
	}
	sv := h.subViews()
	if sv == nil {
		t.Skip("no render stage")
	}
	*sv = (*sv)[:0]
	h.econDraw()
	if len(*sv) != 1 || !h.e.preview.stage.Scene.UI2D.HasUnderlay() {
		t.Fatalf("sub views %d, underlay %v", len(*sv), h.e.preview.stage.Scene.UI2D.HasUnderlay())
	}
	h.e.preview.stage.Scene.UI2D.Reset()
	*sv = (*sv)[:0]

	t.Logf("preview clip: %v", p.anim != nil)
	if p.anim != nil {
		a, b := h.armoryPreviewOf(sc, id), h.armoryPreviewOf(sc, id)
		for i := 0; i < 33; i++ {
			a.advance(2)
		}
		b.advance(33)
		b.advance(33)
		pa, pb := a.anim.Pose(), b.anim.Pose()
		if a.anim.ElapsedMs() != b.anim.ElapsedMs() || len(pa) != len(pb) {
			t.Fatalf("elapsed %d vs %d", a.anim.ElapsedMs(), b.anim.ElapsedMs())
		}
		for i := range pa {
			if pa[i] != pb[i] {
				t.Fatalf("bone %d: %v vs %v", i, pa[i], pb[i])
			}
		}
	}

	econSettle(h, ps) // slide-in done
	if e.ar == nil || e.ar.Slide.Left.Alpha != 1 {
		t.Fatal("armory not settled")
	}
	if pl := e.arView.subView(e.ar.Slide.Left.Alpha).Planes; pl[0].Diffuse[3] == 0 {
		t.Fatal("open armory preview still transparent")
	}
	e.ar.Slide.Close()
	econSettle(h, ps)
	if e.ar != nil || e.arView != nil {
		t.Fatal("closing kept the preview")
	}
}
