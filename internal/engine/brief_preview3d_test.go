package engine

import (
	"strings"
	"testing"

	"joanofarc/internal/animation"
	"joanofarc/internal/rendering"
	"joanofarc/internal/ui"
)

func TestTownPanAxis(t *testing.T) {
	t.Parallel()
	cases := []struct{ cur, tgt, want float32 }{
		{0, 100, 15}, {85, 100, 100}, {84.9, 100, 99.9}, {100.7, 100.2, 100.7},
		{200, 100, 185}, {115, 100, 100}, {116, 100, 101},
	}
	for _, c := range cases {
		if got := townPanAxis(c.cur, c.tgt); got != c.want {
			t.Errorf("townPanAxis(%v, %v) = %v, want %v", c.cur, c.tgt, got, c.want)
		}
	}
}

// TestTownPanFrameLength: the 0x738340 pan runs in ui.XPFrameMs frames, so
// 33 frames of 2 ms and 2 frames of 33 ms end at the same pose.
func TestTownPanFrameLength(t *testing.T) {
	t.Parallel()
	run := func(step int64, n int) rendering.Pose {
		m := &briefMap{bounds: [4]float32{0, 0, 400, 400}}
		m.town = townCam{pose: townCameraFit(m.bounds, 0)}
		towns := &ui.TownshipsModel{Towns: []ui.Township{{Terrain: 1, Coord: [2]int32{-819200, -819200}}}, Hover: "town0"}
		for i := 0; i < n; i++ {
			m.townPan(towns, step)
		}
		return m.town.pose
	}
	a, b := run(2, 33), run(33, 2)
	if a != b {
		t.Fatalf("2 ms: %+v, 33 ms: %+v", a, b)
	}
	if a.PivotX != 200-33*15 || a.PivotY != a.PivotX {
		t.Fatalf("pivot %v, %v after 33 frames", a.PivotX, a.PivotY)
	}
	p := townCameraFit([4]float32{0, 0, 400, 200}, 1)
	if p.PivotX != 200 || p.PivotY != 100 || p.HDirDeg != 0 || p.Distance != 600 || p.VDirDeg < 89.99 || p.VDirDeg > 90.01 {
		t.Fatalf("fit %+v", p)
	}
}

func TestCmdrCamera(t *testing.T) {
	t.Parallel()
	pose := []animation.Affine{animation.Identity, {{1, 0, 0, 10}, {0, 1, 0, 0}, {0, 0, 1, 100}}}
	for _, head := range []int{-1, 0} { // not found, or bone 0 (cmp 0, je 0x7293A9)
		p := cmdrCamera(pose, head)
		if p.PivotX != 65 || p.PivotY != -225 || p.PivotZ != 228 || p.Distance != 300 || p.VDirDeg != 0 {
			t.Fatalf("head %d: %+v", head, p)
		}
	}
	// 0x5BA160(1) is the bone tagged "bip01 head", not bone index 1.
	rig := animation.NewRig(animation.NewSkeletonFromNames([]string{"Bip01", "Bip01 Pelvis", "Bip01 Head"}, []int{-1, 0, 1}), 3)
	if h := cmdrHeadBone(rig); h != 2 {
		t.Fatalf("head bone %d, want 2", h)
	}
	if h := cmdrHeadBone(animation.NewRig(animation.NewSkeletonFromNames([]string{"Bip01", "cannon"}, []int{-1, 0}), 2)); h != -1 {
		t.Fatalf("headless rig: %d", h)
	}
	p := cmdrCamera(pose, 1)
	// bone 1 at (10, 0, 100) turned by 150 deg: (-8.66, 5, 100).
	if d := p.PivotX - (-8.660254 + 155); d > 1e-3 || d < -1e-3 || p.PivotY < 4.999 || p.PivotY > 5.001 || p.PivotZ != 50 || p.Distance != 207.5 {
		t.Fatalf("bone %+v", p)
	}
}

// TestBriefPreviews3D: on mission 1 a commander row click builds the
// 0x729200 preview (actor planes in camera +0x155's viewport, the 2-D
// underlay marked), a scroll drops it; page 3 queues camera +0x109 and pans
// it toward the hovered territory.
func TestBriefPreviews3D(t *testing.T) {
	t.Parallel()
	_, ps, h := bootHUD(t, 1)
	sc := ps.mp.script
	h.pages.Current = ui.PageBrief
	h.sc.page = ui.PageBrief
	h.sc.brief = h.briefModel(sc.State(), false)
	h.briefOpen()
	h.mapSceneLoad(sc)
	h.townOpen(sc)
	if !h.openBriefPage(4, sc) {
		t.Fatal("page 4")
	}
	var row string
	for _, b := range h.briefButtons() {
		if row == "" && strings.HasPrefix(b.ID, "cmdr") && b.ID != ui.CmdrUp && b.ID != ui.CmdrDown {
			row = b.ID
		}
	}
	if row == "" {
		t.Skip("no commander row")
	}
	h.briefInput(keys(), row, true, false, sc)
	p := h.sc.nav.cmdrView
	if p == nil {
		t.Fatal("no commander preview after the row click")
	}
	rec, _ := h.sc.nav.cmdrs.SelectedRecno()
	if p.rec != rec {
		t.Fatalf("preview of %d, selection %d", p.rec, rec)
	}
	v := p.subView()
	if len(v.Planes) == 0 || v.X1 != 0x23B || v.Y2 != 0x1C1 || v.Far != 520 || v.Pose.Distance == 0 {
		t.Fatalf("view %+v", v)
	}
	h.cmdrAdvance(500)
	sv := h.subViews()
	if sv == nil {
		t.Skip("no render stage")
	}
	*sv = (*sv)[:0]
	h.briefDraw()
	if len(*sv) != 1 || !h.e.preview.stage.Scene.UI2D.HasUnderlay() {
		t.Fatalf("sub views %d, underlay %v", len(*sv), h.e.preview.stage.Scene.UI2D.HasUnderlay())
	}
	h.e.preview.stage.Scene.UI2D.Reset()
	*sv = (*sv)[:0]
	h.briefInput(keys(), row, true, false, sc) // same row: kept
	if h.sc.nav.cmdrView != p {
		t.Fatal("a click on the selected row rebuilt the preview")
	}
	if ui.CommandersClick(h.sc.nav.cmdrs, ui.CmdrDown); h.sc.nav.cmdrs.Sel < 0 {
		h.cmdrSync(sc, 0)
		if h.sc.nav.cmdrView != nil {
			t.Fatal("scroll keeps the preview")
		}
	}

	h.briefInput(keys(), "", false, true, sc) // back to the hub
	if !h.openBriefPage(3, sc) {
		t.Fatal("page 3")
	}
	m := h.sc.mapScene
	if m == nil || len(m.actors) == 0 {
		t.Skip("no map scene")
	}
	h.briefDraw()
	if len(*sv) != 1 || (*sv)[0].X1 != 0x30 || (*sv)[0].Far != 8097 {
		t.Fatalf("townships sub views %+v", *sv)
	}
	start := m.town.pose
	h.briefInput(keys(), "town0", false, false, sc)
	h.townAdvance(1000)
	tx, ty := m.townTarget(h.sc.nav.towns)
	if m.town.pose.PivotX != tx || m.town.pose.PivotY != ty {
		t.Fatalf("pan from %+v ended at %+v, target (%v, %v)", start, m.town.pose, tx, ty)
	}
	h.townAdvance(200) // the frame after the hover runs the 6.0/s fade-in
	if a := h.sc.nav.townFrame.Alpha; a != 1 {
		t.Fatalf("hover frame alpha %v after the hover", a)
	}
	h.briefInput(keys(), "", false, true, sc) // back to the hub: 0x738D00
	h.townAdvance(100)
	if a := h.sc.nav.townFrame.Alpha; a <= 0 || a >= 1 {
		t.Fatalf("hover frame alpha %v 100 ms after leaving page 3", a)
	}
	h.townAdvance(1000)
	if a := h.sc.nav.townFrame.Alpha; a != 0 {
		t.Fatalf("hover frame alpha %v after the close fade", a)
	}
}
