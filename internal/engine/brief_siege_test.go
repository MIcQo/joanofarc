package engine

import (
	"slices"
	"strings"
	"testing"

	"joanofarc/internal/platform"
	"joanofarc/internal/rendering"
	"joanofarc/internal/rules"
	"joanofarc/internal/ui"
)

// TestSiegePageLive: on mission 5 the siege page (objective menu page 9)
// lists the types with a live unit (0x73B2E0), a row click loads the DES
// text, the stats and the 3-D preview (0x73A320), the preview spins one
// degree per 50 ms (0x73B040) and is queued as the camera +0x179 sub view;
// BACK drops it (0x73B1C0).
func TestSiegePageLive(t *testing.T) {
	t.Parallel()
	_, ps, h := bootHUD(t, 5)
	sc := ps.mp.script
	h.pages.Current = ui.PageBrief
	h.sc.page = ui.PageBrief
	h.sc.brief = h.briefModel(sc.State(), false)
	h.briefOpen()
	if !h.openBriefPage(9, sc) {
		t.Fatal("page 9")
	}
	m := h.sc.nav.siegeRows
	if m == nil || !m.Avail[3] || m.Sel != -1 {
		t.Fatalf("rows %+v", m)
	}
	h.briefInput(keys(), "siege3", true, false, sc)
	p := h.sc.nav.siegeView
	if m.Sel != 3 || m.Text == "" || m.Stat.Crew == 0 || p == nil {
		t.Fatalf("selection: sel %d text %d stat %+v preview %v", m.Sel, len(m.Text), m.Stat, p != nil)
	}
	if _, clip, playing := p.anim.Clip(); !playing || !strings.EqualFold(clip.Name, "F_IDLE") {
		t.Fatalf("preview clip %q playing %v", clip.Name, playing)
	}
	if p.pose.Distance != 300 || p.pose.PivotZ != 20 {
		t.Fatalf("cannon camera %+v", p.pose)
	}
	for i := 0; i < 10; i++ {
		h.update(10, sc) // 100 ms: two degrees
	}
	if d := p.yaw / 0.017453292; d < 1.99 || d > 2.01 {
		t.Fatalf("spin %.3f deg", d)
	}
	h.draw(ps, sc, 10)
	sv := h.subViews()
	if sv == nil || len(*sv) != 1 || len((*sv)[0].Planes) == 0 || (*sv)[0].X1 != siegeViewX1 {
		t.Fatalf("sub views %v", sv)
	}
	// The preview actor is skinned: its planes carry the F_IDLE palette and
	// the sub view pass draws every one of them with the bone block bound.
	planes := (*sv)[0].Planes
	skinned := 0
	for _, pl := range planes {
		if len(pl.Bones) > 0 {
			skinned++
		}
	}
	if skinned == 0 {
		t.Fatal("preview planes carry no bone palette")
	}
	scene := h.e.preview.stage.Scene
	st, err := scene.RenderFrame(rendering.NewCamera(rendering.Pose{Distance: 100}, 1024, 768), 1024, 768, 0.01, 720, rendering.WeatherNone, rules.Parity())
	if err != nil {
		t.Fatal(err)
	}
	if st.SubViewDraws != len(planes) {
		t.Fatalf("sub view draws %d, planes %d", st.SubViewDraws, len(planes))
	}
	if i, j := slices.Index(st.PassOrder, "sub_views"), slices.Index(st.PassOrder, "ui_2d"); i < 0 || j < i {
		t.Fatalf("pass order %v", st.PassOrder)
	}
	// The 2-D art drawn after the sub view (page 9 shell and rows, 0x73B160:
	// only BACK and HELP show) leaves the viewport free; only the row icons
	// at y 0x218 reach into its bottom edge, as in the original.
	vp := ui.Rect{X: siegeViewX1, Y: siegeViewY1, W: siegeViewX2 - siegeViewX1 + 1, H: siegeViewY2 - siegeViewY1 + 1}
	for _, dl := range []*ui.DrawList{ui.BuildBrief(h.assets, ui.Default, h.sc.nav.siege), ui.BuildSiege(h.assets, m)} {
		for _, c := range dl.Cmds {
			if c.Kind != ui.CmdSprite || c.Y >= ui.SiegeRowY {
				continue
			}
			row, ok := h.assets.Sprite(c.Table, c.Sprite)
			if !ok {
				continue
			}
			r := ui.Rect{X: c.X, Y: c.Y, W: row.Width, H: row.Height}
			if r.X < vp.X+vp.W && vp.X < r.X+r.W && r.Y < vp.Y+vp.H && vp.Y < r.Y+r.H {
				t.Errorf("%s/%s at (%d,%d) %dx%d covers the preview viewport", c.Table, c.Sprite, c.X, c.Y, row.Width, row.Height)
			}
		}
	}
	h.briefInput(platform.InputSnapshot{}, ui.BriefBack, true, false, sc)
	if h.sc.nav.page != 0 || h.sc.nav.siegeView != nil {
		t.Fatal("BACK drops the preview")
	}
	h.draw(ps, sc, 10)
	if len(*h.subViews()) != 0 {
		t.Fatal("no sub view off page 9")
	}
}
