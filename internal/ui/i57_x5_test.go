package ui

import (
	"testing"

	"joanofarc/internal/ui/minimap"
)

// The type-2 spinner 0x6B4280 wraps at both ends, 1-based (i57 row 4).
func TestSpinStepWraps(t *testing.T) {
	cases := []struct {
		sel, n int
		left   bool
		want   int
	}{{1, 3, true, 3}, {2, 3, true, 1}, {3, 3, false, 1}, {1, 3, false, 2}, {1, 1, true, 1}, {1, 1, false, 1}}
	for _, c := range cases {
		if got := spinStep(c.sel, c.n, c.left); got != c.want {
			t.Errorf("spinStep(%d, %d, %v) = %d, want %d", c.sel, c.n, c.left, got, c.want)
		}
	}
}

// The save page spinner wraps: Prev on page 0 goes to the last page, Next on
// the last page to page 0 (i57 row 8).
func TestSavePageSpinnerWraps(t *testing.T) {
	m := NewSaveLoad(false, 0, testSaves()) // 13 saves: 2 pages
	if SaveClick(m, SavePrev); m.Page != 1 {
		t.Fatalf("prev on page 0 -> %d", m.Page)
	}
	if SaveClick(m, SaveNext); m.Page != 0 {
		t.Fatalf("next on the last page -> %d", m.Page)
	}
}

// While naming, CONFIRM saves (Enter) and CANCEL leaves the entry (Esc)
// (i57 row 7).
func TestSaveNamingButtons(t *testing.T) {
	fb := testSaves()
	m := NewSaveLoad(true, 0, fb)
	SaveClick(m, SaveNew)
	m.TypeRune('A')
	if SaveClick(m, SaveCancel); m.Naming || len(fb.saved) != 0 {
		t.Fatal("CANCEL leaves the entry without saving")
	}
	SaveClick(m, SaveNew)
	m.TypeRune('B')
	if closed := SaveClick(m, SaveConfirm); !closed || len(fb.saved) != 1 {
		t.Fatalf("CONFIRM saves (closed %v, saved %d)", closed, len(fb.saved))
	}
}

// The border record has a zero world rect: cx = cy = 0, so its top-left
// 100x100 block lands at the panel centre (i57 D6).
func TestMinimapBorderAtPanelCentre(t *testing.T) {
	a := realAssets(t)
	table := "S2L1W"
	row, ok := a.Sprite(table, "z1b")
	if !ok {
		t.Skip("no S2L1W z1b")
	}
	m := &MinimapModel{Zoom: 1, HeroX: -5000, HeroY: -5000}
	out := mapTiles(a, Default, m, table, 1, 1, 1000, 1000)
	if len(out.Cmds) == 0 {
		t.Fatal("no border draw")
	}
	c := out.Cmds[0]
	left := Default.W - int(minimap.PanelRightIn)
	if c.Sprite != "z1b" || c.X != left+100 || c.Y != 110 || c.SrcX != 0 || c.SrcY != 0 || c.CropW != min(100, row.Width) || c.CropH != min(100, row.Height) {
		t.Fatalf("border cmd %+v", c)
	}
	for _, c := range out.Cmds[1:] {
		if c.Sprite != "z1b" {
			t.Fatalf("a neighbour of the border case is %q", c.Sprite)
		}
	}
}
